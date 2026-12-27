package cred

import (
	"bytes"
	"errors"
	"testing"
)

func TestStore(t *testing.T) {
	const id = "TWEEZERS-TEST-0001" // not a GUID, so it never meets a real VM
	Delete(id)
	t.Cleanup(func() { Delete(id) })
	if _, err := Get(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get before Set: %v", err)
	}
	for _, password := range []string{"first", "秘密 'x' \"y\" $z"} {
		if err := Set(Credential{VMID: id, VMName: "テスト", User: `.\user`, Password: password}); err != nil {
			t.Fatal(err)
		}
		if c, err := Get(id); err != nil || c.User != `.\user` || c.Password != password || c.VMName != "テスト" {
			t.Errorf("Get = %+v, %v", c, err)
		}
	}
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, c := range list {
		if c.VMID == "tweezers-test-0001" {
			found++
		}
		if c.Password != "" {
			t.Error("List returned a password")
		}
	}
	if found != 1 {
		t.Errorf("List returned the entry %d times", found)
	}
	if err := Delete(id); err != nil {
		t.Error(err)
	}
	if err := Delete(id); !errors.Is(err, ErrNotFound) {
		t.Errorf("second Delete: %v", err)
	}
	if Set(Credential{VMID: id, User: "u"}) == nil || Set(Credential{User: "u", Password: "p"}) == nil {
		t.Error("an incomplete credential was stored")
	}
}

func TestParts(t *testing.T) {
	const id = "TWEEZERS-TEST-0002"
	Delete(id)
	t.Cleanup(func() { Delete(id) })
	full := Credential{VMID: id, User: "u", Key: bytes.Repeat([]byte{0, 1}, maxBlob/2), SSH: SSH{HostKey: "ssh-ed25519 AAAA", Address: "guest.example"}}
	if err := Set(full); err != nil {
		t.Fatal(err)
	}
	if c, err := Get(id); err != nil || !c.HasKey || !bytes.Equal(c.Key, full.Key) || c.SSH != full.SSH || c.Password != "" {
		t.Errorf("Get = %t %d %+v, %v", c.HasKey, len(c.Key), c.SSH, err)
	}
	listed := func() (found []Credential) {
		list, err := List()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			if c.VMID == "tweezers-test-0002" {
				found = append(found, c)
			}
		}
		return found
	}
	if l := listed(); len(l) != 1 || !l[0].HasKey || l[0].Key != nil || l[0].SSH != full.SSH {
		t.Errorf("List = %+v", l)
	}
	long := full
	long.User, long.Key = "other", append(long.Key, 0)
	if err := Set(long); err == nil {
		t.Error("a key that is too long was stored")
	}
	if c, err := Get(id); err != nil || c.User != "u" {
		t.Errorf("a refused account replaced the stored one: %v", err)
	}
	// Nothing of the old account stays.
	if err := Set(Credential{VMID: id, User: "u", Password: "p"}); err != nil {
		t.Fatal(err)
	}
	if c, err := Get(id); err != nil || c.HasKey || len(c.Key) != 0 || c.SSH != (SSH{}) || c.Password != "p" {
		t.Errorf("Get = %t %+v, %v", c.HasKey, c.SSH, err)
	}
	if err := Set(full); err != nil {
		t.Fatal(err)
	}
	if err := Delete(id); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{prefix, prefixKey, prefixSSH} {
		if _, _, err := read(p, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s was not deleted: %v", p, err)
		}
	}
}

func TestTemplateAccount(t *testing.T) {
	const id, name = "TWEEZERS-TEST-0003", "Tweezers-Test"
	clean := func() { Delete(id); Delete(TemplateID(name)) }
	clean()
	t.Cleanup(clean)
	if _, err := For(id, name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no account: %v", err)
	}
	if err := Set(Credential{VMID: TemplateID(name), VMName: name, User: "template", Password: "p"}); err != nil {
		t.Fatal(err)
	}
	// The ID is where the guest package connects to.
	if c, err := For(id, "tweezers-TEST"); err != nil || c.User != "template" || c.VMID != id || c.HostKey != "" || !c.Shared {
		t.Errorf("template: %q %q, %v", c.User, c.VMID, err)
	}
	if _, err := For(id, ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("a VM without a template: %v", err)
	}
	if err := Set(Credential{VMID: id, User: "own", Password: "p"}); err != nil {
		t.Fatal(err)
	}
	if c, err := For(id, name); err != nil || c.User != "own" || c.Shared {
		t.Errorf("own account: %q, %v", c.User, err)
	}
	list, err := List()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range list {
		if c.IsTemplate() != (c.User == "template") && (c.User == "template" || c.User == "own") {
			t.Errorf("%q is a template: %t", c.VMID, c.IsTemplate())
		}
	}
	// Deleting the account of the VM leaves the one of the template.
	if err := Delete(id); err != nil {
		t.Fatal(err)
	}
	if c, err := For(id, name); err != nil || c.User != "template" {
		t.Errorf("after Delete: %q, %v", c.User, err)
	}
}
