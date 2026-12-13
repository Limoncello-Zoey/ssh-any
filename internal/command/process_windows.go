package command

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func start(cmd *exec.Cmd) (process, error) {
	job, err := NewJob()
	if err != nil {
		return process{}, err
	}
	// Assign the job before the first user instruction can run or spawn a child.
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW
	if err := cmd.Start(); err != nil {
		job.Close()
		return process{}, err
	}
	if err := resumeInJob(uint32(cmd.Process.Pid), job); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		job.Close()
		return process{}, err
	}
	return process{kill: job.Kill, close: job.Close, signal: job.Signal}, nil
}

// Job owns the native process tree. Assign a suspended process before resuming it.
type Job windows.Handle

func NewJob() (Job, error) {
	handle, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(handle, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(handle)
		return 0, err
	}
	return Job(handle), nil
}

func (j Job) Assign(process windows.Handle) error {
	return windows.AssignProcessToJobObject(windows.Handle(j), process)
}

func (j Job) Kill() { _ = windows.TerminateJobObject(windows.Handle(j), 1) }

func (j Job) Close() { _ = windows.CloseHandle(windows.Handle(j)) }

func (j Job) Signal(name string) bool {
	var code uint32
	switch name {
	case "INT":
		code = 130
	case "KILL":
		code = 137
	case "TERM":
		code = 143
	default:
		return false
	}
	return windows.TerminateJobObject(windows.Handle(j), code) == nil
}

func resumeInJob(pid uint32, job Job) error {
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(p)
	if err := job.Assign(p); err != nil {
		return err
	}
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ThreadEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != pid {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(thread)
		_, err = windows.ResumeThread(thread)
		return err
	}
	return fmt.Errorf("could not find the suspended command thread: %w", err)
}
