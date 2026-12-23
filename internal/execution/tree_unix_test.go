//go:build linux || darwin

package execution

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
)

// The group's number is only safe to signal while the adapter is unreaped.
func TestGroupIsNotSignalledAfterTheAdapterIsReaped(t *testing.T) {
	cmd := exec.Command("sh", "-c", "exit 3")
	tree, err := newProcessTree()
	if err != nil {
		t.Fatal(err)
	}
	tree.prepare(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	if err := waitExited(pid); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(pid, 0); err != nil {
		t.Errorf("process ID was released before the group was stopped: %v", err)
	}
	exit, stopped := tree.wait()
	var status *exec.ExitError
	if !errors.As(exit, &status) || status.ExitCode() != 3 || stopped != nil {
		t.Errorf("exit %v, stopped %v", exit, stopped)
	}
	if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("adapter was not reaped: %v", err)
	}
	// A late cancel must not reach whatever has the number now.
	if err := tree.kill(); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("late kill returned %v", err)
	}
}
