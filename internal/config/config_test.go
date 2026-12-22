package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/nickbg321/project-tracker-api/internal/config"
)

const databaseURL = "postgres://app:secret@db:5432/app"

func TestLoad(t *testing.T) {
	for port, want := range map[string]uint16{"9000": 9000, "": 8080} {
		t.Setenv("DATABASE_URL", databaseURL)
		t.Setenv("PORT", port)
		cfg, err := config.Load()
		if err != nil {
			t.Fatalf("PORT=%q: %v", port, err)
		}
		if cfg.DatabaseURL != databaseURL || cfg.Port != want {
			t.Errorf("PORT=%q: got %+v, want port %d", port, cfg, want)
		}
	}
}

func TestRequestTimeout(t *testing.T) {
	t.Setenv("DATABASE_URL", databaseURL)
	for value, want := range map[string]time.Duration{"": 10 * time.Second, "5m": 5 * time.Minute} {
		t.Setenv("REQUEST_TIMEOUT", value)
		if cfg, err := config.Load(); err != nil || cfg.RequestTimeout != want {
			t.Errorf("REQUEST_TIMEOUT=%q: got %v, %v; want %v", value, cfg.RequestTimeout, err, want)
		}
	}
	for _, value := range []string{"0s", "-1s", "10"} {
		t.Setenv("REQUEST_TIMEOUT", value)
		if _, err := config.Load(); err == nil {
			t.Errorf("REQUEST_TIMEOUT=%q was accepted", value)
		}
	}
}

func TestDebug(t *testing.T) {
	t.Setenv("DATABASE_URL", databaseURL)
	for value, want := range map[string]bool{"": false, "false": false, "true": true} {
		t.Setenv("DEBUG", value)
		if cfg, err := config.Load(); err != nil || cfg.Debug != want {
			t.Errorf("DEBUG=%q: got %v, %v; want %v", value, cfg.Debug, err, want)
		}
	}
	t.Setenv("DEBUG", "maybe")
	if _, err := config.Load(); err == nil || !strings.Contains(err.Error(), "Debug") {
		t.Errorf("DEBUG=maybe: err = %v, want mention of Debug", err)
	}
}

func TestLoadRejectsBadValues(t *testing.T) {
	for name, tt := range map[string]struct{ databaseURL, port, want string }{
		"no database url":   {"", "8080", "DATABASE_URL"},
		"port not a number": {databaseURL, "http", "Port"},
		"port out of range": {databaseURL, "70000", "Port"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DATABASE_URL", tt.databaseURL)
			t.Setenv("PORT", tt.port)
			_, err := config.Load()
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want mention of %s", err, tt.want)
			}
			if err != nil && strings.Contains(err.Error(), "secret") {
				t.Errorf("error leaks the password: %v", err)
			}
		})
	}
}
