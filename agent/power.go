package main

import (
	"fmt"
	"strings"
)

func errWithOut(err error, out []byte) error {
	s := strings.TrimSpace(string(out))
	if s == "" {
		return err
	}
	return fmt.Errorf("%w: %s", err, s)
}

// Power holds the privileged power actions so tests can stub them.
type Power struct {
	Shutdown func() error
	Reboot   func() error
	Sleep    func() error
	// Hibernate is optional (nil if unsupported).
	Hibernate func() error
}

func defaultPower() Power {
	return Power{Shutdown: powerShutdown, Reboot: powerReboot, Sleep: powerSleep, Hibernate: powerHibernate}
}
