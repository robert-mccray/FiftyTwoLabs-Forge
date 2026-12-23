//go:build linux || darwin

package execution

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// processGroup is the adapter's own process group. A process that starts a new
// session leaves it.
//
// The group's number is the adapter's process ID, which the system can reuse
// once the adapter is reaped. So the group is only ever signalled before that.
type processGroup struct {
	cmd *exec.Cmd

	mu     sync.Mutex
	closed bool // set before the adapter is reaped; no signals after this
}

var newProcessTree = func() (processTree, error) { return &processGroup{}, nil }

func (g *processGroup) prepare(cmd *exec.Cmd) {
	g.cmd = cmd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func (*processGroup) add(*os.Process) error { return nil }

func (g *processGroup) kill() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return os.ErrProcessDone
	}
	return g.signal()
}

// signal is called with mu held and the adapter not yet reaped.
func (g *processGroup) signal() error {
	err := syscall.Kill(-g.cmd.Process.Pid, syscall.SIGKILL)
	if runtime.GOOS == "darwin" && errors.Is(err, syscall.EPERM) {
		return nil // macOS reports this when only the exited adapter is left
	}
	return err
}

func (g *processGroup) wait() (exit, stopped error) {
	stopped = waitExited(g.cmd.Process.Pid)
	g.mu.Lock()
	if stopped == nil {
		stopped = g.signal()
	} else {
		_ = g.cmd.Process.Kill() // the group may no longer be safe to signal
	}
	g.closed = true
	g.mu.Unlock()
	return g.cmd.Wait(), stopped
}

func (*processGroup) close() {}

// waitExited blocks until a child exits, but leaves it unreaped so that its
// process ID stays reserved.
func waitExited(pid int) error {
	const byPID = 1     // P_PID
	var info [16]uint64 // siginfo_t is at most 128 bytes
	for {
		_, _, errno := syscall.Syscall6(syscall.SYS_WAITID, byPID, uintptr(pid),
			uintptr(unsafe.Pointer(&info)), syscall.WEXITED|syscall.WNOWAIT, 0, 0)
		if errno == 0 {
			return nil
		}
		if errno != syscall.EINTR {
			return errno
		}
	}
}
