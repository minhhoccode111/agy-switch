// Package keyring wraps the system secret service with the small interface
// the rest of the application uses.
package keyring

import (
	"errors"

	gokeyring "github.com/zalando/go-keyring"
)

// ErrNotFound is returned when a requested secret does not exist.
var ErrNotFound = errors.New("secret not found")

// Store is the keyring operations needed by agy-switch.
type Store interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
	ListUsers(service string) ([]string, error)
}

// SystemStore uses the operating system's keyring.
type SystemStore struct{}

func (SystemStore) Get(service, user string) (string, error) {
	secret, err := gokeyring.Get(service, user)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return secret, err
}

func (SystemStore) Set(service, user, secret string) error {
	return gokeyring.Set(service, user, secret)
}

func (SystemStore) Delete(service, user string) error {
	err := gokeyring.Delete(service, user)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

func (SystemStore) ListUsers(service string) ([]string, error) {
	users, err := gokeyring.ListUsers(service)
	if errors.Is(err, gokeyring.ErrNotFound) {
		return nil, nil
	}
	return users, err
}
