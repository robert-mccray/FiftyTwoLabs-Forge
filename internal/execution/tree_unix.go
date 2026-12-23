//go:build unix

package execution

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// processGroup is the adapter's own process group. It has two limits: a process
// that starts a new session leaves the group, and the final stop runs after the
// adapter is reaped. If no helper is left by then, the system could in principle
// have given the same number to an unrelated group.
type processGroup struct{ cmd *exec.Cmd }

var newProcessTree = func() (processTree, error) { return &processGroup{}, nil }

func (g *processGroup) prepare(cmd *exec.Cmd) {
	g.cmd = cmd
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func (*processGroup) add(*os.Process) error { return nil }

func (g *processGroup) signal() error { return syscall.Kill(-g.cmd.Process.Pid, syscall.SIGKILL) }

func (g *processGroup) kill() error {
	err := g.signal()
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

func (g *processGroup) stop() error {
	if err := g.signal(); !errors.Is(err, syscall.ESRCH) {
		return err
	}
	return nil // nothing was left to stop
}

func (*processGroup) close() {}
