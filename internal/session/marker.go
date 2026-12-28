// Package session manages the marker file agy requires alongside its keyring
// credential to consider a user signed in.
//
// agy reads the keyring entry `gemini`/`antigravity-unified` only when the
// empty marker file `~/.gemini/antigravity-unified-session` exists; `agy
// logout` removes it. agy-switch deletes or recreates the marker when swapping
// credentials so agy's view of the active login stays consistent.
package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// FileMarker is the `~/.gemini/antigravity-unified-session` marker file.
//
// Fields:
//   - Path: marker file path. It is created under a 0700 parent directory with
//     0600 file permissions; an absent file means "not signed in".
type FileMarker struct {
	Path string
}

// DefaultMarker resolves the marker at agy's default location under the user's
// home directory. It returns an error when os.UserHomeDir fails or yields an
// empty path rather than constructing a relative `.gemini/...` path that would
// depend on the process working directory.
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

// Present reports whether the marker file exists. A nonexistent file is
// reported as (false, nil); other stat errors (for example permission denied)
// are returned so callers do not treat an unreadable session as signed out.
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

// Create guarantees the marker file exists with private permissions. It
// creates missing parent directories as 0700 and opens/chmods the file as 0600,
// tightening permissions on an existing marker too. Content is left untouched
// because agy only checks for the file's presence.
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

// Delete removes the marker file if present. A missing file is a no-op; other
// removal errors are returned.
func (m FileMarker) Delete() error {
	err := os.Remove(m.Path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
