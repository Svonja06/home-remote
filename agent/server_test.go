package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestStatusAndAuthOnHTTP(t *testing.T) {
	cfg := testCfg(false)
	api := newAPI(cfg, Power{})
	ts := httptest.NewServer(api.routes())
	defer ts.Close()

	res, err := http.Get(ts.URL + "/status")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth status=%d", res.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/status", nil)
	req.Header.Set("Authorization", "Bearer s3cret-token")
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", res.StatusCode)
	}
	var got statusResponse
	if err := json.NewDecoder(res.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if !got.OK || got.Service != "home-remote-agent" {
		t.Fatalf("unexpected body: %+v", got)
	}
}

func TestPowerActionAcceptedAndInvoked(t *testing.T) {
	cfg := testCfg(false)
	var called atomic.Int32
	api := newAPI(cfg, Power{
		Shutdown: func() error {
			called.Add(1)
			return nil
		},
	})
	// speed up the deferred invoke for the test
	srv := httptest.NewServer(api.routes())
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/shutdown", nil)
	req.Header.Set("Authorization", "Bearer s3cret-token")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", res.StatusCode, body)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if called.Load() == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("shutdown was not invoked")
}

func TestUnknownMethodRejected(t *testing.T) {
	cfg := testCfg(false)
	api := newAPI(cfg, Power{})
	srv := httptest.NewServer(api.routes())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/status", nil)
	req.Header.Set("Authorization", "Bearer s3cret-token")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusMethodNotAllowed && res.StatusCode != http.StatusNotFound {
		t.Fatalf("status=%d", res.StatusCode)
	}
}

func TestHMACOnStatusEndpoint(t *testing.T) {
	cfg := testCfg(true)
	api := newAPI(cfg, Power{})
	fixed := time.Date(2026, 12, 1, 21, 0, 0, 0, time.UTC)
	api.now = func() time.Time { return fixed }
	srv := httptest.NewServer(api.routes())
	defer srv.Close()

	ts := fmt.Sprintf("%d", fixed.Unix())
	sig := signHMAC(cfg.HMACSecret, http.MethodGet, "/status", ts, nil)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/status", nil)
	req.Header.Set("Authorization", "Bearer s3cret-token")
	req.Header.Set("X-Timestamp", ts)
	req.Header.Set("X-Signature", sig)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", res.StatusCode)
	}
}

func TestLocalNoAuthScope(t *testing.T) {
	for path, want := range map[string]bool{"/health": true, "/job/start": true, "/shutdown": false, "/sleep": false, "/status": false} {
		r := httptest.NewRequest(http.MethodPost, path, nil)
		r.RemoteAddr = "127.0.0.1:5555"
		if got := localNoAuth(r); got != want {
			t.Errorf("%s: got %v", path, got)
		}
		r.RemoteAddr = "10.0.0.5:5555"
		if localNoAuth(r) {
			t.Errorf("%s: remote must need auth", path)
		}
	}
}
