//go:build unix

package execution

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// processTree is the adapter's own process group. A process that deliberately
// starts a new session leaves it.
type processTree struct{}

func newProcessTree() (processTree, error) { return processTree{}, nil }

func (processTree) prepare(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func (processTree) add(*os.Process) error { return nil }

func (processTree) kill(p *os.Process) error {
	err := syscall.Kill(-p.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

func (processTree) close() {}
