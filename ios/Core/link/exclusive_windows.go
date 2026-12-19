package link

import (
	"os"
	"syscall"
)

// MoveFileW supports a Downloads folder on a different drive, does not
// replace an existing file and also works on volumes without hard links.
func moveExclusive(from, to string) error {
	src, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dst, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	if err = syscall.MoveFile(src, dst); err != nil {
		return &os.LinkError{Op: "move", Old: from, New: to, Err: err}
	}
	return nil
}
