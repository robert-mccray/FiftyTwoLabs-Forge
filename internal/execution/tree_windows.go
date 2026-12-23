package execution

import (
	"os"
	"os/exec"
	"syscall"
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	createJobObject    = kernel32.NewProc("CreateJobObjectW")
	assignProcessToJob = kernel32.NewProc("AssignProcessToJobObject")
	terminateJobObject = kernel32.NewProc("TerminateJobObject")
)

const (
	processTerminate = 0x0001
	processSetQuota  = 0x0100
)

// processTree is a job object. Processes the adapter starts join it too.
type processTree struct{ job syscall.Handle }

func newProcessTree() (processTree, error) {
	job, _, err := createJobObject.Call(0, 0)
	if job == 0 {
		return processTree{}, err
	}
	return processTree{syscall.Handle(job)}, nil
}

func (processTree) prepare(*exec.Cmd) {}

func (t processTree) add(p *os.Process) error {
	process, err := syscall.OpenProcess(processTerminate|processSetQuota, false, uint32(p.Pid))
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(process)
	if ok, _, err := assignProcessToJob.Call(uintptr(t.job), uintptr(process)); ok == 0 {
		return err
	}
	return nil
}

func (t processTree) kill(p *os.Process) error {
	if ok, _, err := terminateJobObject.Call(uintptr(t.job), 1); ok == 0 {
		return err
	}
	// Covers a stop that arrives before the process has joined the job.
	return p.Kill()
}

func (t processTree) close() { _ = syscall.CloseHandle(t.job) }
