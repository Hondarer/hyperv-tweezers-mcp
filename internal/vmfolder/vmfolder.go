// Package vmfolder creates, checks and deletes the folder of the host that holds the files of one created VM. It is not
// for elevated processes: programs without elevation can change the folder.
package vmfolder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// settle is how long Remove waits for Hyper-V to close the files of a VM that it deleted. Tests set less.
var settle = 30 * time.Second

// known holds the extensions of the files that Hyper-V writes next to a VM: its disks with their change tracking, its
// configuration and its saved memory.
var known = []string{".vhdx", ".avhdx", ".rct", ".mrt", ".vmcx", ".vmgs", ".vmrs", ".bin", ".vsv", ".slp"}

var name = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// Base returns the folder that holds the folders of the VMs: dir, or else one below the folder of Hyper-V for virtual disks.
func Base(dir, diskFolder string) (string, error) {
	if dir != "" {
		return dir, nil
	}
	if diskFolder == "" {
		return "", errors.New("Hyper-V has no folder for virtual disks; the user can choose a folder with --create-dir")
	}
	return filepath.Join(diskFolder, "tweezers"), nil
}

// New creates an empty folder in base. ownBase tells that base is the default one, which is created when it is missing.
func New(base string, ownBase bool) (string, error) {
	if ownBase {
		if err := os.Mkdir(base, 0o777); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("the folder for new VMs cannot be created; the user can choose another one with --create-dir: %w", err)
		}
	}
	id, err := windows.GenerateGUID()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(base, strings.ToLower(strings.Trim(id.String(), "{}")))
	if err := os.Mkdir(folder, 0o777); err != nil {
		return "", fmt.Errorf("the folder for the new VM cannot be created; the user can choose another one with --create-dir: %w", err)
	}
	return folder, nil
}

// Folders returns the folders of VMs in base.
func Folders(base string) []string {
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil
	}
	var list []string
	for _, e := range entries {
		if e.IsDir() && name.MatchString(e.Name()) {
			list = append(list, filepath.Join(base, e.Name()))
		}
	}
	return list
}

// ReadOnly reports whether the file has the read-only attribute.
func ReadOnly(info fs.FileInfo) bool { return info.Mode().Perm()&0o200 == 0 }

// open opens the folder itself, not one that a link in its place leads to.
func open(folder string) (*os.Root, error) {
	info, err := os.Lstat(folder)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() || info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return nil, errors.New("the folder of the VM is a link or not a folder")
	}
	return os.OpenRoot(folder)
}

// Check returns an error when the folder holds a read-only file or one of the templates. A user who made a template out
// of the disk of a created VM would lose it, and the VMs that use it would break.
func Check(folder string, templates []string) error {
	root, err := open(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	var used []fs.FileInfo
	for _, t := range templates {
		if info, err := os.Stat(t); err == nil {
			used = append(used, info)
		}
	}
	return fs.WalkDir(root.FS(), ".", func(_ string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() {
			return err
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if ReadOnly(info) || slices.ContainsFunc(used, func(t fs.FileInfo) bool { return os.SameFile(t, info) }) {
			return errors.New("the folder of the VM holds a read-only file or a template, so nothing was deleted. If the disk of the VM is used as a template, the user has to move it first")
		}
		return nil
	})
}

// Remove deletes the files of Hyper-V in the folder and then the folder. Other files and links stay, and with them the
// folder: then it returns an error. ownBase tells that the folder above is the default one, which goes when it is empty.
func Remove(folder string, ownBase bool) error {
	for end := time.Now().Add(settle); ; time.Sleep(200 * time.Millisecond) {
		busy, err := remove(folder)
		if err == nil {
			if ownBase {
				_ = os.Remove(filepath.Dir(folder)) // fails when another VM is there
			}
			return nil
		}
		if !busy || time.Now().After(end) {
			return err
		}
	}
}

// remove tries once. busy tells that a file was in use.
func remove(folder string) (busy bool, err error) {
	root, err := open(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer root.Close()
	var files, folders []string
	other := 0
	err = fs.WalkDir(root.FS(), ".", func(p string, e fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case p == ".":
		case e.IsDir() && e.Type() == fs.ModeDir:
			folders = append(folders, p)
		case e.Type().IsRegular() && slices.Contains(known, strings.ToLower(path.Ext(p))):
			// Go would clear the attribute and delete the file. Someone protected it.
			if info, err := e.Info(); err != nil || ReadOnly(info) {
				other++
				return nil
			}
			files = append(files, p)
		default:
			other++
		}
		return nil
	})
	if err != nil {
		// Hyper-V may be deleting its own files at the same time.
		return errors.Is(err, fs.ErrNotExist), err
	}
	var failed error
	for _, p := range files {
		if err := root.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			failed = err
		}
	}
	if failed != nil {
		return errors.Is(failed, windows.ERROR_SHARING_VIOLATION) || errors.Is(failed, windows.ERROR_USER_MAPPED_FILE), failed
	}
	slices.Reverse(folders) // the inner ones first
	for _, p := range folders {
		_ = root.Remove(p) // stays when it is not empty
	}
	root.Close()
	if other != 0 {
		return false, errors.New("the folder holds files that do not belong to Hyper-V, links or read-only files")
	}
	// os.Remove takes only an empty folder.
	err = os.Remove(folder)
	return err != nil, err
}
