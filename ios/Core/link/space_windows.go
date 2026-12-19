package link

import (
	"syscall"
	"unsafe"
)

var freeBytes = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

func space(path string, n int64) bool {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	var available uint64
	ok, _, _ := freeBytes.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&available)), 0, 0)
	return ok != 0 && n >= 0 && n <= maxFile && int64(available) > n+(64<<20)
}
