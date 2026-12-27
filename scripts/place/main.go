// Command place moves newly built executables into dist/. The Makefile runs it.
//
// The two executables must come from the same build. While one of them runs, Windows does not let it be overwritten, and
// replacing only the other one would leave a mix. So it changes nothing while either of them is in use. With -check, it
// only looks whether that is so.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var executables = []string{"tweezers.exe", "tweezers-worker.exe"}

var rename = os.Rename // replaced in tests

func main() {
	var err error
	switch {
	case len(os.Args) == 3 && os.Args[1] == "-check":
		err = unused(os.Args[2])
	case len(os.Args) >= 4:
		err = place(os.Args[1], os.Args[2], os.Args[3:])
	default:
		fmt.Fprintln(os.Stderr, "usage: place STAGING DIST NAME...\n       place -check DIST")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "place:", err)
		os.Exit(1)
	}
}

// place replaces the named files in dist with those in staging: all of them or none.
func place(staging, dist string, names []string) error {
	if err := unused(dist); err != nil {
		return err
	}
	var undo []func()
	done := false
	defer func() {
		if !done {
			for i := len(undo) - 1; i >= 0; i-- {
				undo[i]()
			}
		}
	}()
	for _, name := range names {
		added := filepath.Join(dist, name+".new")
		undo = append(undo, func() { os.Remove(added) })
		if err := copyFile(filepath.Join(staging, name), added); err != nil {
			return err
		}
	}
	for _, name := range names {
		path := filepath.Join(dist, name)
		old := path + ".old"
		err := rename(path, old)
		if err == nil {
			undo = append(undo, func() { os.Rename(old, path) })
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := rename(path+".new", path); err != nil {
			return err
		}
		// Runs before the one above, which needs the name.
		undo = append(undo, func() { os.Remove(path) })
	}
	done = true
	for _, name := range names {
		if err := os.Remove(filepath.Join(dist, name+".old")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("the new files are in place, but the old %s was started meanwhile; restart what uses it: %w", name, err)
		}
	}
	return nil
}

// unused returns an error if one of the executables in dist runs.
func unused(dist string) error {
	for _, name := range executables {
		if err := free(filepath.Join(dist, name)); err != nil {
			return err
		}
	}
	return nil
}

// free returns an error if the program at path runs. A file that does not exist is free.
func free(path string) error {
	// What an interrupted run left behind.
	for _, left := range []string{path + ".new", path + ".old"} {
		if err := os.Remove(left); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s cannot be deleted%s; end the programs that use it (agents and tweezers sessions) and repeat. The executables are unchanged: %w", left, users(left), err)
		}
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	switch {
	case err == nil:
		return f.Close()
	case errors.Is(err, os.ErrNotExist):
		return nil
	case errors.Is(err, windows.ERROR_SHARING_VIOLATION):
		return fmt.Errorf("%s is in use%s. The executables are unchanged. End the agents and tweezers sessions that use it, and repeat", path, users(path))
	}
	return err
}

// users names the processes that run the program at path, such as " by PID 1234 (started 2026-12-23 09:15:02)". It leaves
// out processes that it may not look at, and returns nothing if it finds none.
func users(path string) string {
	file, err := os.Stat(path)
	if err != nil {
		return ""
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(snapshot)
	var found []string
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if started, ok := runs(entry.ProcessID, file); ok {
			found = append(found, fmt.Sprintf("PID %d (started %s)", entry.ProcessID, started.Format(time.DateTime)))
		}
	}
	if found == nil {
		return ""
	}
	return " by " + strings.Join(found, ", ")
}

// runs tells whether the process runs the program in file, and since when.
func runs(pid uint32, file os.FileInfo) (started time.Time, ok bool) {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return started, false
	}
	defer windows.CloseHandle(process)
	name := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(name))
	if windows.QueryFullProcessImageName(process, 0, &name[0], &size) != nil {
		return started, false
	}
	path := windows.UTF16ToString(name[:size])
	if !strings.EqualFold(filepath.Base(path), file.Name()) {
		return started, false // Spares opening the files of all processes.
	}
	if program, err := os.Stat(path); err != nil || !os.SameFile(program, file) {
		return started, false
	}
	var created, exited, kernel, user windows.Filetime
	if windows.GetProcessTimes(process, &created, &exited, &kernel, &user) != nil {
		return started, false
	}
	return time.Unix(0, created.Nanoseconds()), true
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
