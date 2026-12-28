// Package keyring wraps the operating system secret service behind the small
// Store interface used by the rest of the application.
//
// SystemStore delegates to github.com/zalando/go-keyring, which talks to
// Secret Service (GNOME Keyring) over D-Bus on Linux. The wrapper normalizes
// go-keyring's ErrNotFound into ErrNotFound so callers can use errors.Is
// without importing the external package.
package keyring

import (
	"errors"

	gokeyring "github.com/zalando/go-keyring"
)

// ErrNotFound is returned when a requested secret does not exist. SystemStore
// maps go-keyring.ErrNotFound to this sentinel so callers compare against one
// error value.
var ErrNotFound = errors.New("secret not found")

// Store is the keyring operations needed by agy-switch. Services and users are
// keyring attribute pairs; secrets are opaque credential strings.
type Store interface {
	// Get returns the secret for service/user, or ErrNotFound when absent.
	Get(service, user string) (string, error)
	// Set stores or replaces the secret for service/user.
	Set(service, user, secret string) error
	// Delete removes the secret for service/user, or returns ErrNotFound when
	// it does not exist.
	Delete(service, user string) error
	// ListUsers returns the usernames that have secrets under service. A
	// service with no entries returns (nil, nil), not ErrNotFound.
	ListUsers(service string) ([]string, error)
}

// SystemStore is the production Store backed by the OS secret service. It has
// no state and is safe to use as a value; locked-keyring and D-Bus failures
// propagate from go-keyring unchanged.
type SystemStore struct{}

// Get fetches the secret for service/user, translating go-keyring.ErrNotFound
// to ErrNotFound and passing other errors through.
func (SystemStore) Get(service, user string) (string, error) {
	secret, err := gokeyring.Get(service, user)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return secret, err
}

// Set creates or replaces the secret for service/user in the system keyring.
func (SystemStore) Set(service, user, secret string) error {
	return gokeyring.Set(service, user, secret)
}

// Delete removes the secret for service/user, translating
// go-keyring.ErrNotFound to ErrNotFound.
func (SystemStore) Delete(service, user string) error {
	err := gokeyring.Delete(service, user)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// ListUsers returns the usernames stored under service. A missing service is
// treated as empty (nil, nil), matching how the app lists saved profiles before
// any account has been saved.
func (SystemStore) ListUsers(service string) ([]string, error) {
	users, err := gokeyring.ListUsers(service)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return nil, nil
	}
	return users, err
}
