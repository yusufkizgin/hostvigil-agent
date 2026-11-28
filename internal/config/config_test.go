package config

import (
	"testing"
	"time"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"HOSTVIGIL_SERVER_URL": "https://monitor.example.com/",
		"HOSTVIGIL_TOKEN":      "test-token",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Interval != DefaultInterval || cfg.StateDir != DefaultStateDir {
		t.Errorf("defaults = %s %s", cfg.Interval, cfg.StateDir)
	}
	if cfg.ServerURL.String() != "https://monitor.example.com" {
		t.Errorf("url = %s", cfg.ServerURL)
	}
}

func TestLoadCustomValuesWithoutToken(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"HOSTVIGIL_SERVER_URL": "https://monitor.example.com",
		"HOSTVIGIL_INTERVAL":   "30s",
		"HOSTVIGIL_STATE_DIR":  "/tmp/state",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Interval != 30*time.Second || cfg.StateDir != "/tmp/state" || cfg.Token != "" {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestLoadAllowsPlainHTTPOnlyOnLoopback(t *testing.T) {
	for _, address := range []string{"http://127.0.0.1:8000", "http://localhost:8000", "http://[::1]:8000"} {
		if _, err := Load(env(map[string]string{"HOSTVIGIL_SERVER_URL": address})); err != nil {
			t.Errorf("%s: %v", address, err)
		}
	}
}

func TestLoadRejectsInvalidSettings(t *testing.T) {
	cases := map[string]map[string]string{
		"missing url":            {},
		"plain http":             {"HOSTVIGIL_SERVER_URL": "http://monitor.example.com"},
		"plain http private ip":  {"HOSTVIGIL_SERVER_URL": "http://10.0.0.5"},
		"loopback look alike":    {"HOSTVIGIL_SERVER_URL": "http://localhost.example.com"},
		"url without host":       {"HOSTVIGIL_SERVER_URL": "https://"},
		"unparsable period":      {"HOSTVIGIL_SERVER_URL": "https://m.example.com", "HOSTVIGIL_INTERVAL": "soon"},
		"period below the limit": {"HOSTVIGIL_SERVER_URL": "https://m.example.com", "HOSTVIGIL_INTERVAL": "1s"},
	}

	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Load(env(values)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
