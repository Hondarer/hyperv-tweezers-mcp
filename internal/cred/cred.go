// Package cred keeps guest credentials in Windows Credential Manager.
package cred

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// These start the target names. The VM ID follows: a VM that takes over the name of another one does not get its
// credential. An entry holds 2560 bytes, which is too little for a private key together with the rest.
const (
	prefix    = "tweezers/"     // user name and password
	prefixKey = "tweezers-key/" // private key
	prefixSSH = "tweezers-ssh/" // where the SSH server is and how to recognize it
)

const maxBlob = 5 * 512 // CRED_MAX_CREDENTIAL_BLOB_SIZE

// ErrNotFound means that no credential is stored for the VM.
var ErrNotFound = errors.New("no credential is stored for the VM")

// Credential is a guest account of a VM.
type Credential struct {
	VMID     string
	VMName   string // the name when it was stored, for display only
	User     string
	Password string // may be empty with a key; then it is only for sudo
	SSH
	Key    []byte // private key in the format of OpenSSH, without the text around it
	HasKey bool   // set by Get and List
	// Shared tells that For found no account of the VM and returned that of its template.
	Shared bool
}

// SSH is what a Linux guest needs besides the account.
type SSH struct {
	HostKey string `json:"host_key,omitempty"` // public key of the server, as in authorized_keys
	Address string `json:"address,omitempty"`  // IP address or host name that the user gave
}

// TemplateID returns the VMID for the account of a template, which the VMs that were created from it use. It cannot be
// the ID of a VM.
func TemplateID(name string) string { return templatePrefix + strings.ToLower(name) }

// IsTemplate reports whether the entry is the account of a template.
func (c Credential) IsTemplate() bool { return strings.HasPrefix(c.VMID, templatePrefix) }

const templatePrefix = "template:"

// For returns the credential of the VM, or else that of the template it was created from, or ErrNotFound.
func For(vmID, template string) (Credential, error) {
	c, err := Get(vmID)
	if template != "" && errors.Is(err, ErrNotFound) {
		c, err = Get(TemplateID(template))
		// The caller connects to the VM with this ID. HostKey stays empty: another computer may have the address of a
		// new VM, so that a Linux guest is only reached over the Hyper-V socket.
		c.VMID, c.SSH, c.Shared = vmID, SSH{}, true
	}
	return c, err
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

func target(prefix, vmID string) (*uint16, error) {
	if vmID == "" {
		return nil, errors.New("the VM ID is empty")
	}
	return windows.UTF16PtrFromString(prefix + strings.ToLower(vmID))
}

// Set stores c, replacing everything that is stored for the same VM.
func Set(c Credential) error {
	if c.VMID == "" {
		return errors.New("the VM ID is empty")
	}
	if c.User == "" || c.Password == "" && len(c.Key) == 0 {
		return errors.New("the user name and the password must not be empty")
	}
	var ssh []byte
	if c.SSH != (SSH{}) {
		var err error
		if ssh, err = json.Marshal(c.SSH); err != nil {
			return err
		}
	}
	entries := []struct {
		prefix, name string
		blob         []byte
	}{{prefixKey, "private key", c.Key}, {prefixSSH, "address and the server key", ssh}, {prefix, "password", []byte(c.Password)}}
	for _, e := range entries {
		if len(e.blob) > maxBlob {
			return fmt.Errorf("the %s is too long for Windows Credential Manager (%d of at most %d bytes)", e.name, len(e.blob), maxBlob)
		}
	}
	for _, e := range entries {
		var err error
		if len(e.blob) == 0 && e.prefix != prefix {
			if err = remove(e.prefix, c.VMID); errors.Is(err, ErrNotFound) {
				err = nil
			}
		} else {
			err = write(e.prefix, c, e.blob)
		}
		if err != nil {
			// Parts of two accounts must not stay together.
			return errors.Join(err, errors.New("no account is stored for this VM now"), ignore(Delete(c.VMID)))
		}
	}
	return nil
}

func ignore(err error) error {
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

func write(prefix string, c Credential, blob []byte) error {
	t, err := target(prefix, c.VMID)
	if err != nil {
		return err
	}
	user, err := windows.UTF16PtrFromString(c.User)
	if err != nil {
		return err
	}
	comment, err := windows.UTF16PtrFromString(c.VMName)
	if err != nil {
		return err
	}
	r := credential{typ: typeGeneric, target: t, comment: comment, blobSize: uint32(len(blob)),
		persist: persistLocalMachine, user: user}
	if len(blob) > 0 {
		r.blob = &blob[0]
	}
	return check(credWrite.Call(uintptr(unsafe.Pointer(&r)), 0))
}

func read(prefix, vmID string) (Credential, []byte, error) {
	t, err := target(prefix, vmID)
	if err != nil {
		return Credential{}, nil, err
	}
	var p *credential
	if err := check(credRead.Call(uintptr(unsafe.Pointer(t)), typeGeneric, 0, uintptr(unsafe.Pointer(&p)))); err != nil {
		return Credential{}, nil, err
	}
	defer credFree.Call(uintptr(unsafe.Pointer(p)))
	return p.convert(), append([]byte{}, unsafe.Slice(p.blob, p.blobSize)...), nil
}

// Get returns the credential of the VM, or ErrNotFound.
func Get(vmID string) (Credential, error) {
	c, password, err := read(prefix, vmID)
	if err != nil {
		return Credential{}, err
	}
	c.Password = string(password)
	return c, c.readRest()
}

// readRest adds what is stored apart from the account.
func (c *Credential) readRest() error {
	_, key, err := read(prefixKey, c.VMID)
	if ignore(err) != nil {
		return err
	}
	c.Key, c.HasKey = key, err == nil
	_, ssh, err := read(prefixSSH, c.VMID)
	if err != nil {
		return ignore(err)
	}
	if json.Unmarshal(ssh, &c.SSH) != nil {
		return errors.New("the stored address and server key cannot be read; store the account again")
	}
	return nil
}

// Delete removes the credential of the VM, or returns ErrNotFound.
func Delete(vmID string) error {
	return errors.Join(ignore(remove(prefixKey, vmID)), ignore(remove(prefixSSH, vmID)), remove(prefix, vmID))
}

func remove(prefix, vmID string) error {
	t, err := target(prefix, vmID)
	if err != nil {
		return err
	}
	return check(credDelete.Call(uintptr(unsafe.Pointer(t)), typeGeneric, 0))
}

// List returns the stored credentials without their passwords and keys.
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
	for _, r := range unsafe.Slice(p, n) {
		c := r.convert()
		if err := c.readRest(); err != nil {
			return nil, err
		}
		c.Key = nil
		list = append(list, c)
	}
	return list, nil
}

func (c *credential) convert() Credential {
	target := windows.UTF16PtrToString(c.target)
	return Credential{
		VMID:   target[strings.IndexByte(target, '/')+1:],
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
