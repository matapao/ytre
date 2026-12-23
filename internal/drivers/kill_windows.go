//go:build windows

package drivers

import (
	"context"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"
)

// noConsole keeps a headless program off the desktop and independent of
// the caller's terminal. Its standard handles still carry the protocol.
func noConsole(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll") // a known DLL: always the system's own
	createJobObject  = kernel32.NewProc("CreateJobObjectW")
	setJobLimits     = kernel32.NewProc("SetInformationJobObject")
	assignProcessJob = kernel32.NewProc("AssignProcessToJobObject")
	terminateJob     = kernel32.NewProc("TerminateJobObject")
)

const (
	jobExtendedLimits = 9      // JobObjectExtendedLimitInformation
	killOnJobClose    = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	processSetQuota   = 0x0100
	processTerminate  = 0x0001
	stoppedExit       = 1 // the exit code of a stopped process, as Process.Kill gives
)

// jobLimits is JOBOBJECT_EXTENDED_LIMIT_INFORMATION.
type jobLimits struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
	IoInfo                  [6]uint64 // IO_COUNTERS
	ProcessMemoryLimit      uintptr
	JobMemoryLimit          uintptr
	PeakProcessMemoryUsed   uintptr
	PeakJobMemoryUsed       uintptr
}

// job is a run's Job Object: closing it ends every process in it. A runtime
// npm installed runs as cmd.exe starting node, which starts more.
type job struct {
	mu     sync.Mutex
	handle syscall.Handle
	closed bool
}

var jobs sync.Map // *exec.Cmd → *job, from Command until the run has ended

// prepareRuntime keeps the runtime off the desktop and in a Job Object
// (contain). cmd.exe, which runs npm's .cmd, looks for the node it names in
// the current folder before PATH: that is the turn's, which an app writes to,
// so it is told not to.
func prepareRuntime(_ context.Context, cmd *exec.Cmd) {
	noConsole(cmd)
	cmd.Env = withEnv(cmd.Env, "NoDefaultCurrentDirectoryInExePath", "1")
	j := &job{}
	jobs.Store(cmd, j)
	cmd.Cancel = func() error { return j.end(cmd) }
}

// contain puts the started runtime in a Job Object of its own, before it
// has started anything: what it starts is in the job too.
func contain(cmd *exec.Cmd) {
	v, _ := jobs.Load(cmd)
	j, ok := v.(*job)
	if !ok {
		return
	}
	h, err := newJob(uint32(cmd.Process.Pid)) //nolint:gosec // a process id Windows gave, which fits
	j.mu.Lock()
	defer j.mu.Unlock()
	switch {
	case err != nil:
	case j.closed: // stopped meanwhile: closing the job ends it
		_ = syscall.CloseHandle(h)
	default:
		j.handle = h
	}
}

func newJob(pid uint32) (syscall.Handle, error) {
	r, _, err := createJobObject.Call(0, 0)
	if r == 0 {
		return 0, err
	}
	h := syscall.Handle(r)
	limits := jobLimits{LimitFlags: killOnJobClose}
	if r, _, err := setJobLimits.Call(uintptr(h), jobExtendedLimits, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); r == 0 { //nolint:gosec // the Win32 API takes the limits by address
		_ = syscall.CloseHandle(h)
		return 0, err
	}
	p, err := syscall.OpenProcess(processSetQuota|processTerminate, false, pid)
	if err != nil {
		_ = syscall.CloseHandle(h)
		return 0, err
	}
	defer func() { _ = syscall.CloseHandle(p) }()
	if r, _, err := assignProcessJob.Call(uintptr(h), uintptr(p)); r == 0 {
		_ = syscall.CloseHandle(h)
		return 0, err
	}
	return h, nil
}

// end ends every process in the run's job, each with a failed exit (closing
// the job alone would end them with exit code 0), and closes it; without a
// job, it ends the runtime alone.
func (j *job) end(cmd *exec.Cmd) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return nil
	}
	j.closed = true
	if j.handle != 0 {
		r, _, err := terminateJob.Call(uintptr(j.handle), stoppedExit)
		if closed := syscall.CloseHandle(j.handle); r != 0 {
			return closed
		}
		return err
	}
	if cmd.Process != nil {
		return cmd.Process.Kill()
	}
	return nil
}

// endLeft: release ends what an ended runtime left, as its job closes.
func endLeft(*exec.Cmd) {}

// release closes the job of a run that has ended, and with it what the run
// left running.
func release(cmd *exec.Cmd) {
	v, _ := jobs.LoadAndDelete(cmd)
	if j, ok := v.(*job); ok {
		_ = j.end(cmd)
	}
}
