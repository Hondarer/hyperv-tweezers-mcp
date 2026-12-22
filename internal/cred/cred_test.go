package cred

import (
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
