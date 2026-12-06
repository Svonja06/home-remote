package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type fakePlat struct {
	s         Sample
	blockers  []string
	suspended int
	unloads   int
	limit     int
}

func (f *fakePlat) Sample(context.Context) Sample         { return f.s }
func (f *fakePlat) DeepBlockers(context.Context) []string { return f.blockers }
func (f *fakePlat) SetGPUPowerLimit(w int) error          { f.limit = w; return nil }
func (f *fakePlat) SuspendAI() (int, error)               { f.suspended = 2; return 2, nil }
func (f *fakePlat) ResumeAI() (int, error)                { n := f.suspended; f.suspended = 0; return n, nil }
func (f *fakePlat) UnloadOllama([]string) error           { f.unloads++; return nil }
func (f *fakePlat) Close()                                {}
func (f *fakePlat) AIMode(context.Context, bool, bool, time.Duration, func(string, ...any)) aiModeResult {
	return aiModeResult{OK: true}
}

func newTestPM(f *fakePlat, slept *atomic.Int32) (*PowerManager, *time.Time) {
	cfg := &PowerConfig{}
	cfg.applyDefaults()
	cfg.HoldFile = ""
	now := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	pm := NewPowerManager(cfg, f, Power{Sleep: func() error { slept.Add(1); return nil }, Shutdown: func() error { return nil }})
	pm.now = func() time.Time { return now }
	pm.start = now.Add(-time.Hour)
	pm.lastBusy = now
	return pm, &now
}

func coolSample() Sample {
	return Sample{GPU: GPUSample{OK: true, TempC: 45, DefaultLimitW: 220}, CPU: CPUSample{OK: true, TempC: 50},
		Presence: Presence{OK: true, UserLoggedIn: true, IdleSec: 3600}, Ollama: OllamaState{Up: true}}
}

func step(pm *PowerManager, now *time.Time, d time.Duration) {
	*now = now.Add(d)
	pm.Tick(context.Background())
}

func TestAutoOffAfterIdleAndCool(t *testing.T) {
	var slept atomic.Int32
	f := &fakePlat{s: coolSample()}
	pm, now := newTestPM(f, &slept)
	// not armed -> never
	for i := 0; i < 40; i++ {
		step(pm, now, 20*time.Second)
	}
	if slept.Load() != 0 {
		t.Fatal("slept while not armed")
	}
	pm.SetArmed(true, "test")
	for i := 0; i < 29; i++ {
		step(pm, now, 20*time.Second)
	}
	if slept.Load() != 0 {
		t.Fatal("slept before 10 min idle")
	}
	step(pm, now, 20*time.Second)
	step(pm, now, 20*time.Second)
	time.Sleep(2500 * time.Millisecond)
	if slept.Load() != 1 {
		t.Fatalf("expected sleep, decision=%q", pm.decision)
	}
}

func TestNoOffWhileUserActiveOrHot(t *testing.T) {
	var slept atomic.Int32
	f := &fakePlat{s: coolSample()}
	pm, now := newTestPM(f, &slept)
	pm.SetArmed(true, "test")
	f.s.Presence.IdleSec = 30
	for i := 0; i < 60; i++ {
		step(pm, now, 20*time.Second)
	}
	f.s.Presence.IdleSec = 3600
	f.s.GPU.TempC = 70        // above cool threshold 55, below warn 80
	for i := 0; i < 45; i++ { // 15 min: idle but warm
		step(pm, now, 20*time.Second)
	}
	if slept.Load() != 0 {
		t.Fatalf("slept while active/warm: %q", pm.decision)
	}
	f.blockers = []string{"rustdesk session"}
	f.s.GPU.TempC = 40
	step(pm, now, 20*time.Second)
	if slept.Load() != 0 || pm.decision[:7] != "blocked" {
		t.Fatalf("expected blocked, got %q", pm.decision)
	}
}

func TestThermalPauseAndResume(t *testing.T) {
	var slept atomic.Int32
	f := &fakePlat{s: coolSample()}
	pm, now := newTestPM(f, &slept)
	f.s.Ollama.Models = []string{"qwen"}
	f.s.Ollama.Active = []string{"qwen"}
	f.s.GPU.TempC = 82
	step(pm, now, 20*time.Second)
	if pm.therm != thermWarn || f.limit != 160 {
		t.Fatalf("warn: therm=%s limit=%d", pm.therm, f.limit)
	}
	f.s.GPU.TempC = 86
	step(pm, now, 20*time.Second)
	step(pm, now, 20*time.Second)
	if pm.therm != thermPaused || f.suspended == 0 {
		t.Fatalf("paused: therm=%s", pm.therm)
	}
	f.s.GPU.TempC = 70
	step(pm, now, 20*time.Second)
	if pm.therm != thermNormal || f.suspended != 0 || f.limit != 220 {
		t.Fatalf("resume: therm=%s susp=%d limit=%d", pm.therm, f.suspended, f.limit)
	}
	f.s.GPU.TempC = 90
	step(pm, now, 20*time.Second)
	if pm.therm != thermStop || f.unloads == 0 {
		t.Fatalf("crit: therm=%s", pm.therm)
	}
}
func (f *fakePlat) KeepAwake() {}
