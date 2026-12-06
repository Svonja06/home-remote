package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const defaultListen = "0.0.0.0:9843"

// configPathUsed is the config file actually loaded (its dir holds the AI-mode keep-list).
var configPathUsed = "config.json"

// Config is the on-disk agent configuration. Token is required.
// If HMACSecret is non-empty, requests must also carry a valid HMAC.
type Config struct {
	Listen     string      `json:"listen"`
	Token      string      `json:"token"`
	HMACSecret string      `json:"hmacSecret"`
	TLSCert    string      `json:"tlsCert"`
	TLSKey     string      `json:"tlsKey"`
	AllowCIDRs []string    `json:"allowCIDRs"`
	Power      PowerConfig `json:"power"`
	allowNets  []*net.IPNet
}

func defaultConfigPaths() []string {
	var paths []string
	if p := os.Getenv("HOME_REMOTE_AGENT_CONFIG"); p != "" {
		paths = append(paths, p)
	}
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, filepath.Join(filepath.Dir(exe), "config.json"))
	}
	paths = append(paths,
		"/etc/home-remote-agent/config.json",
		`C:\ProgramData\HomeRemoteAgent\config.json`,
		"config.json",
	)
	return paths
}

func loadConfig(path string) (*Config, error) {
	candidates := defaultConfigPaths()
	if path != "" {
		candidates = append([]string{path}, candidates...)
	}
	var data []byte
	var used string
	var err error
	for _, c := range candidates {
		data, err = os.ReadFile(c)
		if err == nil {
			used = c
			break
		}
	}
	if used != "" {
		configPathUsed = used
	}
	if used == "" {
		return nil, fmt.Errorf("no config file found (tried %s)", strings.Join(candidates, ", "))
	}
	cfg := &Config{}
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", used, err)
	}
	if cfg.Listen == "" {
		cfg.Listen = defaultListen
	}
	cfg.Power.applyDefaults()
	// Default the display/system request blockers to on unless explicitly set.
	if !strings.Contains(string(data), "blockOnDisplayRequest") {
		cfg.Power.BlockOnDisplayRequest = true
	}
	if !strings.Contains(string(data), "blockOnSystemRequest") {
		cfg.Power.BlockOnSystemRequest = true
	}
	if strings.TrimSpace(cfg.Token) == "" {
		return nil, fmt.Errorf("%s: token must be set", used)
	}
	for _, cidr := range cfg.AllowCIDRs {
		_, n, err := net.ParseCIDR(strings.TrimSpace(cidr))
		if err != nil {
			return nil, fmt.Errorf("%s: bad allowCIDR %q: %w", used, cidr, err)
		}
		cfg.allowNets = append(cfg.allowNets, n)
	}
	return cfg, nil
}

func (c *Config) allowsIP(ip net.IP) bool {
	if len(c.allowNets) == 0 {
		return true
	}
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	for _, n := range c.allowNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (c *Config) useTLS() bool {
	return c.TLSCert != "" && c.TLSKey != ""
}

func writeExample(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil && !os.IsExist(err) {
		// dir may be "."
		if filepath.Dir(path) != "." && !os.IsExist(err) {
			return err
		}
	}
	ex := `{
  "listen": "0.0.0.0:9843",
  "token": "change-me",
  "hmacSecret": "",
  "tlsCert": "",
  "tlsKey": "",
  "allowCIDRs": ["192.168.1.0/24", "100.64.0.0/10", "127.0.0.1/32", "::1/128"]
}
`
	return os.WriteFile(path, []byte(ex), 0o600)
}

const hmacMaxSkew = 60 * time.Second

// persistS5WolVerified sets power.s5WolVerified=true in the loaded config
// file without dropping other keys (token, allowCIDRs, etc.).
func persistS5WolVerified() error {
	path := configPathUsed
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	power, _ := raw["power"].(map[string]any)
	if power == nil {
		power = map[string]any{}
		raw["power"] = power
	}
	power["s5WolVerified"] = true
	out, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
