//go:build windows

package main

import (
	"fmt"
	"os/exec"

	"golang.org/x/sys/windows"
)

func powerShutdown() error {
	return runPower("shutdown", "/s", "/t", "0", "/f")
}

func powerReboot() error {
	return runPower("shutdown", "/r", "/t", "0", "/f")
}

var procSetSuspendState = windows.NewLazySystemDLL("powrprof.dll").NewProc("SetSuspendState")

// powerSleep requests S3 sleep by calling SetSuspendState(FALSE, FALSE, FALSE)
// directly. (The old "rundll32 powrprof.dll,SetSuspendState 0,1,0" trick
// hibernates when hibernation is enabled, which breaks WoL without BIOS S4/S5
// wake support.)
func powerSleep() error {
	if err := enablePrivilege("SeShutdownPrivilege"); err != nil {
		return err
	}
	r, _, e := procSetSuspendState.Call(0, 0, 0)
	if r == 0 {
		return fmt.Errorf("SetSuspendState: %v", e)
	}
	return nil
}

func powerHibernate() error {
	return runPower("shutdown", "/h")
}

func enablePrivilege(name string) error {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(name), &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil)
}

func runPower(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return errWithOut(err, out)
	}
	return nil
}
