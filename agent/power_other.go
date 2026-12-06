//go:build !linux && !windows

package main

import "fmt"

func powerShutdown() error  { return fmt.Errorf("shutdown not supported on this OS") }
func powerReboot() error    { return fmt.Errorf("reboot not supported on this OS") }
func powerSleep() error     { return fmt.Errorf("sleep not supported on this OS") }
func powerHibernate() error { return fmt.Errorf("hibernate not supported on this OS") }
