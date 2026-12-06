package main

// PowerConfig controls the power & health manager (Desktop PC AI power rules).
// Every field has a conservative default; config.json may override any of them
// under the "power" key.
type PowerConfig struct {
	Enabled     *bool `json:"enabled"`     // default true on Windows
	PollSeconds int   `json:"pollSeconds"` // default 20

	// Idle / auto-off
	IdleMinutes           int    `json:"idleMinutes"`           // default 10
	AutoOff               string `json:"autoOff"`               // "ai-session" (default) | "always" | "off"
	OffAction             string `json:"offAction"`             // "auto" (default) | "sleep" | "shutdown" | "hibernate"
	S5WolVerified         bool   `json:"s5WolVerified"`         // auto may only pick shutdown when WoL from S5 was proven
	CoolMaxWaitMinutes    int    `json:"coolMaxWaitMinutes"`    // default 20: after idle+this, go off if temps are at least below warn
	BootGraceMinutes      int    `json:"bootGraceMinutes"`      // default 15
	BusyGPUUtilPct        int    `json:"busyGpuUtilPct"`        // default 20
	HoldFile              string `json:"holdFile"`              // default C:\Users\Public\HOME-REMOTE-KEEP-ON
	BlockOnDisplayRequest bool   `json:"blockOnDisplayRequest"` // default true (video playing etc.)
	BlockOnSystemRequest  bool   `json:"blockOnSystemRequest"`  // default true (downloads etc., audio streams ignored)

	// Thermal (°C). Defaults are conservative; override for your CPU/GPU.
	GPUWarnC   float64 `json:"gpuWarnC"`   // 80: lower GPU power limit
	GPUHotC    float64 `json:"gpuHotC"`    // 85: pause AI (suspend Ollama)
	GPUCritC   float64 `json:"gpuCritC"`   // 88: stop AI (unload models)
	GPUResumeC float64 `json:"gpuResumeC"` // 72
	GPUCoolC   float64 `json:"gpuCoolC"`   // 55: cool enough to power off
	CPUWarnC   float64 `json:"cpuWarnC"`   // 85
	CPUHotC    float64 `json:"cpuHotC"`    // 90
	CPUCritC   float64 `json:"cpuCritC"`   // 94
	CPUResumeC float64 `json:"cpuResumeC"` // 78
	CPUCoolC   float64 `json:"cpuCoolC"`   // 65

	GPUThrottleWatts int `json:"gpuThrottleWatts"` // 160 (override; many NVIDIA cards default near 200–450 W)
	PauseMaxMinutes  int `json:"pauseMaxMinutes"`  // 5: paused this long and still hot -> stop (unload)

	OllamaURL string `json:"ollamaUrl"` // default http://127.0.0.1:11434
}

func (p *PowerConfig) applyDefaults() {
	t := true
	if p.Enabled == nil {
		p.Enabled = &t
	}
	di := func(v *int, d int) {
		if *v <= 0 {
			*v = d
		}
	}
	df := func(v *float64, d float64) {
		if *v <= 0 {
			*v = d
		}
	}
	di(&p.PollSeconds, 20)
	di(&p.IdleMinutes, 10)
	di(&p.CoolMaxWaitMinutes, 20)
	di(&p.BootGraceMinutes, 15)
	di(&p.BusyGPUUtilPct, 20)
	di(&p.GPUThrottleWatts, 160)
	di(&p.PauseMaxMinutes, 5)
	if p.AutoOff == "" {
		p.AutoOff = "ai-session"
	}
	if p.OffAction == "" {
		p.OffAction = "auto"
	}
	if p.HoldFile == "" {
		p.HoldFile = `C:\Users\Public\HOME-REMOTE-KEEP-ON`
	}
	if p.OllamaURL == "" {
		p.OllamaURL = "http://127.0.0.1:11434"
	}
	df(&p.GPUWarnC, 80)
	df(&p.GPUHotC, 85)
	df(&p.GPUCritC, 88)
	df(&p.GPUResumeC, 72)
	df(&p.GPUCoolC, 55)
	df(&p.CPUWarnC, 85)
	df(&p.CPUHotC, 90)
	df(&p.CPUCritC, 94)
	df(&p.CPUResumeC, 78)
	df(&p.CPUCoolC, 65)
}
