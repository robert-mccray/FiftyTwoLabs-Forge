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
	thread32First           = kernel32.NewProc("Thread32First")
	thread32Next            = kernel32.NewProc("Thread32Next")
	openThread              = kernel32.NewProc("OpenThread")
	resumeThread            = kernel32.NewProc("ResumeThread")
)

const (
	processTerminate = 0x0001
	processSetQuota  = 0x0100

	createSuspended     = 0x0004
	threadSuspendResume = 0x0002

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

// prepare starts the adapter suspended, so none of its code runs, and it cannot
// exit, before add has put it in the job.
func (t *jobObject) prepare(cmd *exec.Cmd) {
	t.cmd = cmd
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createSuspended}
}

func (t *jobObject) add(p *os.Process) error {
	process, err := syscall.OpenProcess(processTerminate|processSetQuota, false, uint32(p.Pid))
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(process)
	if ok, _, err := assignProcessToJob.Call(uintptr(t.job), uintptr(process)); ok == 0 {
		return err
	}
	return resume(uint32(p.Pid))
}

// threadEntry is THREADENTRY32.
type threadEntry struct {
	size, usage, thread, process uint32
	basePriority, deltaPriority  int32
	flags                        uint32
}

// resume starts a suspended process. Go does not keep the handle of its first
// thread, so the thread is looked up by its process.
func resume(pid uint32) error {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(snapshot)
	resumed := false
	entry := threadEntry{size: uint32(unsafe.Sizeof(threadEntry{}))}
	ok, _, err := thread32First.Call(uintptr(snapshot), uintptr(unsafe.Pointer(&entry)))
	for ; ok != 0; ok, _, err = thread32Next.Call(uintptr(snapshot), uintptr(unsafe.Pointer(&entry))) {
		if entry.process != pid {
			continue
		}
		thread, _, err := openThread.Call(threadSuspendResume, 0, uintptr(entry.thread))
		if thread == 0 {
			return err
		}
		previous, _, err := resumeThread.Call(thread)
		_ = syscall.CloseHandle(syscall.Handle(thread))
		if uint32(previous) == ^uint32(0) {
			return err
		}
		resumed = true
	}
	if !errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
		return err
	}
	if !resumed {
		return errors.New("adapter has no thread to resume")
	}
	return nil
}

// kill always tries the adapter itself too: it may not have joined the job yet,
// or stopping the job may have failed.
func (t *jobObject) kill() error { return errors.Join(t.stop(), t.cmd.Process.Kill()) }

// wait can stop the job after the adapter is gone, because the job handle never
// refers to anything else.
func (t *jobObject) wait() (exit, stopped error) {
	exit = t.cmd.Wait()
	return exit, t.stop()
}

func (t *jobObject) stop() error {
	if ok, _, err := terminateJobObject.Call(uintptr(t.job), 1); ok == 0 {
		return err
	}
	return nil
}

func (t *jobObject) close() { _ = syscall.CloseHandle(t.job) }
