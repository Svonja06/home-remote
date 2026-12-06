//go:build linux

package main

import "os/exec"

func powerShutdown() error {
	return runPower("systemctl", "poweroff")
}

func powerReboot() error {
	return runPower("systemctl", "reboot")
}

func powerSleep() error {
	return runPower("systemctl", "suspend")
}

func runPower(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return errWithOut(err, out)
	}
	return nil
}

func powerHibernate() error {
	return runPower("systemctl", "hibernate")
}
