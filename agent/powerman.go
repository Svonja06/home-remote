package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"sort"
	"sync"
	"time"
)

// GPUSample is one nvidia-smi reading.
type GPUSample struct {
	OK            bool    `json:"ok"`
	Name          string  `json:"name,omitempty"`
	TempC         float64 `json:"tempC"`
	UtilPct       float64 `json:"utilPct"`
	PowerW        float64 `json:"powerW"`
	PowerLimitW   float64 `json:"powerLimitW"`
	DefaultLimitW float64 `json:"defaultLimitW"`
	MemUsedMiB    float64 `json:"memUsedMiB"`
	MemTotalMiB   float64 `json:"memTotalMiB"`
	Err           string  `json:"err,omitempty"`
}

// CPUSample comes from the LibreHardwareMonitor helper.
type CPUSample struct {
	OK      bool    `json:"ok"`
	TempC   float64 `json:"tempC"`
	LoadPct float64 `json:"loadPct"`
	PowerW  float64 `json:"powerW"`
	AgeSec  int64   `json:"ageSec"`
	Err     string  `json:"err,omitempty"`
}

// Presence describes the interactive console user.
type Presence struct {
	OK           bool   `json:"ok"`
	UserLoggedIn bool   `json:"userLoggedIn"`
	IdleSec      int64  `json:"idleSec"`
	Fullscreen   bool   `json:"fullscreen"`
	NotifyState  int    `json:"notifyState"` // SHQueryUserNotificationState
	Err          string `json:"err,omitempty"`
}

// OllamaState is from GET /api/ps.
type OllamaState struct {
	Up     bool     `json:"up"`
	Models []string `json:"models"`
	Active []string `json:"active,omitempty"` // loaded with a normal keep_alive (recent use)
	Err    string   `json:"err,omitempty"`
}

type Sample struct {
	Time     time.Time   `json:"time"`
	GPU      GPUSample   `json:"gpu"`
	CPU      CPUSample   `json:"cpu"`
	Presence Presence    `json:"presence"`
	Ollama   OllamaState `json:"ollama"`
}

// Platform is the OS-specific side of the manager (stubbed in tests).
type Platform interface {
	Sample(ctx context.Context) Sample
	// DeepBlockers runs the expensive checks (RustDesk session, power requests).
	DeepBlockers(ctx context.Context) []string
	SetGPUPowerLimit(watts int) error
	SuspendAI() (int, error) // returns number of processes suspended
	ResumeAI() (int, error)
	UnloadOllama(models []string) error
	// KeepAwake resets the Windows idle timer once (stops the 2-minute
	// "unattended wake" re-sleep after WoL while we still want Desktop PC on).
	KeepAwake()
	AIMode(ctx context.Context, dryRun, force bool, minIdle time.Duration, logf func(string, ...any)) aiModeResult
	Close()
}

type job struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Started time.Time `json:"started"`
	Expires time.Time `json:"expires"`
	Heavy   bool      `json:"heavy"`
}

type event struct {
	Time time.Time `json:"time"`
	Msg  string    `json:"msg"`
}

const (
	thermNormal = "normal"
	thermWarn   = "warn"    // GPU power limit lowered
	thermPaused = "paused"  // Ollama suspended
	thermStop   = "stopped" // models unloaded, waiting to cool
)

type PowerManager struct {
	cfg   *PowerConfig
	plat  Platform
	power Power
	now   func() time.Time

	mu           sync.Mutex
	start        time.Time
	last         Sample
	lastTick     time.Time
	lastBusy     time.Time
	busyReasons  []string
	armed        bool
	armedReason  string
	holdUntil    time.Time
	jobs         map[string]*job
	therm        string
	pausedAt     time.Time
	powerLowered bool
	hotCount     int
	offPending   bool
	decision     string
	blockers     []string
	events       []event
	lastOff      time.Time
	lastOffKind  string
}

func NewPowerManager(cfg *PowerConfig, plat Platform, power Power) *PowerManager {
	n := time.Now()
	return &PowerManager{cfg: cfg, plat: plat, power: power, now: time.Now, start: n, lastBusy: n, jobs: map[string]*job{}, therm: thermNormal}
}

func (m *PowerManager) logf(format string, a ...any) {
	msg := fmt.Sprintf(format, a...)
	log.Print("power: " + msg)
	m.events = append(m.events, event{Time: m.now(), Msg: msg})
	if len(m.events) > 60 {
		m.events = m.events[len(m.events)-60:]
	}
}

func (m *PowerManager) Run(ctx context.Context) {
	t := time.NewTicker(time.Duration(m.cfg.PollSeconds) * time.Second)
	defer t.Stop()
	m.Tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.Tick(ctx)
		}
	}
}

func (m *PowerManager) holdActive(now time.Time) (bool, string) {
	if now.Before(m.holdUntil) {
		return true, "hold until " + m.holdUntil.Format("15:04")
	}
	if m.cfg.HoldFile != "" {
		if _, err := os.Stat(m.cfg.HoldFile); err == nil {
			return true, "hold file " + m.cfg.HoldFile
		}
	}
	return false, ""
}

func (m *PowerManager) Tick(ctx context.Context) {
	s := m.plat.Sample(ctx)
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	s.Time = now

	// Time jump => we were asleep. Treat as a fresh start; a person or the
	// laptop woke us, and the laptop re-arms an AI session explicitly.
	if !m.lastTick.IsZero() && now.Sub(m.lastTick) > 3*time.Duration(m.cfg.PollSeconds)*time.Second+30*time.Second {
		m.logf("resumed after %s gap; armed so it can go back to sleep when idle again", now.Sub(m.lastTick).Round(time.Second))
		m.armed, m.armedReason = true, "resumed from sleep"
		m.lastBusy = now
		m.start = now
		m.offPending = false
	}
	m.lastTick = now
	m.last = s

	// Expire job leases.
	for id, j := range m.jobs {
		if now.After(j.Expires) {
			m.logf("job %q lease expired", j.Name)
			delete(m.jobs, id)
		}
	}

	m.thermal(s, now)

	// Activity.
	var busy []string
	if len(m.jobs) > 0 {
		busy = append(busy, fmt.Sprintf("%d job(s) active", len(m.jobs)))
	}
	if len(s.Ollama.Active) > 0 {
		busy = append(busy, "ollama model in use")
	}
	if len(s.Ollama.Models) > 0 {
		if !m.armed {
			m.armed, m.armedReason = true, "ollama used"
			m.logf("armed auto-off: ollama model loaded")
		}
	}
	if s.GPU.OK && s.GPU.UtilPct >= float64(m.cfg.BusyGPUUtilPct) {
		busy = append(busy, fmt.Sprintf("gpu %.0f%%", s.GPU.UtilPct))
	}
	idleLimit := int64(m.cfg.IdleMinutes) * 60
	if s.Presence.UserLoggedIn && s.Presence.IdleSec < idleLimit {
		busy = append(busy, fmt.Sprintf("user input %ds ago", s.Presence.IdleSec))
	}
	if !s.Presence.OK && s.Presence.Err != "" {
		busy = append(busy, "presence unknown")
	}
	if s.Presence.Fullscreen {
		busy = append(busy, "fullscreen app")
	}
	if h, why := m.holdActive(now); h {
		busy = append(busy, why)
	}
	if m.therm == thermPaused || m.therm == thermStop {
		busy = append(busy, "thermal "+m.therm)
	}
	m.busyReasons = busy
	if len(busy) > 0 {
		m.lastBusy = now
	}

	m.decide(ctx, s, now)
	hold, _ := m.holdActive(now)
	if !m.offPending && (m.armed || len(m.jobs) > 0 || hold) {
		m.plat.KeepAwake()
	}
}

func (m *PowerManager) thermal(s Sample, now time.Time) {
	c := m.cfg
	g, cpu := s.GPU.TempC, s.CPU.TempC
	gOK, cOK := s.GPU.OK, s.CPU.OK
	crit := (gOK && g >= c.GPUCritC) || (cOK && cpu >= c.CPUCritC)
	hot := (gOK && g >= c.GPUHotC) || (cOK && cpu >= c.CPUHotC)
	warn := (gOK && g >= c.GPUWarnC) || (cOK && cpu >= c.CPUWarnC)
	cool := (!gOK || g <= c.GPUResumeC) && (!cOK || cpu <= c.CPUResumeC)
	aiActive := len(s.Ollama.Models) > 0 || len(m.jobs) > 0
	if hot {
		m.hotCount++
	} else {
		m.hotCount = 0
	}

	switch {
	case crit && aiActive:
		if m.therm == thermPaused {
			if n, err := m.plat.ResumeAI(); err != nil {
				m.logf("resume before stop failed: %v", err)
			} else {
				m.logf("resumed %d ollama process(es) to unload them", n)
			}
		}
		if err := m.plat.UnloadOllama(s.Ollama.Models); err != nil {
			m.logf("unload failed: %v", err)
		}
		if m.therm != thermStop {
			m.logf("CRITICAL gpu=%.0f cpu=%.0f: stopped AI (models unloaded)", g, cpu)
		}
		m.therm = thermStop
		m.lowerPower(true)
	case hot && m.hotCount >= 2 && aiActive && m.therm != thermPaused && m.therm != thermStop:
		m.lowerPower(true)
		n, err := m.plat.SuspendAI()
		if err != nil || n == 0 {
			m.logf("hot gpu=%.0f cpu=%.0f: suspend failed (%v, n=%d); unloading", g, cpu, err, n)
			_ = m.plat.UnloadOllama(s.Ollama.Models)
			m.therm = thermStop
		} else {
			m.logf("HOT gpu=%.0f cpu=%.0f: paused AI (%d ollama process(es) suspended)", g, cpu, n)
			m.therm = thermPaused
			m.pausedAt = now
		}
	case m.therm == thermPaused && now.Sub(m.pausedAt) >= time.Duration(c.PauseMaxMinutes)*time.Minute && !cool:
		_, _ = m.plat.ResumeAI()
		_ = m.plat.UnloadOllama(s.Ollama.Models)
		m.logf("still hot after %d min pause: stopped AI (models unloaded)", c.PauseMaxMinutes)
		m.therm = thermStop
	case cool && m.therm != thermNormal:
		if m.therm == thermPaused {
			n, err := m.plat.ResumeAI()
			m.logf("cooled (gpu=%.0f cpu=%.0f): resumed %d ollama process(es) err=%v", g, cpu, n, err)
		} else {
			m.logf("cooled (gpu=%.0f cpu=%.0f): back to normal", g, cpu)
		}
		m.lowerPower(false)
		m.therm = thermNormal
	case warn && aiActive && m.therm == thermNormal:
		m.lowerPower(true)
		m.therm = thermWarn
		m.logf("warm gpu=%.0f cpu=%.0f: GPU power limit lowered to %dW", g, cpu, c.GPUThrottleWatts)
	case m.therm == thermWarn && !aiActive && cool:
		m.lowerPower(false)
		m.therm = thermNormal
	}
	if m.powerLowered && m.therm == thermNormal {
		m.lowerPower(false)
	}
}

func (m *PowerManager) lowerPower(lower bool) {
	if lower == m.powerLowered {
		return
	}
	w := m.cfg.GPUThrottleWatts
	if !lower {
		w = int(m.last.GPU.DefaultLimitW)
		if w <= 0 {
			w = 220
		}
	}
	if err := m.plat.SetGPUPowerLimit(w); err != nil {
		m.logf("set GPU power limit %dW failed: %v", w, err)
		return
	}
	m.powerLowered = lower
	if !lower {
		m.logf("GPU power limit restored to %dW", w)
	}
}

func (m *PowerManager) cool(s Sample) bool {
	return (!s.GPU.OK || s.GPU.TempC <= m.cfg.GPUCoolC) && (!s.CPU.OK || s.CPU.TempC <= m.cfg.CPUCoolC)
}

func (m *PowerManager) belowWarn(s Sample) bool {
	return (!s.GPU.OK || s.GPU.TempC < m.cfg.GPUWarnC) && (!s.CPU.OK || s.CPU.TempC < m.cfg.CPUWarnC)
}

func (m *PowerManager) offKind(s Sample) string {
	switch m.cfg.OffAction {
	case "sleep", "shutdown", "hibernate":
		return m.cfg.OffAction
	}
	if m.cfg.S5WolVerified && !s.Presence.UserLoggedIn {
		return "shutdown"
	}
	return "sleep"
}

func (m *PowerManager) decide(ctx context.Context, s Sample, now time.Time) {
	m.blockers = nil
	idleFor := now.Sub(m.lastBusy)
	need := time.Duration(m.cfg.IdleMinutes) * time.Minute
	switch {
	case !*m.cfg.Enabled || m.cfg.AutoOff == "off":
		m.decision = "auto-off disabled"
		return
	case m.cfg.AutoOff != "always" && !m.armed:
		m.decision = "stay on (no AI session armed)"
		return
	case m.offPending:
		m.decision = "power-off in progress"
		return
	case now.Sub(m.start) < time.Duration(m.cfg.BootGraceMinutes)*time.Minute:
		m.decision = "stay on (boot grace)"
		return
	case len(m.busyReasons) > 0:
		m.decision = "busy: " + joinReasons(m.busyReasons)
		return
	case idleFor < need:
		m.decision = fmt.Sprintf("idle %s of %s", idleFor.Round(time.Second), need)
		return
	}
	if !m.cool(s) {
		if !(idleFor >= need+time.Duration(m.cfg.CoolMaxWaitMinutes)*time.Minute && m.belowWarn(s)) {
			m.decision = fmt.Sprintf("idle, waiting to cool (gpu %.0f/%.0f, cpu %.0f/%.0f)", s.GPU.TempC, m.cfg.GPUCoolC, s.CPU.TempC, m.cfg.CPUCoolC)
			return
		}
	}
	// Expensive checks only now. Unlock while they run.
	m.mu.Unlock()
	bl := m.plat.DeepBlockers(ctx)
	m.mu.Lock()
	if len(bl) > 0 {
		m.blockers = bl
		m.decision = "blocked: " + joinReasons(bl)
		m.lastBusy = now // restart the idle window; recheck in idleMinutes
		return
	}
	kind := m.offKind(s)
	fn := map[string]func() error{"sleep": m.power.Sleep, "shutdown": m.power.Shutdown, "hibernate": m.power.Hibernate}[kind]
	if fn == nil {
		m.decision = "no " + kind + " action available"
		return
	}
	m.offPending = true
	m.lastOff, m.lastOffKind = now, kind
	m.decision = kind + " now"
	m.logf("auto-%s: idle %s, gpu %.0fC cpu %.0fC (armed: %s)", kind, idleFor.Round(time.Second), s.GPU.TempC, s.CPU.TempC, m.armedReason)
	go func() {
		time.Sleep(2 * time.Second)
		if err := fn(); err != nil {
			m.mu.Lock()
			m.offPending = false
			m.logf("auto-%s failed: %v", kind, err)
			m.mu.Unlock()
		}
		// On sleep success we resume later; the time-jump logic resets state.
		m.mu.Lock()
		if kind == "sleep" || kind == "hibernate" {
			m.offPending = false
		}
		m.mu.Unlock()
	}()
}

func joinReasons(r []string) string {
	out := ""
	for i, s := range r {
		if i > 0 {
			out += "; "
		}
		out += s
	}
	return out
}

// ---- API-facing operations ----

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *PowerManager) StartJob(name string, ttl time.Duration, heavy bool) *job {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ttl <= 0 {
		ttl = 3 * time.Hour
	}
	if ttl > 24*time.Hour {
		ttl = 24 * time.Hour
	}
	now := m.now()
	j := &job{ID: newID(), Name: name, Started: now, Expires: now.Add(ttl), Heavy: heavy}
	m.jobs[j.ID] = j
	m.lastBusy = now
	if !m.armed {
		m.armed, m.armedReason = true, "job "+name
	}
	m.logf("job %q started (lease %s)", name, ttl)
	return j
}

func (m *PowerManager) HeartbeatJob(id string, ttl time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return false
	}
	if ttl <= 0 {
		ttl = 3 * time.Hour
	}
	if ttl > 24*time.Hour {
		ttl = 24 * time.Hour
	}
	j.Expires = m.now().Add(ttl)
	m.lastBusy = m.now()
	return true
}

func (m *PowerManager) EndJob(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if ok {
		delete(m.jobs, id)
		m.lastBusy = m.now()
		m.logf("job %q ended after %s", j.Name, m.now().Sub(j.Started).Round(time.Second))
	}
	return ok
}

func (m *PowerManager) SetHold(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d <= 0 {
		m.holdUntil = time.Time{}
		m.logf("hold released")
		return
	}
	m.holdUntil = m.now().Add(d)
	m.logf("hold set until %s", m.holdUntil.Format("2006-01-02 15:04"))
}

func (m *PowerManager) SetArmed(armed bool, reason string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.armed = armed
	if armed {
		m.armedReason = reason
		m.lastBusy = m.now()
	} else {
		m.armedReason = ""
	}
	m.logf("ai session armed=%v (%s)", armed, reason)
}

type healthResponse struct {
	OK            bool               `json:"ok"`
	Hostname      string             `json:"hostname"`
	Time          string             `json:"time"`
	AgentUpSec    int64              `json:"agentUptimeSec"`
	Sample        Sample             `json:"sample"`
	Thermal       string             `json:"thermal"`
	PowerLowered  bool               `json:"gpuPowerLowered"`
	Armed         bool               `json:"armed"`
	ArmedReason   string             `json:"armedReason,omitempty"`
	IdleSec       int64              `json:"idleSec"` // seconds since anything counted as busy
	Busy          []string           `json:"busy"`
	Jobs          []*job             `json:"jobs"`
	HoldUntil     string             `json:"holdUntil,omitempty"`
	Hold          bool               `json:"hold"`
	Decision      string             `json:"decision"`
	Blockers      []string           `json:"blockers,omitempty"`
	OffAction     string             `json:"offAction"`
	S5WolVerified bool               `json:"s5WolVerified"`
	ReadyForAI    bool               `json:"readyForAI"`
	LastOff       string             `json:"lastOff,omitempty"`
	Thresholds    map[string]float64 `json:"thresholds"`
	Events        []event            `json:"events"`
}

func (m *PowerManager) Health(ctx context.Context, deep bool) healthResponse {
	var bl []string
	if deep {
		bl = m.plat.DeepBlockers(ctx)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	host, _ := os.Hostname()
	now := m.now()
	h := healthResponse{OK: true, Hostname: host, Time: now.Format(time.RFC3339), AgentUpSec: int64(now.Sub(m.start).Seconds()),
		Sample: m.last, Thermal: m.therm, PowerLowered: m.powerLowered, Armed: m.armed, ArmedReason: m.armedReason,
		IdleSec: int64(now.Sub(m.lastBusy).Seconds()), Busy: m.busyReasons, Decision: m.decision, Blockers: m.blockers,
		OffAction: m.offKind(m.last), S5WolVerified: m.cfg.S5WolVerified, Events: m.events}
	if deep {
		h.Blockers = bl
	}
	for _, j := range m.jobs {
		h.Jobs = append(h.Jobs, j)
	}
	sort.Slice(h.Jobs, func(a, b int) bool { return h.Jobs[a].Started.Before(h.Jobs[b].Started) })
	if hold, _ := m.holdActive(now); hold {
		h.Hold = true
	}
	if now.Before(m.holdUntil) {
		h.HoldUntil = m.holdUntil.Format(time.RFC3339)
	}
	if !m.lastOff.IsZero() {
		h.LastOff = m.lastOffKind + " at " + m.lastOff.Format(time.RFC3339)
	}
	h.ReadyForAI = m.last.Ollama.Up && (m.therm == thermNormal || m.therm == thermWarn)
	c := m.cfg
	h.Thresholds = map[string]float64{"gpuWarnC": c.GPUWarnC, "gpuHotC": c.GPUHotC, "gpuCritC": c.GPUCritC, "gpuResumeC": c.GPUResumeC, "gpuCoolC": c.GPUCoolC,
		"cpuWarnC": c.CPUWarnC, "cpuHotC": c.CPUHotC, "cpuCritC": c.CPUCritC, "cpuResumeC": c.CPUResumeC, "cpuCoolC": c.CPUCoolC,
		"idleMinutes": float64(c.IdleMinutes), "gpuThrottleWatts": float64(c.GPUThrottleWatts)}
	return h
}

// AIMode runs the "close everything but the keep-list" cleanup.
func (m *PowerManager) AIMode(ctx context.Context, dryRun, force bool, minIdle time.Duration) aiModeResult {
	logf := func(f string, a ...any) {
		m.mu.Lock()
		m.logf(f, a...)
		m.mu.Unlock()
	}
	r := m.plat.AIMode(ctx, dryRun, force, minIdle, logf)
	if !dryRun {
		m.mu.Lock()
		if !m.armed {
			m.armed, m.armedReason = true, "ai-mode"
		}
		m.lastBusy = m.now()
		m.mu.Unlock()
	}
	return r
}
