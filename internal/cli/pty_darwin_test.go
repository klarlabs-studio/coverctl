package cli

import (
	"bytes"
	"os"
	"syscall"
	"testing"
	"unsafe"
)

// terminalFile opens a pseudo-terminal of the test's own.
func terminalFile(t *testing.T) *os.File {
	t.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })
	var name [128]byte
	for request, arg := range map[uintptr]uintptr{syscall.TIOCPTYGRANT: 0, syscall.TIOCPTYUNLK: 0} {
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), request, arg); errno != 0 {
			t.Skipf("no pseudo-terminal: %v", errno)
		}
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, master.Fd(), syscall.TIOCPTYGNAME, uintptr(unsafe.Pointer(&name[0]))); errno != 0 {
		t.Skipf("no pseudo-terminal: %v", errno)
	}
	tty, err := os.OpenFile(string(name[:bytes.IndexByte(name[:], 0)]), os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	t.Cleanup(func() { _ = tty.Close() })
	return tty
}
