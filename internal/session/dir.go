package session

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	// maxSocketPath is the limit of Windows for the path of a Unix domain socket, in bytes without the final NUL.
	maxSocketPath = 107

	socketSuffix = ".sock"
	lockSuffix   = ".lock"
	imagesSuffix = ".images"
)

var (
	validName  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
	validImage = regexp.MustCompile(`^([0-9]{4,9})\.png$`)
)

// Name returns the name of the session to use: option, the environment variable EnvName or "default".
func Name(option string) string {
	if option == "" {
		option = os.Getenv(EnvName)
	}
	if option == "" {
		option = "default"
	}
	return option
}

func checkName(name string) error {
	// IsLocal refuses names that Windows reserves for devices, such as NUL.
	if !validName.MatchString(name) || !filepath.IsLocal(name) {
		return errors.New("the name of a session has 1 to 32 letters, digits, '.', '_' or '-', and is not reserved by Windows")
	}
	return nil
}

// folder returns the folder of the session files without looking at it.
func folder() (string, error) {
	if dir := os.Getenv(EnvDir); dir != "" {
		return filepath.Abs(dir)
	}
	base, err := os.UserCacheDir() // %LocalAppData%
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "tweezers", "sessions"), nil
}

// ensureFolder creates the folder for the current user only. An existing folder is not changed; it must be one
// that nobody else can use.
func ensureFolder(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	switch err := os.Mkdir(dir, 0o700); {
	case errors.Is(err, fs.ErrExist):
		return checkFolder(dir)
	case err != nil:
		return err
	}
	if err := restrict(dir); err != nil {
		_ = os.Remove(dir)
		return err
	}
	return nil
}

// restrict replaces the access control list of a new folder with one that allows the current user only. An
// elevated session and a process that is not elevated have the same user, so both can use it.
func restrict(dir string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;" + user.User.Sid.String() + ")")
	if err != nil {
		return err
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}

// checkFolder returns an error unless dir is a real folder that only the current user, Administrators and
// SYSTEM can use. The owner of a folder that an elevated process created is Administrators.
func checkFolder(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%s is not a folder, or is a link", dir)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return fmt.Errorf("read the permissions of %s: %w", dir, err)
	}
	trusted := func(sid *windows.SID) bool {
		return sid.Equals(user.User.Sid) || sid.IsWellKnown(windows.WinBuiltinAdministratorsSid) || sid.IsWellKnown(windows.WinLocalSystemSid)
	}
	owner, _, err := sd.Owner()
	if err != nil || owner == nil || !trusted(owner) {
		return fmt.Errorf("%s belongs to another user", dir)
	}
	acl, _, err := sd.DACL()
	if err != nil || acl == nil {
		return fmt.Errorf("everyone can use %s", dir)
	}
	for i := range uint32(acl.AceCount) {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(acl, i, &ace); err != nil {
			return fmt.Errorf("read the permissions of %s: %w", dir, err)
		}
		switch ace.Header.AceType {
		case windows.ACCESS_DENIED_ACE_TYPE:
			continue
		case windows.ACCESS_ALLOWED_ACE_TYPE:
			sid := (*windows.SID)(unsafe.Pointer(&ace.SidStart))
			if trusted(sid) || sid.IsWellKnown(windows.WinCreatorOwnerSid) {
				continue
			}
		}
		return fmt.Errorf("other users can use %s; choose a folder that only you can use", dir)
	}
	return nil
}

// lock takes the lock of a session, or returns errLocked while the session runs. Windows releases it when the
// process ends, however it ends, so the file stays.
func lock(dir, name string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, name+lockSuffix), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	err = windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, new(windows.Overlapped))
	if err != nil {
		f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			return nil, errLocked
		}
		return nil, err
	}
	return f, nil
}

var errLocked = errors.New("the session is running")

// removeImages deletes the images of a session and their folder. The user can change what is in the folder while
// an elevated session deletes, so it goes through os.Root, which follows no link out of dir, and deletes only
// files with the name of an image. A folder with other files stays.
func removeImages(dir, name string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	images := name + imagesSuffix
	f, err := root.Open(images)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	entries, err := f.ReadDir(-1)
	f.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if validImage.MatchString(e.Name()) && !e.IsDir() {
			err = errors.Join(err, root.Remove(filepath.Join(images, e.Name())))
		}
	}
	return errors.Join(err, root.Remove(images))
}

// removeStaleImages deletes the images that sessions left behind when they ended abruptly.
func removeStaleImages(dir string) {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), imagesSuffix)
		if !ok || !e.IsDir() || checkName(name) != nil {
			continue
		}
		if l, err := lock(dir, name); err == nil {
			_ = removeImages(dir, name)
			l.Close()
		}
	}
}

// SaveImage writes a PNG image to the folder of the images of a running session and returns its path. The client
// calls it, not the session: an elevated session shall not write files where the user can place links.
func SaveImage(name string, png []byte) (string, error) {
	dir, err := folder()
	if err != nil {
		return "", err
	}
	images := filepath.Join(dir, name+imagesSuffix)
	entries, err := os.ReadDir(images)
	if err != nil {
		return "", err
	}
	next := 1
	for _, e := range entries {
		if m := validImage.FindStringSubmatch(e.Name()); m != nil {
			n, _ := strconv.Atoi(m[1])
			next = max(next, n+1)
		}
	}
	for {
		path := filepath.Join(images, fmt.Sprintf("%04d.png", next))
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if errors.Is(err, fs.ErrExist) { // another call took the number
			next++
			continue
		}
		if err != nil {
			return "", err
		}
		_, err = f.Write(png)
		return path, errors.Join(err, f.Close())
	}
}
