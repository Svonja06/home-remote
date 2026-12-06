package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"runtime"
	"sync/atomic"
	"time"
)

type statusResponse struct {
	OK        bool   `json:"ok"`
	Service   string `json:"service"`
	Hostname  string `json:"hostname"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	UptimeSec int64  `json:"uptimeSec"`
	Time      string `json:"time"`
}

type actionResponse struct {
	OK      bool   `json:"ok"`
	Action  string `json:"action"`
	Message string `json:"message,omitempty"`
}

type api struct {
	cfg   *Config
	power Power
	start time.Time
	now   func() time.Time
	busy  atomic.Bool
	pm    *PowerManager
}

func newAPI(cfg *Config, power Power) *api {
	return &api{cfg: cfg, power: power, start: time.Now(), now: time.Now}
}

func (a *api) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", a.withAuth(a.status))
	mux.HandleFunc("POST /shutdown", a.withAuth(a.action("shutdown", a.power.Shutdown)))
	mux.HandleFunc("POST /reboot", a.withAuth(a.action("reboot", a.power.Reboot)))
	mux.HandleFunc("POST /sleep", a.withAuth(a.action("sleep", a.power.Sleep)))
	mux.HandleFunc("POST /hibernate", a.withAuth(a.action("hibernate", a.power.Hibernate)))
	if a.pm != nil {
		mux.HandleFunc("GET /health", a.withAuth(a.health))
		mux.HandleFunc("POST /job/start", a.withAuth(a.jobStart))
		mux.HandleFunc("POST /job/heartbeat", a.withAuth(a.jobHeartbeat))
		mux.HandleFunc("POST /job/end", a.withAuth(a.jobEnd))
		mux.HandleFunc("POST /hold", a.withAuth(a.hold))
		mux.HandleFunc("POST /ai/session", a.withAuth(a.aiSession))
		mux.HandleFunc("POST /ai/mode", a.withAuth(a.aiMode))
		mux.HandleFunc("POST /power/s5-verified", a.withAuth(a.setS5WolVerified))
	}
	return mux
}

func (a *api) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := readBody(r, 1<<16)
		r.Body = io.NopCloser(bytes.NewReader(body))
		if err != nil {
			http.Error(w, `{"ok":false,"message":"bad body"}`, http.StatusBadRequest)
			return
		}
		if localNoAuth(r) {
			next(w, r)
			return
		}
		if err := authorize(a.cfg, r, body, a.now()); err != nil {
			log.Printf("auth failed from %s %s %s: %v", r.RemoteAddr, r.Method, r.URL.Path, err)
			http.Error(w, `{"ok":false,"message":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (a *api) status(w http.ResponseWriter, r *http.Request) {
	host, _ := os.Hostname()
	writeJSON(w, http.StatusOK, statusResponse{
		OK:        true,
		Service:   "home-remote-agent",
		Hostname:  host,
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		UptimeSec: int64(time.Since(a.start).Seconds()),
		Time:      a.now().Format(time.RFC3339),
	})
}

func (a *api) action(name string, fn func() error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if fn == nil {
			writeJSON(w, http.StatusNotImplemented, actionResponse{Action: name, Message: "not implemented"})
			return
		}
		if !a.busy.CompareAndSwap(false, true) {
			writeJSON(w, http.StatusConflict, actionResponse{Action: name, Message: "another power action is in progress"})
			return
		}
		// Run after we have written the response so the client gets /status-like
		// confirmation before the machine goes away. A short delay is enough
		// for the write to flush on a local LAN.
		go func() {
			time.Sleep(250 * time.Millisecond)
			if err := fn(); err != nil {
				log.Printf("%s failed: %v", name, err)
				a.busy.Store(false)
			}
		}()
		writeJSON(w, http.StatusAccepted, actionResponse{OK: true, Action: name, Message: "accepted"})
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// localNoAuth lets processes on Desktop PC itself (OpenCode/Ollama job wrappers)
// register jobs, set a keep-on hold and read health without the token. These
// can only keep the PC awake, never power it off or close programs.
func localNoAuth(r *http.Request) bool {
	ip := remoteIP(r)
	if ip == nil || !ip.IsLoopback() {
		return false
	}
	switch r.URL.Path {
	case "/health", "/job/start", "/job/heartbeat", "/job/end":
		return true
	case "/hold", "/ai/mode":
		return r.Method == http.MethodPost
	}
	return false
}
