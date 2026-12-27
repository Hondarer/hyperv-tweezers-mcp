package vmfolder

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func write(t *testing.T, path string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func TestNew(t *testing.T) {
	disks := t.TempDir()
	base, err := Base("", disks)
	if err != nil || base != filepath.Join(disks, "tweezers") {
		t.Fatalf("%s, %v", base, err)
	}
	if _, err := New(base, false); err == nil {
		t.Error("a missing folder of the user was created")
	}
	a, err := New(base, true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(base, true)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(base, "note.txt"))
	if err := os.Mkdir(filepath.Join(base, "other"), 0o777); err != nil {
		t.Fatal(err)
	}
	if got, want := Folders(base), []string{a, b}; len(got) != 2 || !slices.Contains(want, got[0]) || !slices.Contains(want, got[1]) {
		t.Errorf("folders %q, want %q", got, want)
	}
	if _, err := Base("", ""); err == nil {
		t.Error("no folder was accepted")
	}
}

func TestRemove(t *testing.T) {
	disks := t.TempDir()
	base := filepath.Join(disks, "tweezers")
	folder, err := New(base, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"disk.vhdx", "disk_1.AVHDX", "disk.vhdx.rct", `Virtual Machines\a.vmcx`, `Virtual Machines\a.vmgs`, `Virtual Machines\A\a.VMRS`, `Snapshots\b.vmcx`} {
		write(t, filepath.Join(folder, name))
	}
	if err := Remove(folder, true); err != nil || exists(folder) || exists(base) || !exists(disks) {
		t.Errorf("%v; folder %t, base %t", err, exists(folder), exists(base))
	}
	if err := Remove(folder, true); err != nil {
		t.Errorf("a missing folder: %v", err)
	}
	// The folder that the user chose stays.
	chosen := t.TempDir()
	if folder, err = New(chosen, false); err != nil {
		t.Fatal(err)
	}
	if err := Remove(folder, false); err != nil || !exists(chosen) || exists(folder) {
		t.Errorf("%v; chosen %t", err, exists(chosen))
	}
}

func TestRemoveLeavesOtherFiles(t *testing.T) {
	base, outside := t.TempDir(), t.TempDir()
	target := write(t, filepath.Join(outside, "other.vhdx"))
	folder, err := New(base, false)
	if err != nil {
		t.Fatal(err)
	}
	disk := write(t, filepath.Join(folder, "disk.vhdx"))
	note := write(t, filepath.Join(folder, "sub", "note.txt"))
	protected := write(t, filepath.Join(folder, "template.vhdx"))
	if err := os.Chmod(protected, 0o400); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(folder, "link")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := Remove(folder, false); err == nil {
		t.Error("files that remain were not reported")
	}
	if exists(disk) || !exists(note) || !exists(protected) || !exists(link) || !exists(target) {
		t.Errorf("disk %t, note %t, protected %t, link %t, target %t", exists(disk), exists(note), exists(protected), exists(link), exists(target))
	}
	// A link in the place of the folder leads to the files of something else.
	swapped := filepath.Join(base, "swapped")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", swapped, outside).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if Check(swapped, nil) == nil || Remove(swapped, false) == nil || !exists(target) {
		t.Error("a link was followed")
	}
}

func TestRemoveWaits(t *testing.T) {
	defer func(d time.Duration) { settle = d }(settle)
	folder, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	disk := write(t, filepath.Join(folder, "disk.vhdx"))
	name, err := windows.UTF16PtrFromString(disk)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, 0, 0) // like Hyper-V
	if err != nil {
		t.Fatal(err)
	}
	settle = 0
	if err := Remove(folder, false); err == nil || !exists(disk) {
		t.Errorf("a file in use: %v", err)
	}
	settle = 20 * time.Second
	time.AfterFunc(300*time.Millisecond, func() { windows.CloseHandle(h) })
	if err := Remove(folder, false); err != nil || exists(folder) {
		t.Errorf("a file that was closed: %v", err)
	}
}

func TestCheck(t *testing.T) {
	folder, err := New(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	disk := write(t, filepath.Join(folder, "sub", "disk.vhdx"))
	if err := Check(folder, []string{write(t, filepath.Join(t.TempDir(), "disk.vhdx")), `C:\missing.vhdx`}); err != nil {
		t.Error(err)
	}
	if Check(folder, []string{disk}) == nil {
		t.Error("a template was not noticed")
	}
	other := filepath.Join(filepath.Dir(folder), "name.vhdx")
	if err := os.Link(disk, other); err != nil {
		t.Fatal(err)
	}
	if Check(folder, []string{other}) == nil {
		t.Error("a template with another name was not noticed")
	}
	if err := os.Chmod(disk, 0o400); err != nil {
		t.Fatal(err)
	}
	if Check(folder, nil) == nil {
		t.Error("a read-only file was not noticed")
	}
	if err := Check(filepath.Join(folder, "missing"), nil); err != nil {
		t.Errorf("a missing folder: %v", err)
	}
}
