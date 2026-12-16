//go:build windows

package daemon

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

const (
	processQueryLimitedInformation = 0x1000
	stillActive                    = 259
	ctrlBreakEvent                 = 1
)

var (
	modkernel32                  = syscall.NewLazyDLL("kernel32.dll")
	procGetExitCodeProcess       = modkernel32.NewProc("GetExitCodeProcess")
	procGenerateConsoleCtrlEvent = modkernel32.NewProc("GenerateConsoleCtrlEvent")
)

// Detach configures the command to run in a new process group, detached from
// the parent console. On Windows this sets CREATE_NEW_PROCESS_GROUP.
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

// isProcessAlive checks whether a process with the given PID is running.
func isProcessAlive(pid int) bool {
	handle, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(handle)

	var exitCode uint32
	ret, _, _ := procGetExitCodeProcess.Call(uintptr(handle), uintptr(unsafe.Pointer(&exitCode)))
	if ret == 0 {
		return false
	}
	return exitCode == stillActive
}

// SendStop sends a CTRL_BREAK_EVENT to the target process group created with
// CREATE_NEW_PROCESS_GROUP.
func SendStop(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("invalid pid: %d", pid)
	}
	ret, _, callErr := procGenerateConsoleCtrlEvent.Call(
		uintptr(ctrlBreakEvent),
		uintptr(uint32(pid)),
	)
	if ret == 0 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return callErr
		}
		return fmt.Errorf("GenerateConsoleCtrlEvent failed for pid %d", pid)
	}
	return nil
}

// ForceKill forcefully terminates the process.
func ForceKill(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}
