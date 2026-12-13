package params

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func testParam(t *testing.T) string {
	t.Helper()
	// Keep both the parameter directory and its sibling .lock under TempDir.
	dir := filepath.Join(t.TempDir(), "d")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "MapdSettings")
}

func TestParamLifecycle(t *testing.T) {
	path := testParam(t)
	if exists, err := Exists(path); err != nil || exists {
		t.Fatalf("before creation: exists=%t, err=%v", exists, err)
	}
	for _, want := range [][]byte{{0, 0xff, '\n', 1}, {}, []byte("new")} {
		if err := PutParam(path, want); err != nil {
			t.Fatal(err)
		}
		if exists, err := Exists(path); err != nil || !exists {
			t.Fatalf("after write: exists=%t, err=%v", exists, err)
		}
		if got, err := GetParam(path); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("read %x, err=%v, want %x", got, err, want)
		}
	}
	checkRepeatedRemoval(t, path)
}

func checkRepeatedRemoval(t *testing.T, path string) {
	t.Helper()
	for range 2 {
		if err := RemoveParam(path); err != nil {
			t.Fatal(err)
		}
		if _, err := GetParam(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("read after removal: %v, want not found", err)
		}
	}
}

func TestPutParamPreservesOpenReader(t *testing.T) {
	path := testParam(t)
	if err := PutParam(path, []byte("original")); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := PutParam(path, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(reader); err != nil || string(got) != "original" {
		t.Errorf("existing reader: got %q, err=%v", got, err)
	}
	if got, err := GetParam(path); err != nil || string(got) != "new" {
		t.Errorf("new reader: got %q, err=%v", got, err)
	}
}

func checkNoTempFiles(t *testing.T, path string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Errorf("expected only the original entry, found %v", entries)
	}
}

func TestParamLockFailure(t *testing.T) {
	path := testParam(t)
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory blocks lock-file creation even when tests run as root.
	if err := os.Mkdir(filepath.Join(filepath.Dir(path), "..", ".lock"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := PutParam(path, []byte("new")); err == nil {
		t.Error("write succeeded without a lock")
	}
	if err := RemoveParam(path); err == nil {
		t.Error("removal succeeded without a lock")
	}
	if got, err := GetParam(path); err != nil || string(got) != "original" {
		t.Errorf("original value lost: got %q, err=%v", got, err)
	}
	checkNoTempFiles(t, path)
}

func TestParamDirectoryCollision(t *testing.T) {
	path := testParam(t)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(path, "existing")
	if err := os.WriteFile(child, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := PutParam(path, []byte("new")); err == nil {
		t.Error("replaced a directory with a parameter")
	}
	checkNoTempFiles(t, path)
	if err := RemoveParam(path); err == nil {
		t.Error("removed a nonempty directory")
	}
	if got, err := os.ReadFile(child); err != nil || string(got) != "keep" {
		t.Errorf("directory contents changed: got %q, err=%v", got, err)
	}
}
