// Executed only in a disposable, networkless Linux test VM as /init.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
	"unsafe"
)

func run(file string, args ...string) bool {
	c := exec.Command(file, args...)
	c.Stdout = os.Stdout
	c.Stderr = os.Stdout
	if err := c.Run(); err != nil {
		fmt.Println("FAIL", file, err)
		return false
	}
	return true
}
func main() {
	if os.Getpid() != 1 {
		fmt.Println("Guest init only")
		return
	}
	syscall.Mount("proc", "/proc", "proc", 0, "")
	syscall.Mount("sysfs", "/sys", "sysfs", 0, "")
	syscall.Mount("devtmpfs", "/dev", "devtmpfs", 0, "")
	syscall.Mount("tmpfs", "/tmp", "tmpfs", 0, "size=144m")
	os.Setenv("HOME", "/tmp")
	os.Setenv("PATH", "/usr/bin:/bin")
	os.Setenv("LD_LIBRARY_PATH", "/lib")
	os.Setenv("GOMAXPROCS", "1")
	os.Setenv("GOMEMLIMIT", "140MiB")
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if err == nil {
		var req [40]byte
		copy(req[:], "lo")
		req[16] = 1
		_, _, err := syscall.Syscall(syscall.SYS_IOCTL, uintptr(fd), syscall.SIOCSIFFLAGS, uintptr(unsafe.Pointer(&req[0])))
		if err != 0 {
			fmt.Println(err)
		}
		syscall.Close(fd)
	}
	ok := run("/synko", "--version") && run("/synko", "--autoteste")
	if _, err := os.Stat("/link.test"); err == nil && ok {
		ok = run("/link.test", "-test.v", "-test.timeout=8m", "-test.run", "TestCopyExclusive|TestTwoDevices|TestSwitch|TestWireLimits|TestFilesPrivateAndPortable|TestClipsAndHistory")
	}
	if ok {
		fmt.Println("SYNKO_GUEST_PASS")
	} else {
		fmt.Println("SYNKO_GUEST_FAIL")
	}
	time.Sleep(150 * time.Millisecond)
	syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
	syscall.Reboot(syscall.LINUX_REBOOT_CMD_RESTART)
	select {}
}
