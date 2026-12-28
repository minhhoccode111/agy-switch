package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultMarkerPath(t *testing.T) {
	m, err := DefaultMarker()
	if err != nil {
		t.Fatalf("DefaultMarker: %v", err)
	}
	if !strings.HasSuffix(filepath.ToSlash(m.Path), "/.gemini/antigravity-unified-session") {
		t.Fatalf("DefaultMarker path = %q", m.Path)
	}
}

func TestDefaultMarkerFailsWithoutHome(t *testing.T) {
	t.Setenv("HOME", "")
	if _, err := DefaultMarker(); err == nil {
		t.Fatal("DefaultMarker should fail when home directory is unavailable")
	}
}

func TestFileMarkerLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "antigravity-unified-session")
	m := FileMarker{Path: path}

	present, err := m.Present()
	if err != nil {
		t.Fatalf("Present: %v", err)
	}
	if present {
		t.Fatal("marker present before Create")
	}

	if err := m.Create(); err != nil {
		t.Fatalf("Create: %v", err)
	}
	present, err = m.Present()
	if err != nil {
		t.Fatalf("Present: %v", err)
	}
	if !present {
		t.Fatal("marker missing after Create")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Size() != 0 {
		t.Fatalf("marker size = %d, want 0", info.Size())
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("marker mode = %o, want 600", info.Mode().Perm())
	}

	if err := m.Create(); err != nil {
		t.Fatalf("Create existing: %v", err)
	}

	if err := m.Delete(); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	present, err = m.Present()
	if err != nil {
		t.Fatalf("Present after delete: %v", err)
	}
	if present {
		t.Fatal("marker present after Delete")
	}

	if err := m.Delete(); err != nil {
		t.Fatalf("Delete missing: %v", err)
	}
}
