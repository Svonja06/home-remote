//go:build !windows

package main

import (
	"context"
	"fmt"
	"time"
)

// On non-Windows hosts the power manager is not used (Laptop is always-on).
type stubPlatform struct{ ollamaURL string }

func newPlatform(cfg *PowerConfig) (Platform, error) {
	return nil, fmt.Errorf("power manager is Windows-only")
}

func (stubPlatform) Sample(ctx context.Context) Sample         { return Sample{} }
func (stubPlatform) DeepBlockers(ctx context.Context) []string { return nil }
func (stubPlatform) SetGPUPowerLimit(int) error                { return nil }
func (stubPlatform) SuspendAI() (int, error)                   { return 0, nil }
func (stubPlatform) ResumeAI() (int, error)                    { return 0, nil }
func (stubPlatform) UnloadOllama([]string) error               { return nil }
func (stubPlatform) Close()                                    {}
func (stubPlatform) KeepAwake()                                {}
func (stubPlatform) AIMode(context.Context, bool, bool, time.Duration, func(string, ...any)) aiModeResult {
	return aiModeResult{Skipped: "windows only"}
}

func runPresenceMode() int { fmt.Println(`{"ok":false,"err":"windows only"}`); return 1 }

func runCloseWindowsMode(string) int { return 1 }
