package lease

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

var lockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

const (
	failImmediately = 0x1
	exclusive       = 0x2
	lockViolation   = syscall.Errno(33) // ERROR_LOCK_VIOLATION
)

// lock takes the lock without waiting. Windows also blocks reading and writing
// the locked bytes, so it locks one byte far past the end of the contents.
func lock(f *os.File) error {
	at := syscall.Overlapped{OffsetHigh: 1}
	ok, _, err := lockFileEx.Call(f.Fd(), failImmediately|exclusive, 0, 1, 0, uintptr(unsafe.Pointer(&at)))
	if ok != 0 {
		return nil
	}
	if errors.Is(err, lockViolation) {
		return ErrActive
	}
	return err
}
