package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultLockPath(t *testing.T) {
	l, err := DefaultLock()
	if err != nil {
		t.Fatalf("DefaultLock: %v", err)
	}
	if !strings.HasSuffix(filepath.ToSlash(l.Path), "/.gemini/agy-switch.lock") {
		t.Fatalf("DefaultLock path = %q", l.Path)
	}
}

func TestDefaultLockFailsWithoutHome(t *testing.T) {
	t.Setenv("HOME", "")
	if _, err := DefaultLock(); err == nil {
		t.Fatal("DefaultLock should fail when home directory is unavailable")
	}
}

func TestFileLockPermissionsAndIdempotentUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "agy-switch.lock")
	l := FileLock{Path: path}

	unlock, err := l.Lock(context.Background())
	if err != nil {
		t.Fatalf("Lock: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("lock mode = %o, want 600", info.Mode().Perm())
	}

	if err := unlock(); err != nil {
		t.Fatalf("first unlock: %v", err)
	}
	if err := unlock(); err != nil {
		t.Fatalf("second unlock: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lock file should remain on disk after unlock: %v", err)
	}
}

func TestFileLockContentionAndUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agy-switch.lock")
	l := FileLock{Path: path}

	unlock1, err := l.Lock(context.Background())
	if err != nil {
		t.Fatalf("first Lock: %v", err)
	}

	acquired := make(chan func() error, 1)
	errCh := make(chan error, 1)
	go func() {
		unlock2, err := l.Lock(context.Background())
		if err != nil {
			errCh <- err
			return
		}
		acquired <- unlock2
	}()

	select {
	case <-acquired:
		t.Fatal("second Lock acquired while first lock was held")
	case err := <-errCh:
		t.Fatalf("second Lock error: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	if err := unlock1(); err != nil {
		t.Fatalf("unlock1: %v", err)
	}

	select {
	case unlock2 := <-acquired:
		if err := unlock2(); err != nil {
			t.Fatalf("unlock2: %v", err)
		}
	case err := <-errCh:
		t.Fatalf("second Lock error after unlock: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("second Lock did not acquire after first unlock")
	}
}

func TestFileLockHonorsContextCancellationWhileContended(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agy-switch.lock")
	l := FileLock{Path: path}

	unlock, err := l.Lock(context.Background())
	if err != nil {
		t.Fatalf("first Lock: %v", err)
	}
	defer func() { _ = unlock() }()

	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	if _, err := l.Lock(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("contended Lock error = %v, want context.DeadlineExceeded", err)
	}
}

func TestFileLockHonorsPreCanceledContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "should-not-exist", "agy-switch.lock")
	l := FileLock{Path: path}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := l.Lock(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Lock error = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pre-canceled Lock created file: %v", err)
	}
}
