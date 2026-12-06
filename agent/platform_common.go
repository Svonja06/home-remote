package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var ollamaClient = &http.Client{Timeout: 3 * time.Second}

func ollamaPS(ctx context.Context, base string) OllamaState {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/api/ps", nil)
	res, err := ollamaClient.Do(req)
	if err != nil {
		return OllamaState{Err: "not reachable"}
	}
	defer res.Body.Close()
	var ps struct {
		Models []struct {
			Name      string    `json:"name"`
			Model     string    `json:"model"`
			ExpiresAt time.Time `json:"expires_at"`
		} `json:"models"`
	}
	if err := json.NewDecoder(res.Body).Decode(&ps); err != nil {
		return OllamaState{Up: true, Err: "bad /api/ps"}
	}
	st := OllamaState{Up: true, Models: []string{}}
	for _, m := range ps.Models {
		n := m.Name
		if n == "" {
			n = m.Model
		}
		st.Models = append(st.Models, n)
		// A model pinned with a huge keep_alive is not "activity" by itself.
		if m.ExpiresAt.IsZero() || time.Until(m.ExpiresAt) < 2*time.Hour {
			st.Active = append(st.Active, n)
		}
	}
	return st
}

func ollamaUnload(base string, models []string) error {
	var errs []string
	for _, m := range models {
		body, _ := json.Marshal(map[string]any{"model": m, "keep_alive": 0})
		res, err := (&http.Client{Timeout: 20 * time.Second}).Post(strings.TrimRight(base, "/")+"/api/generate", "application/json", bytes.NewReader(body))
		if err != nil {
			errs = append(errs, m+": "+err.Error())
			continue
		}
		res.Body.Close()
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

// parseNvidiaSmi parses one CSV line of
// name,temperature.gpu,utilization.gpu,power.draw,power.limit,power.default_limit,memory.used,memory.total
func parseNvidiaSmi(line string) GPUSample {
	f := strings.Split(strings.TrimSpace(line), ",")
	if len(f) < 8 {
		return GPUSample{Err: "unexpected nvidia-smi output"}
	}
	num := func(s string) float64 {
		v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
		return v
	}
	return GPUSample{OK: true, Name: strings.TrimSpace(f[0]), TempC: num(f[1]), UtilPct: num(f[2]), PowerW: num(f[3]),
		PowerLimitW: num(f[4]), DefaultLimitW: num(f[5]), MemUsedMiB: num(f[6]), MemTotalMiB: num(f[7])}
}

// powerRequestBlockers parses `powercfg /requests` output.
func powerRequestBlockers(out string, display, system bool) []string {
	var res []string
	section := ""
	var cur []string
	flush := func() {
		if len(cur) == 0 {
			return
		}
		txt := strings.Join(cur, " ")
		low := strings.ToLower(txt)
		cur = nil
		if strings.Contains(low, "audio stream") || strings.Contains(low, "home-remote-agent") || strings.Contains(low, "legacy kernel caller") {
			return
		}
		if (section == "DISPLAY" && display) || ((section == "SYSTEM" || section == "EXECUTION" || section == "AWAYMODE") && system) {
			if len(txt) > 120 {
				txt = txt[:120]
			}
			res = append(res, "power request "+section+": "+txt)
		}
	}
	for _, raw := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasSuffix(line, ":") && strings.ToUpper(line) == line && !strings.Contains(line, " ") {
			flush()
			section = strings.TrimSuffix(line, ":")
			continue
		}
		if line == "" {
			flush()
			continue
		}
		if strings.EqualFold(line, "None.") {
			continue
		}
		cur = append(cur, line)
	}
	flush()
	return res
}
