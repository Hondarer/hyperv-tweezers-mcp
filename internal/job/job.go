// Package job ties child processes to this one with Windows job objects.
package job

import (
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Job kills its processes when it is closed, which also happens when this process ends in any way.
type Job struct{ handle windows.Handle }

// Start starts cmd in a new job. A process that cmd starts before it joins the job is not covered;
// cmd must therefore wait for its standard input before it starts any.
func Start(cmd *exec.Cmd) (*Job, error) {
	handle, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	j := &Job{handle}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE},
	}
	if _, err := windows.SetInformationJobObject(handle, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		j.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		j.Close()
		return nil, err
	}
	if err := j.assign(cmd.Process.Pid); err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		j.Close()
		return nil, err
	}
	return j, nil
}

func (j *Job) assign(pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	return windows.AssignProcessToJobObject(j.handle, h)
}

// Close kills the processes that are still running.
func (j *Job) Close() { windows.CloseHandle(j.handle) }
