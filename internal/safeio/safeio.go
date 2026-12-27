// Package safeio provides conservative file operations for protected external
// configuration, key, plan, and approval files: symlink rejection, restrictive
// permissions, atomic writes, and no secret logging.
package safeio

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// EnsureDir creates a directory with the requested permissions, rejecting
// symlinks in the final component and enforcing that the path is a directory.
func EnsureDir(path string, mode os.FileMode) error {
	if st, err := os.Lstat(path); err == nil {
		if st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink rejected for protected directory")
		}
		if !st.IsDir() {
			return fmt.Errorf("protected path is not a directory")
		}
		if st.Mode().Perm() != mode {
			if err := os.Chmod(path, mode); err != nil {
				return err
			}
		}
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(path, mode); err != nil {
		return err
	}
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
		return fmt.Errorf("protected directory invalid")
	}
	return os.Chmod(path, mode)
}

// ReadFile opens the exact file without following symlinks and validates
// permissions and regular-file status.
func ReadFile(path string, requireMode os.FileMode, checkMode bool) ([]byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("symlink rejected for protected file")
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("protected path is not a regular file")
	}
	if checkMode && st.Mode().Perm() != requireMode {
		return nil, fmt.Errorf("protected file permissions must be %04o (found %04o)", requireMode, st.Mode().Perm())
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fst, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fst.Mode().IsRegular() || (checkMode && fst.Mode().Perm() != requireMode) {
		return nil, fmt.Errorf("protected file changed during open")
	}
	return io.ReadAll(io.LimitReader(f, 4<<20))
}

// WriteFileAtomic writes data to a same-directory temporary file created with
// O_EXCL|O_NOFOLLOW, fsyncs, enforces mode, and atomically renames into place.
func WriteFileAtomic(path string, data []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := EnsureDir(dir, 0o700); err != nil {
		return err
	}
	if st, err := os.Lstat(path); err == nil && st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("symlink rejected for protected file")
	}
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "."+filepath.Base(path)+".tmp-"+hex.EncodeToString(rnd[:]))
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(mode); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// OpenAppend opens a regular protected file for append without following
// symlinks.
func OpenAppend(path string, mode os.FileMode) (*os.File, error) {
	if err := EnsureDir(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if st, err := os.Lstat(path); err == nil && st.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("symlink rejected for protected file")
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND|syscall.O_NOFOLLOW, mode)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, fmt.Errorf("protected append target invalid")
	}
	return f, nil
}

// CreateExclusive atomically creates a single-use marker without following
// symlinks; returns os.ErrExist if it already exists.
func CreateExclusive(path string, data []byte, mode os.FileMode) error {
	if err := EnsureDir(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
