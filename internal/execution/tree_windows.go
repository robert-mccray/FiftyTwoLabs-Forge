package execution

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	createJobObject         = kernel32.NewProc("CreateJobObjectW")
	setInformationJobObject = kernel32.NewProc("SetInformationJobObject")
	assignProcessToJob      = kernel32.NewProc("AssignProcessToJobObject")
	terminateJobObject      = kernel32.NewProc("TerminateJobObject")
)

const (
	processTerminate = 0x0001
	processSetQuota  = 0x0100

	extendedLimitInformation = 9
	limitKillOnJobClose      = 0x2000
)

// jobObject holds the adapter and every process it starts. Windows stops them
// when the last handle closes, which also covers Forge itself being killed.
type jobObject struct {
	job syscall.Handle
	cmd *exec.Cmd
}

var newProcessTree = func() (processTree, error) {
	job, _, err := createJobObject.Call(0, 0)
	if job == 0 {
		return nil, err
	}
	t := &jobObject{job: syscall.Handle(job)}
	// JOBOBJECT_EXTENDED_LIMIT_INFORMATION, all zero except LimitFlags. The flags
	// are at byte 16 on every architecture; only the total size differs.
	var info [18]uint64
	info[2] = limitKillOnJobClose
	size := unsafe.Sizeof(info)
	if unsafe.Sizeof(uintptr(0)) == 4 {
		size = 112
	}
	if ok, _, err := setInformationJobObject.Call(job, extendedLimitInformation, uintptr(unsafe.Pointer(&info)), size); ok == 0 {
		t.close()
		return nil, err
	}
	return t, nil
}

func (t *jobObject) prepare(cmd *exec.Cmd) { t.cmd = cmd }

func (t *jobObject) add(p *os.Process) error {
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

// kill always tries the adapter itself too: it may not have joined the job yet,
// or stopping the job may have failed.
func (t *jobObject) kill() error { return errors.Join(t.stop(), t.cmd.Process.Kill()) }

func (t *jobObject) stop() error {
	if ok, _, err := terminateJobObject.Call(uintptr(t.job), 1); ok == 0 {
		return err
	}
	return nil
}

func (t *jobObject) close() { _ = syscall.CloseHandle(t.job) }
