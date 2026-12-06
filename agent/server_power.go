package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

type jobReq struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	TTLMin int    `json:"ttlMin"`
	Heavy  bool   `json:"heavy"`
}

func decodeBody(r *http.Request, v any) error {
	if r.ContentLength == 0 {
		return nil
	}
	return json.NewDecoder(r.Body).Decode(v)
}

func (a *api) health(w http.ResponseWriter, r *http.Request) {
	deep := r.URL.Query().Get("deep") == "1"
	writeJSON(w, http.StatusOK, a.pm.Health(r.Context(), deep))
}

func (a *api) jobStart(w http.ResponseWriter, r *http.Request) {
	var q jobReq
	if err := decodeBody(r, &q); err != nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Action: "job/start", Message: "bad json"})
		return
	}
	if q.Name == "" {
		q.Name = "unnamed"
	}
	if len(q.Name) > 80 {
		q.Name = q.Name[:80]
	}
	j := a.pm.StartJob(q.Name, time.Duration(q.TTLMin)*time.Minute, q.Heavy)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": j.ID, "expires": j.Expires.Format(time.RFC3339)})
}

func (a *api) jobHeartbeat(w http.ResponseWriter, r *http.Request) {
	var q jobReq
	_ = decodeBody(r, &q)
	if !a.pm.HeartbeatJob(q.ID, time.Duration(q.TTLMin)*time.Minute) {
		writeJSON(w, http.StatusNotFound, actionResponse{Action: "job/heartbeat", Message: "unknown job"})
		return
	}
	writeJSON(w, http.StatusOK, actionResponse{OK: true, Action: "job/heartbeat"})
}

func (a *api) jobEnd(w http.ResponseWriter, r *http.Request) {
	var q jobReq
	_ = decodeBody(r, &q)
	ok := a.pm.EndJob(q.ID)
	writeJSON(w, http.StatusOK, actionResponse{OK: ok, Action: "job/end"})
}

func (a *api) hold(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Minutes int `json:"minutes"`
	}
	if err := decodeBody(r, &q); err != nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Action: "hold", Message: "bad json"})
		return
	}
	if q.Minutes > 7*24*60 {
		q.Minutes = 7 * 24 * 60
	}
	a.pm.SetHold(time.Duration(q.Minutes) * time.Minute)
	writeJSON(w, http.StatusOK, actionResponse{OK: true, Action: "hold"})
}

func (a *api) aiSession(w http.ResponseWriter, r *http.Request) {
	q := struct {
		Armed  *bool  `json:"armed"`
		Reason string `json:"reason"`
	}{}
	if err := decodeBody(r, &q); err != nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Action: "ai/session", Message: "bad json"})
		return
	}
	armed := true
	if q.Armed != nil {
		armed = *q.Armed
	}
	if q.Reason == "" {
		q.Reason = "remote"
	}
	if len(q.Reason) > 80 {
		q.Reason = q.Reason[:80]
	}
	a.pm.SetArmed(armed, q.Reason)
	writeJSON(w, http.StatusOK, actionResponse{OK: true, Action: "ai/session"})
}

func (a *api) aiMode(w http.ResponseWriter, r *http.Request) {
	q := struct {
		DryRun     *bool `json:"dryRun"`
		Force      bool  `json:"force"`
		MinIdleMin int   `json:"minIdleMin"`
	}{}
	if err := decodeBody(r, &q); err != nil {
		writeJSON(w, http.StatusBadRequest, actionResponse{Action: "ai/mode", Message: "bad json"})
		return
	}
	dry := true // safe default: callers must send {"dryRun":false}
	if q.DryRun != nil {
		dry = *q.DryRun
	}
	if q.MinIdleMin <= 0 {
		q.MinIdleMin = 5
	}
	if localNoAuth(r) && r.Header.Get("Authorization") == "" {
		// unauthenticated local callers can never override the "user is active" check
		q.Force = false
		if q.MinIdleMin < 5 {
			q.MinIdleMin = 5
		}
	}
	writeJSON(w, http.StatusOK, a.pm.AIMode(r.Context(), dry, q.Force, time.Duration(q.MinIdleMin)*time.Minute))
}

func (a *api) setS5WolVerified(w http.ResponseWriter, r *http.Request) {
	if a.cfg == nil {
		writeJSON(w, http.StatusInternalServerError, actionResponse{Action: "power/s5-verified", Message: "no config"})
		return
	}
	a.cfg.Power.S5WolVerified = true
	if err := persistS5WolVerified(); err != nil {
		log.Printf("persist s5WolVerified: %v", err)
		writeJSON(w, http.StatusInternalServerError, actionResponse{Action: "power/s5-verified", Message: "persist failed"})
		return
	}
	log.Printf("power: s5WolVerified=true (WoL from shutdown confirmed)")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "s5WolVerified": true})
}
