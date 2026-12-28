package keyring

import (
	"errors"
	"testing"

	gokeyring "github.com/zalando/go-keyring"
)

func TestSystemStoreGetSetDelete(t *testing.T) {
	gokeyring.MockInit()
	store := SystemStore{}

	if _, err := store.Get("svc", "user"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get missing: got %v, want ErrNotFound", err)
	}

	emptyUsers, err := store.ListUsers("empty-svc")
	if err != nil {
		t.Fatalf("ListUsers empty service: %v", err)
	}
	if len(emptyUsers) != 0 {
		t.Fatalf("ListUsers empty service = %v, want empty", emptyUsers)
	}

	if err := store.Set("svc", "user", "secret"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	got, err := store.Get("svc", "user")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != "secret" {
		t.Fatalf("Get = %q, want %q", got, "secret")
	}

	users, err := store.ListUsers("svc")
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 1 || users[0] != "user" {
		t.Fatalf("ListUsers = %v, want [user]", users)
	}

	if err := store.Delete("svc", "user"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get("svc", "user"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get after delete: got %v, want ErrNotFound", err)
	}
	if err := store.Delete("svc", "user"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete missing: got %v, want ErrNotFound", err)
	}
}
