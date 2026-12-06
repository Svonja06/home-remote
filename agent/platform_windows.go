//go:build windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const createNoWindow = 0x08000000

type winPlatform struct {
	cfg     *PowerConfig
	exe     string
	nvsmi   string
	sensors string

	mu        sync.Mutex
	cpu       CPUSample
	cpuAt     time.Time
	suspended []uint32
	stop      chan struct{}
}

func newPlatform(cfg *PowerConfig) (Platform, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	p := &winPlatform{cfg: cfg, exe: exe, stop: make(chan struct{})}
	p.nvsmi = filepath.Join(os.Getenv("SystemRoot"), "System32", "nvidia-smi.exe")
	if _, err := os.Stat(p.nvsmi); err != nil {
		if lp, err2 := exec.LookPath("nvidia-smi.exe"); err2 == nil {
			p.nvsmi = lp
		}
	}
	p.sensors = filepath.Join(filepath.Dir(exe), "sensors", "rambo-sensors.exe")
	go p.sensorLoop()
	return p, nil
}

func (p *winPlatform) Close() { close(p.stop) }

func hiddenCmd(ctx context.Context, name string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return c
}

// ---- CPU sensors (LibreHardwareMonitorLib helper, long-running, stdout only) ----

func (p *winPlatform) sensorLoop() {
	backoff := time.Minute
	for {
		if _, err := os.Stat(p.sensors); err != nil {
			p.setCPUErr("sensor helper not installed")
		} else {
			start := time.Now()
			err := p.runSensors()
			p.setCPUErr(fmt.Sprintf("sensor helper exited: %v", err))
			if time.Since(start) > 30*time.Minute {
				backoff = time.Minute
			}
		}
		select {
		case <-p.stop:
			return
		case <-time.After(backoff):
		}
		if backoff < 10*time.Minute {
			backoff *= 2
		}
	}
}

func (p *winPlatform) setCPUErr(e string) {
	p.mu.Lock()
	p.cpu = CPUSample{Err: e}
	p.mu.Unlock()
}

func (p *winPlatform) runSensors() error {
	iv := p.cfg.PollSeconds
	if iv < 5 {
		iv = 5
	}
	cmd := hiddenCmd(context.Background(), p.sensors, strconv.Itoa(iv))
	cmd.Dir = filepath.Dir(p.sensors)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		<-p.stop
		_ = cmd.Process.Kill()
	}()
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		var s CPUSample
		if err := json.Unmarshal(sc.Bytes(), &s); err != nil {
			continue
		}
		p.mu.Lock()
		p.cpu, p.cpuAt = s, time.Now()
		p.mu.Unlock()
	}
	return cmd.Wait()
}

func (p *winPlatform) cpuSample() CPUSample {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := p.cpu
	if !p.cpuAt.IsZero() {
		s.AgeSec = int64(time.Since(p.cpuAt).Seconds())
		if s.AgeSec > int64(4*p.cfg.PollSeconds+30) {
			s.OK = false
			s.Err = "stale sensor data"
		}
	}
	return s
}

// ---- GPU ----

func (p *winPlatform) gpuSample(ctx context.Context) GPUSample {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	out, err := hiddenCmd(ctx, p.nvsmi, "--query-gpu=name,temperature.gpu,utilization.gpu,power.draw,power.limit,power.default_limit,memory.used,memory.total", "--format=csv,noheader,nounits").Output()
	if err != nil {
		return GPUSample{Err: "nvidia-smi: " + err.Error()}
	}
	return parseNvidiaSmi(strings.SplitN(string(out), "\n", 2)[0])
}

func (p *winPlatform) SetGPUPowerLimit(w int) error {
	if w < 100 || w > 242 {
		return fmt.Errorf("refusing GPU power limit %dW outside 100-242W", w)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := hiddenCmd(ctx, p.nvsmi, "-pl", strconv.Itoa(w)).CombinedOutput()
	if err != nil {
		return errWithOut(err, out)
	}
	return nil
}

// ---- Presence (helper started in the console user's session) ----

var (
	modwtsapi = windows.NewLazySystemDLL("wtsapi32.dll")
	moduser32 = windows.NewLazySystemDLL("user32.dll")
	modshell  = windows.NewLazySystemDLL("shell32.dll")
	modk32    = windows.NewLazySystemDLL("kernel32.dll")
	modntdll  = windows.NewLazySystemDLL("ntdll.dll")

	procGetLastInputInfo = moduser32.NewProc("GetLastInputInfo")
	procSHQueryUNS       = modshell.NewProc("SHQueryUserNotificationState")
	procGetTickCount     = modk32.NewProc("GetTickCount")
	procNtSuspendProcess = modntdll.NewProc("NtSuspendProcess")
	procNtResumeProcess  = modntdll.NewProc("NtResumeProcess")
	_                    = modwtsapi
)

// runPresenceMode is `home-remote-agent.exe --presence`: prints one JSON line.
func runPresenceMode() int {
	type lii struct {
		cbSize uint32
		dwTime uint32
	}
	l := lii{cbSize: 8}
	r, _, e := procGetLastInputInfo.Call(uintptr(unsafe.Pointer(&l)))
	pr := Presence{UserLoggedIn: true}
	if r == 0 {
		pr.Err = "GetLastInputInfo: " + e.Error()
	} else {
		tick, _, _ := procGetTickCount.Call()
		pr.IdleSec = int64(uint32(tick)-l.dwTime) / 1000
		pr.OK = true
	}
	var st int32
	if hr, _, _ := procSHQueryUNS.Call(uintptr(unsafe.Pointer(&st))); hr == 0 {
		pr.NotifyState = int(st)
		pr.Fullscreen = st == 2 || st == 3 || st == 4 // BUSY, D3D full screen, presentation mode
	}
	b, _ := json.Marshal(pr)
	fmt.Println(string(b))
	return 0
}

func (p *winPlatform) presence() Presence {
	sess := windows.WTSGetActiveConsoleSessionId()
	if sess == 0xFFFFFFFF {
		return Presence{OK: true, UserLoggedIn: false, IdleSec: 1 << 30}
	}
	var tok windows.Token
	if err := windows.WTSQueryUserToken(sess, &tok); err != nil {
		if err == windows.ERROR_NO_TOKEN {
			return Presence{OK: true, UserLoggedIn: false, IdleSec: 1 << 30}
		}
		// Not SYSTEM (dev/test): run the helper in our own session.
		out, err2 := hiddenCmd(context.Background(), p.exe, "--presence").Output()
		if err2 != nil {
			return Presence{Err: "presence: " + err.Error()}
		}
		return parsePresence(out)
	}
	defer tok.Close()
	out, err := runAsUser(tok, p.exe, "--presence", 6*time.Second)
	if err != nil {
		return Presence{UserLoggedIn: true, Err: "presence helper: " + err.Error()}
	}
	return parsePresence(out)
}

func parsePresence(out []byte) Presence {
	var pr Presence
	line := strings.TrimSpace(string(out))
	if err := json.Unmarshal([]byte(line), &pr); err != nil {
		return Presence{UserLoggedIn: true, Err: "bad presence output"}
	}
	return pr
}

func runAsUser(tok windows.Token, exe, args string, timeout time.Duration) ([]byte, error) {
	sa := windows.SecurityAttributes{InheritHandle: 1}
	sa.Length = uint32(unsafe.Sizeof(sa))
	var r, w windows.Handle
	if err := windows.CreatePipe(&r, &w, &sa, 0); err != nil {
		return nil, err
	}
	defer windows.CloseHandle(r)
	_ = windows.SetHandleInformation(r, windows.HANDLE_FLAG_INHERIT, 0)
	desk, _ := windows.UTF16PtrFromString(`winsta0\default`)
	si := windows.StartupInfo{Flags: windows.STARTF_USESTDHANDLES | windows.STARTF_USESHOWWINDOW, ShowWindow: windows.SW_HIDE,
		StdOutput: w, StdErr: w, Desktop: desk}
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	cl, _ := windows.UTF16PtrFromString(`"` + exe + `" ` + args)
	err := windows.CreateProcessAsUser(tok, nil, cl, nil, nil, true, createNoWindow, nil, nil, &si, &pi)
	windows.CloseHandle(w)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(pi.Thread)
	defer windows.CloseHandle(pi.Process)
	ev, _ := windows.WaitForSingleObject(pi.Process, uint32(timeout/time.Millisecond))
	if ev != windows.WAIT_OBJECT_0 {
		_ = windows.TerminateProcess(pi.Process, 1)
		return nil, fmt.Errorf("timeout")
	}
	buf := make([]byte, 4096)
	var n uint32
	_ = windows.ReadFile(r, buf, &n, nil)
	return buf[:n], nil
}

// ---- Sample ----

func (p *winPlatform) Sample(ctx context.Context) Sample {
	var s Sample
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); s.GPU = p.gpuSample(ctx) }()
	go func() { defer wg.Done(); s.Presence = p.presence() }()
	s.CPU = p.cpuSample()
	p.mu.Lock()
	paused := len(p.suspended) > 0
	p.mu.Unlock()
	if paused {
		s.Ollama = OllamaState{Up: true, Models: []string{"(paused)"}, Active: []string{"(paused)"}, Err: "suspended by thermal guard"}
	} else {
		s.Ollama = ollamaPS(ctx, p.cfg.OllamaURL)
	}
	wg.Wait()
	return s
}

// ---- Deep blockers (only right before an auto power-off) ----

const rustdeskPS = `$ids=@(Get-CimInstance Win32_Process -Filter "Name='rustdesk.exe'" | ForEach-Object { if ($_.CommandLine -match '--cm') { 'CM' }; $_.ProcessId }); ` +
	`$cm=($ids -contains 'CM'); $pids=$ids | Where-Object { $_ -ne 'CM' }; ` +
	`$c=@(Get-NetTCPConnection -State Established -ErrorAction SilentlyContinue | Where-Object { $pids -contains $_.OwningProcess -and ($_.RemotePort -eq 21117 -or $_.LocalPort -eq 21118 -or $_.LocalPort -eq 21119) }).Count; ` +
	`"cm=$cm tcp=$c"`

func (p *winPlatform) DeepBlockers(ctx context.Context) []string {
	var bl []string
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	out, err := hiddenCmd(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", rustdeskPS).Output()
	if err != nil {
		bl = append(bl, "rustdesk check failed")
	} else {
		o := strings.TrimSpace(string(out))
		if strings.Contains(o, "cm=True") || !strings.Contains(o, "tcp=0") {
			bl = append(bl, "rustdesk session ("+o+")")
		}
	}
	if p.cfg.BlockOnDisplayRequest || p.cfg.BlockOnSystemRequest {
		out, err := hiddenCmd(ctx, "powercfg.exe", "/requests").Output()
		if err == nil {
			bl = append(bl, powerRequestBlockers(string(out), p.cfg.BlockOnDisplayRequest, p.cfg.BlockOnSystemRequest)...)
		}
	}
	return bl
}

// ---- Thermal actions on Ollama ----

func ollamaPIDs() []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	var pids []uint32
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		n := strings.ToLower(windows.UTF16ToString(pe.ExeFile[:]))
		if n == "ollama.exe" || n == "ollama_llama_server.exe" || n == "llama-server.exe" {
			pids = append(pids, pe.ProcessID)
		}
	}
	return pids
}

func ntProc(proc *windows.LazyProc, pid uint32) error {
	h, err := windows.OpenProcess(0x0800 /*PROCESS_SUSPEND_RESUME*/, false, pid)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if st, _, _ := proc.Call(uintptr(h)); st != 0 {
		return fmt.Errorf("ntstatus 0x%x", st)
	}
	return nil
}

func (p *winPlatform) SuspendAI() (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var firstErr error
	for _, pid := range ollamaPIDs() {
		if err := ntProc(procNtSuspendProcess, pid); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		p.suspended = append(p.suspended, pid)
	}
	return len(p.suspended), firstErr
}

func (p *winPlatform) ResumeAI() (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	var firstErr error
	for _, pid := range p.suspended {
		if err := ntProc(procNtResumeProcess, pid); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		n++
	}
	p.suspended = nil
	return n, firstErr
}

func (p *winPlatform) UnloadOllama(models []string) error {
	var real []string
	for _, m := range models {
		if !strings.HasPrefix(m, "(") {
			real = append(real, m)
		}
	}
	if len(real) == 0 {
		st := ollamaPS(context.Background(), p.cfg.OllamaURL)
		real = st.Models
	}
	return ollamaUnload(p.cfg.OllamaURL, real)
}

var procSetThreadExecutionState = modk32.NewProc("SetThreadExecutionState")

func (p *winPlatform) KeepAwake() {
	const esSystemRequired = 0x00000001
	procSetThreadExecutionState.Call(esSystemRequired)
}
