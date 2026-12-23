//go:build unix

package lease

import (
	"errors"
	"os"
	"syscall"
)

// lock takes the lock without waiting. Go opens files close-on-exec, so the
// processes Forge starts do not keep it.
func lock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return ErrActive
		}
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
