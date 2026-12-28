package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// lockPollInterval is how often Lock retries a non-blocking flock while
// waiting for another agy-switch process to release the lock.
const lockPollInterval = 25 * time.Millisecond

// FileLock serializes agy-switch mutations to agy's single live keyring slot
// and session marker across concurrent processes using an advisory flock.
//
// Fields:
//   - Path: lock file path. It is created under a 0700 parent directory with
//     0600 file permissions and is never removed on unlock so concurrent
//     waiters continue locking the same inode.
type FileLock struct {
	Path string
}

// DefaultLock resolves the advisory lock file at `~/.gemini/agy-switch.lock`.
// It returns an error when os.UserHomeDir fails or yields an empty path rather
// than constructing a relative `.gemini/...` path that would depend on the
// process working directory.
func DefaultLock() (FileLock, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return FileLock{}, fmt.Errorf("determine home directory: %w", err)
	}
	if home == "" {
		return FileLock{}, errors.New("determine home directory: empty home directory")
	}
	return FileLock{Path: filepath.Join(home, ".gemini", "agy-switch.lock")}, nil
}

// Lock acquires an exclusive advisory flock on l.Path, waiting until the lock
// is available or ctx is canceled.
//
// The returned unlock function releases the flock and closes the file
// descriptor. It is safe to call more than once; subsequent calls return nil.
// The lock file itself is left on disk so other processes lock the same inode.
func (l FileLock) Lock(ctx context.Context) (func() error, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return nil, fmt.Errorf("create lock directory: %w", err)
	}
	f, err := os.OpenFile(l.Path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	if err := os.Chmod(l.Path, 0o600); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("set lock file permissions: %w", err)
	}

	var ticker *time.Ticker
	defer func() {
		if ticker != nil {
			ticker.Stop()
		}
	}()

	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			var once sync.Once
			var unlockErr error
			unlock := func() error {
				once.Do(func() {
					uerr := syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
					cerr := f.Close()
					unlockErr = errors.Join(uerr, cerr)
				})
				return unlockErr
			}
			return unlock, nil
		}
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			if ticker == nil {
				ticker = time.NewTicker(lockPollInterval)
			}
			select {
			case <-ctx.Done():
				_ = f.Close()
				return nil, ctx.Err()
			case <-ticker.C:
			}
			continue
		}
		_ = f.Close()
		return nil, fmt.Errorf("acquire lock: %w", err)
	}
}
