package cli

import (
	"os"
	"syscall"
	"unsafe"
)

func IsTerminal(f *os.File) bool {
	var state syscall.Termios
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&state)))
	return errno == 0
}

const tcflsh = 0x540B

func flushInput(f *os.File) {
	syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), tcflsh, syscall.TCIFLUSH)
}
