//go:build !windows && (!darwin || !cgo)

package link

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func moveExclusive(from, to string) error {
	err := os.Link(from, to)
	if err == nil {
		_ = os.Remove(from)
		return nil
	}
	if !errors.Is(err, syscall.EXDEV) {
		return err
	}
	return copyAcrossVolumes(from, to)
}

// A user can keep Downloads and the private staging area on different
// volumes. Keep the copy hidden until it is complete and use link(2) to
// preserve the same no-clobber semantics in a race with another process.
func copyAcrossVolumes(from, to string) error {
	if _, err := os.Lstat(to); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	f, err := os.Open(from)
	if err != nil {
		return err
	}
	defer f.Close()
	tmp, err := os.CreateTemp(filepath.Dir(to), ".synko-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, f)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Link(tmp.Name(), to); err != nil {
		return err
	}
	_ = os.Remove(from)
	return nil
}
