//go:build windows

package main

import "golang.org/x/sys/windows"

func createJobObject() (windows.Handle, error) {
	return windows.CreateJobObject(nil, nil)
}

func assignProcessToJob(job windows.Handle, pid int) error {
	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle)
	return windows.AssignProcessToJobObject(job, handle)
}
