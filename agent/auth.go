package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func bearerToken(r *http.Request) string {
	h := r.Header.Get("Authorization")
	const p = "Bearer "
	if strings.HasPrefix(h, p) {
		return strings.TrimSpace(h[len(p):])
	}
	if t := r.Header.Get("X-Agent-Token"); t != "" {
		return t
	}
	return ""
}

func hmacPayload(method, path, ts string, body []byte) []byte {
	var b strings.Builder
	b.WriteString(method)
	b.WriteByte('\n')
	b.WriteString(path)
	b.WriteByte('\n')
	b.WriteString(ts)
	b.WriteByte('\n')
	b.Write(body)
	return []byte(b.String())
}

func signHMAC(secret, method, path, ts string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(hmacPayload(method, path, ts, body))
	return hex.EncodeToString(mac.Sum(nil))
}

func checkHMAC(secret, method, path, ts, sig string, body []byte, now time.Time) error {
	if ts == "" || sig == "" {
		return fmt.Errorf("missing X-Timestamp or X-Signature")
	}
	unix, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return fmt.Errorf("bad X-Timestamp")
	}
	t := time.Unix(unix, 0)
	if t.After(now.Add(hmacMaxSkew)) || t.Before(now.Add(-hmacMaxSkew)) {
		return fmt.Errorf("timestamp outside allowed skew")
	}
	expect := signHMAC(secret, method, path, ts, body)
	got, err := hex.DecodeString(strings.TrimSpace(sig))
	if err != nil {
		return fmt.Errorf("bad X-Signature")
	}
	exp, _ := hex.DecodeString(expect)
	if !hmac.Equal(got, exp) {
		return fmt.Errorf("bad signature")
	}
	return nil
}

func remoteIP(r *http.Request) net.IP {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return net.ParseIP(r.RemoteAddr)
	}
	return net.ParseIP(host)
}

func authorize(cfg *Config, r *http.Request, body []byte, now time.Time) error {
	ip := remoteIP(r)
	if !cfg.allowsIP(ip) {
		return fmt.Errorf("address not allowed")
	}
	tok := bearerToken(r)
	if subtle.ConstantTimeCompare([]byte(tok), []byte(cfg.Token)) != 1 {
		return fmt.Errorf("bad or missing token")
	}
	if cfg.HMACSecret != "" {
		if err := checkHMAC(cfg.HMACSecret, r.Method, r.URL.Path, r.Header.Get("X-Timestamp"), r.Header.Get("X-Signature"), body, now); err != nil {
			return err
		}
	}
	return nil
}

func readBody(r *http.Request, limit int64) ([]byte, error) {
	if r.Body == nil {
		return nil, nil
	}
	defer r.Body.Close()
	return io.ReadAll(io.LimitReader(r.Body, limit))
}
