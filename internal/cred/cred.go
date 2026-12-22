// Package cred keeps guest credentials in Windows Credential Manager.
package cred

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// prefix starts the target names. The VM ID follows: a VM that takes over the name of another one does
// not get its credential.
const prefix = "tweezers/"

// ErrNotFound means that no credential is stored for the VM.
var ErrNotFound = errors.New("no credential is stored for the VM")

// Credential is a guest account of a VM.
type Credential struct {
	VMID     string
	VMName   string // the name when it was stored, for display only
	User     string
	Password string
}

// credential is CREDENTIALW.
type credential struct {
	flags, typ         uint32
	target, comment    *uint16
	lastWritten        windows.Filetime
	blobSize           uint32
	blob               *byte
	persist, attrCount uint32
	attrs              uintptr
	alias, user        *uint16
}

const (
	typeGeneric         = 1
	persistLocalMachine = 2
)

var (
	advapi32      = windows.NewLazySystemDLL("advapi32.dll")
	credWrite     = advapi32.NewProc("CredWriteW")
	credRead      = advapi32.NewProc("CredReadW")
	credDelete    = advapi32.NewProc("CredDeleteW")
	credEnumerate = advapi32.NewProc("CredEnumerateW")
	credFree      = advapi32.NewProc("CredFree")
)

func target(vmID string) (*uint16, error) {
	if vmID == "" {
		return nil, errors.New("the VM ID is empty")
	}
	return windows.UTF16PtrFromString(prefix + strings.ToLower(vmID))
}

// Set stores c, replacing the credential of the same VM.
func Set(c Credential) error {
	t, err := target(c.VMID)
	if err != nil {
		return err
	}
	if c.User == "" || c.Password == "" {
		return errors.New("the user name and the password must not be empty")
	}
	user, err := windows.UTF16PtrFromString(c.User)
	if err != nil {
		return err
	}
	comment, err := windows.UTF16PtrFromString(c.VMName)
	if err != nil {
		return err
	}
	blob := []byte(c.Password)
	r := credential{typ: typeGeneric, target: t, comment: comment, blobSize: uint32(len(blob)), blob: &blob[0],
		persist: persistLocalMachine, user: user}
	return check(credWrite.Call(uintptr(unsafe.Pointer(&r)), 0))
}

// Get returns the credential of the VM, or ErrNotFound.
func Get(vmID string) (Credential, error) {
	t, err := target(vmID)
	if err != nil {
		return Credential{}, err
	}
	var p *credential
	if err := check(credRead.Call(uintptr(unsafe.Pointer(t)), typeGeneric, 0, uintptr(unsafe.Pointer(&p)))); err != nil {
		return Credential{}, err
	}
	defer credFree.Call(uintptr(unsafe.Pointer(p)))
	c := p.convert()
	c.Password = string(unsafe.Slice(p.blob, p.blobSize))
	return c, nil
}

// Delete removes the credential of the VM, or returns ErrNotFound.
func Delete(vmID string) error {
	t, err := target(vmID)
	if err != nil {
		return err
	}
	return check(credDelete.Call(uintptr(unsafe.Pointer(t)), typeGeneric, 0))
}

// List returns the stored credentials without their passwords.
func List() ([]Credential, error) {
	filter, err := windows.UTF16PtrFromString(prefix + "*")
	if err != nil {
		return nil, err
	}
	var n uint32
	var p **credential
	err = check(credEnumerate.Call(uintptr(unsafe.Pointer(filter)), 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&p))))
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer credFree.Call(uintptr(unsafe.Pointer(p)))
	var list []Credential
	for _, c := range unsafe.Slice(p, n) {
		list = append(list, c.convert())
	}
	return list, nil
}

func (c *credential) convert() Credential {
	return Credential{
		VMID:   strings.TrimPrefix(windows.UTF16PtrToString(c.target), prefix),
		VMName: windows.UTF16PtrToString(c.comment),
		User:   windows.UTF16PtrToString(c.user),
	}
}

func check(ok, _ uintptr, err error) error {
	switch {
	case ok != 0:
		return nil
	case errors.Is(err, windows.ERROR_NOT_FOUND):
		return ErrNotFound
	}
	return err
}
