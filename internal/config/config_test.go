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
		"HOSTVIGIL_SERVER_URL": "https://monitor.example.com",
		"HOSTVIGIL_TOKEN":      "test-token",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Interval != DefaultInterval {
		t.Errorf("interval = %s, want %s", cfg.Interval, DefaultInterval)
	}
}

func TestLoadCustomInterval(t *testing.T) {
	cfg, err := Load(env(map[string]string{
		"HOSTVIGIL_SERVER_URL": "https://monitor.example.com",
		"HOSTVIGIL_TOKEN":      "test-token",
		"HOSTVIGIL_INTERVAL":   "30s",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Interval != 30*time.Second {
		t.Errorf("interval = %s, want 30s", cfg.Interval)
	}
}

func TestLoadRejectsInvalidSettings(t *testing.T) {
	valid := map[string]string{
		"HOSTVIGIL_SERVER_URL": "https://monitor.example.com",
		"HOSTVIGIL_TOKEN":      "test-token",
	}
	cases := map[string]struct{ key, value string }{
		"missing url":        {"HOSTVIGIL_SERVER_URL", ""},
		"plain http":         {"HOSTVIGIL_SERVER_URL", "http://monitor.example.com"},
		"url without host":   {"HOSTVIGIL_SERVER_URL", "https://"},
		"missing token":      {"HOSTVIGIL_TOKEN", ""},
		"unparsable period":  {"HOSTVIGIL_INTERVAL", "soon"},
		"period below limit": {"HOSTVIGIL_INTERVAL", "1s"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			values := map[string]string{}
			for key, value := range valid {
				values[key] = value
			}
			values[tc.key] = tc.value
			if _, err := Load(env(values)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}
