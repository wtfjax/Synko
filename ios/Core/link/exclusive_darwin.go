//go:build darwin && cgo

package link

/*
#include <stdio.h>
#include <stdlib.h>
*/
import "C"

import (
	"os"
	"unsafe"
)

// Documents and staging are in one app container. RENAME_EXCL installs a
// verified file atomically on APFS without creating a second hard link.
func moveExclusive(from, to string) error {
	oldName, newName := C.CString(from), C.CString(to)
	defer C.free(unsafe.Pointer(oldName))
	defer C.free(unsafe.Pointer(newName))
	if status, err := C.renamex_np(oldName, newName, C.RENAME_EXCL); status != 0 {
		return &os.LinkError{Op: "renamex_np", Old: from, New: to, Err: err}
	}
	return nil
}
