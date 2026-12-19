//go:build darwin || linux

package link

import "syscall"

func space(path string, n int64) bool {
	var info syscall.Statfs_t
	return n >= 0 && n <= maxFile && syscall.Statfs(path, &info) == nil &&
		int64(info.Bavail)*int64(info.Bsize) > n+(64<<20)
}
