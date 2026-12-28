// Package session manages the marker file agy requires alongside its
// keyring credential to consider the user signed in.
package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// FileMarker is the `~/.gemini/antigravity-unified-session` marker file.
type FileMarker struct {
	Path string
}

// DefaultMarker returns the marker at agy's default location.
func DefaultMarker() (FileMarker, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return FileMarker{}, fmt.Errorf("determine home directory: %w", err)
	}
	if home == "" {
		return FileMarker{}, errors.New("determine home directory: empty home directory")
	}
	return FileMarker{Path: filepath.Join(home, ".gemini", "antigravity-unified-session")}, nil
}

// Present reports whether the marker file exists.
func (m FileMarker) Present() (bool, error) {
	_, err := os.Stat(m.Path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// Create makes sure the marker file exists with private permissions.
func (m FileMarker) Create() error {
	if err := os.MkdirAll(filepath.Dir(m.Path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(m.Path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chmod(m.Path, 0o600)
}

// Delete removes the marker file if it exists.
func (m FileMarker) Delete() error {
	err := os.Remove(m.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
