package safeio

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeIOAtomicPermissionsAndSymlinkRejection(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "protected")
	if err := EnsureDir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	st, err := os.Lstat(dir)
	if err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode = %v err=%v", st.Mode().Perm(), err)
	}
	path := filepath.Join(dir, "config.env")
	if err := WriteFileAtomic(path, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := ReadFile(path, 0o600, true)
	if err != nil || string(raw) != "A=1\n" {
		t.Fatalf("ReadFile = %q, %v", raw, err)
	}
	if err := WriteFileAtomic(path, []byte("A=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err = ReadFile(path, 0o600, true)
	if err != nil || string(raw) != "A=2\n" {
		t.Fatalf("atomic replace = %q, %v", raw, err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(path, 0o600, true); err == nil || !strings.Contains(err.Error(), "0600") {
		t.Fatalf("bad mode accepted: %v", err)
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.env")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(link, 0o600, true); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink read accepted: %v", err)
	}
	if err := WriteFileAtomic(link, []byte("y"), 0o600); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink write accepted: %v", err)
	}
	if _, err := OpenAppend(link, 0o600); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink append accepted: %v", err)
	}
	dirLink := filepath.Join(t.TempDir(), "dirlink")
	if err := os.Symlink(dir, dirLink); err != nil {
		t.Fatal(err)
	}
	if err := EnsureDir(dirLink, 0o700); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("symlink directory accepted: %v", err)
	}
}

func TestSafeIOExclusiveSingleUseMarker(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "consumed", "op.json")
	if err := CreateExclusive(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CreateExclusive(path, []byte("{}"), 0o600); !errors.Is(err, os.ErrExist) {
		t.Fatalf("second exclusive create err = %v, want ErrExist", err)
	}
	f, err := OpenAppend(path, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("x")
	_ = f.Close()
}
