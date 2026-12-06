package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/kardianos/service"
)

type agentService struct {
	cfg    *Config
	srv    *http.Server
	pm     *PowerManager
	plat   Platform
	cancel context.CancelFunc
}

func (a *agentService) Start(s service.Service) error {
	api := newAPI(a.cfg, defaultPower())
	if *a.cfg.Power.Enabled {
		if plat, err := newPlatform(&a.cfg.Power); err == nil {
			a.plat = plat
			a.pm = NewPowerManager(&a.cfg.Power, plat, api.power)
			api.pm = a.pm
			ctx, cancel := context.WithCancel(context.Background())
			a.cancel = cancel
			go a.pm.Run(ctx)
			log.Printf("power manager started (poll %ds, idle %dm, autoOff=%s, offAction=%s)", a.cfg.Power.PollSeconds, a.cfg.Power.IdleMinutes, a.cfg.Power.AutoOff, a.cfg.Power.OffAction)
		} else {
			log.Printf("power manager disabled: %v", err)
		}
	}
	h := api.routes()
	a.srv = &http.Server{
		Addr:              a.cfg.Listen,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	if a.cfg.useTLS() {
		cert, err := tls.LoadX509KeyPair(a.cfg.TLSCert, a.cfg.TLSKey)
		if err != nil {
			return fmt.Errorf("tls: %w", err)
		}
		a.srv.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{cert}}
	}
	go func() {
		var err error
		log.Printf("home-remote-agent listening on %s tls=%v", a.cfg.Listen, a.cfg.useTLS())
		if a.cfg.useTLS() {
			err = a.srv.ListenAndServeTLS("", "")
		} else {
			err = a.srv.ListenAndServe()
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("server error: %v", err)
		}
	}()
	return nil
}

func (a *agentService) Stop(s service.Service) error {
	if a.cancel != nil {
		a.cancel()
	}
	if a.plat != nil {
		_, _ = a.plat.ResumeAI() // never leave Ollama frozen
		a.plat.Close()
	}
	if a.srv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return a.srv.Shutdown(ctx)
}

func serviceConfig() *service.Config {
	return &service.Config{
		Name:        "HomeRemoteAgent",
		DisplayName: "Home Remote Agent",
		Description: "Authenticated LAN agent: status, power actions, and Desktop PC AI power & health manager",
		Option: service.KeyValue{
			// systemd
			"Restart": "always",
		},
	}
}
