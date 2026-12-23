package execution

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/robert-mccray/FiftyTwoLabs-Forge/internal/runner"
)

func sleeper(t *testing.T) (*exec.Cmd, func() bool) {
	t.Helper()
	python, err := runner.Python()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "-I", "-c", "import time; time.sleep(60)")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-done })
	return cmd, func() bool {
		select {
		case <-done:
			return true
		case <-time.After(10 * time.Second):
			return false
		}
	}
}

func TestKillStopsTheAdapterWhenTheJobCannotBeStopped(t *testing.T) {
	cmd, exited := sleeper(t)
	broken := &jobObject{cmd: cmd} // no job, so TerminateJobObject fails
	if err := broken.stop(); err == nil {
		t.Error("stop did not report the failure")
	}
	if err := broken.kill(); err == nil {
		t.Error("kill did not report the failure")
	}
	if !exited() {
		t.Error("adapter was left running")
	}
}

// Closing the only handle is what Windows does when Forge itself is killed.
func TestClosingTheJobStopsTheAdapter(t *testing.T) {
	cmd, exited := sleeper(t)
	tree, err := newProcessTree()
	if err != nil {
		t.Fatal(err)
	}
	tree.prepare(cmd)
	err = tree.add(cmd.Process)
	tree.close()
	if err != nil {
		t.Fatal(err)
	}
	if !exited() {
		t.Error("adapter outlived its job")
	}
}

// Without this, an adapter could exit or start a helper before joining the job.
func TestAdapterDoesNotRunBeforeItIsContained(t *testing.T) {
	python, err := runner.Python()
	if err != nil {
		t.Fatal(err)
	}
	mark := filepath.Join(t.TempDir(), "ran")
	cmd := exec.Command(python, "-I", "-c", "import sys; open(sys.argv[1], 'w').close()", mark)
	tree, err := newProcessTree()
	if err != nil {
		t.Fatal(err)
	}
	defer tree.close()
	tree.prepare(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	_, before := os.Stat(mark)
	contained := tree.add(cmd.Process)
	if contained != nil {
		_ = cmd.Process.Kill()
	}
	finished := cmd.Wait()
	if !os.IsNotExist(before) {
		t.Errorf("adapter ran before it was contained: %v", before)
	}
	if contained != nil || finished != nil {
		t.Fatalf("contain: %v, finish: %v", contained, finished)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Errorf("adapter never ran: %v", err)
	}
}
