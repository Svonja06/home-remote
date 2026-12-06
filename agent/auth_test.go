package main

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func testCfg(withHMAC bool) *Config {
	cfg := &Config{
		Listen: "127.0.0.1:0",
		Token:  "s3cret-token",
	}
	_, n, _ := net.ParseCIDR("127.0.0.1/32")
	_, n6, _ := net.ParseCIDR("::1/128")
	cfg.allowNets = []*net.IPNet{n, n6}
	if withHMAC {
		cfg.HMACSecret = "hmac-secret"
	}
	return cfg
}

func TestSignAndCheckHMAC(t *testing.T) {
	now := time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC)
	ts := fmt.Sprintf("%d", now.Unix())
	body := []byte(`{"reason":"test"}`)
	sig := signHMAC("hmac-secret", "POST", "/shutdown", ts, body)
	if err := checkHMAC("hmac-secret", "POST", "/shutdown", ts, sig, body, now); err != nil {
		t.Fatal(err)
	}
	if err := checkHMAC("hmac-secret", "POST", "/shutdown", ts, sig, []byte("tampered"), now); err == nil {
		t.Fatal("expected failure on body change")
	}
	if err := checkHMAC("hmac-secret", "POST", "/reboot", ts, sig, body, now); err == nil {
		t.Fatal("expected failure on path change")
	}
	if err := checkHMAC("hmac-secret", "POST", "/shutdown", ts, sig, body, now.Add(2*time.Minute)); err == nil {
		t.Fatal("expected failure on skew")
	}
	if err := checkHMAC("hmac-secret", "POST", "/shutdown", "", sig, body, now); err == nil {
		t.Fatal("expected failure on missing timestamp")
	}
}

func TestAuthorizeBearerAndCIDR(t *testing.T) {
	cfg := testCfg(false)
	now := time.Now()

	ok := httptestRequest(http.MethodGet, "/status", "127.0.0.1:1234", "Bearer s3cret-token", "", "", nil)
	if err := authorize(cfg, ok, nil, now); err != nil {
		t.Fatalf("expected allow: %v", err)
	}

	badTok := httptestRequest(http.MethodGet, "/status", "127.0.0.1:1234", "Bearer wrong", "", "", nil)
	if err := authorize(cfg, badTok, nil, now); err == nil {
		t.Fatal("expected bad token")
	}

	noTok := httptestRequest(http.MethodGet, "/status", "127.0.0.1:1234", "", "", "", nil)
	if err := authorize(cfg, noTok, nil, now); err == nil {
		t.Fatal("expected missing token")
	}

	// header alias
	alias := httptestRequest(http.MethodGet, "/status", "127.0.0.1:1234", "", "", "", nil)
	alias.Header.Set("X-Agent-Token", "s3cret-token")
	if err := authorize(cfg, alias, nil, now); err != nil {
		t.Fatalf("X-Agent-Token should work: %v", err)
	}

	foreign := httptestRequest(http.MethodGet, "/status", "8.8.8.8:1234", "Bearer s3cret-token", "", "", nil)
	if err := authorize(cfg, foreign, nil, now); err == nil {
		t.Fatal("expected CIDR rejection")
	}
}

func TestAuthorizeHMACRequired(t *testing.T) {
	cfg := testCfg(true)
	now := time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC)
	ts := fmt.Sprintf("%d", now.Unix())
	body := []byte("")
	sig := signHMAC(cfg.HMACSecret, http.MethodGet, "/status", ts, body)

	missing := httptestRequest(http.MethodGet, "/status", "127.0.0.1:1234", "Bearer s3cret-token", "", "", body)
	if err := authorize(cfg, missing, body, now); err == nil {
		t.Fatal("expected HMAC required")
	}

	ok := httptestRequest(http.MethodGet, "/status", "127.0.0.1:1234", "Bearer s3cret-token", ts, sig, body)
	if err := authorize(cfg, ok, body, now); err != nil {
		t.Fatalf("expected allow with hmac: %v", err)
	}
}

func TestAllowsIPEmptyListIsOpen(t *testing.T) {
	cfg := &Config{Token: "x"}
	if !cfg.allowsIP(net.ParseIP("8.8.8.8")) {
		t.Fatal("empty allow list should permit any IP (bind/firewall must restrict)")
	}
}

func httptestRequest(method, path, remote, auth, ts, sig string, body []byte) *http.Request {
	var rdr *strings.Reader
	if body != nil {
		rdr = strings.NewReader(string(body))
	} else {
		rdr = strings.NewReader("")
	}
	req, err := http.NewRequest(method, "http://127.0.0.1"+path, rdr)
	if err != nil {
		panic(err)
	}
	req.RemoteAddr = remote
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	if ts != "" {
		req.Header.Set("X-Timestamp", ts)
	}
	if sig != "" {
		req.Header.Set("X-Signature", sig)
	}
	return req
}
