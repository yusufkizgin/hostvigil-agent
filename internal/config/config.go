// Package config reads the agent settings from the environment.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultInterval = 10 * time.Second
	MinInterval     = 5 * time.Second
)

// Config holds the validated agent settings.
type Config struct {
	ServerURL *url.URL
	Token     string
	Interval  time.Duration
}

// Load builds a Config using getenv, normally os.Getenv.
func Load(getenv func(string) string) (Config, error) {
	rawURL := strings.TrimSpace(getenv("HOSTVIGIL_SERVER_URL"))
	if rawURL == "" {
		return Config{}, errors.New("HOSTVIGIL_SERVER_URL is required")
	}
	serverURL, err := url.Parse(rawURL)
	if err != nil || serverURL.Host == "" {
		return Config{}, errors.New("HOSTVIGIL_SERVER_URL is not a valid URL")
	}
	// The token travels with every request, so plain HTTP is never accepted.
	if serverURL.Scheme != "https" {
		return Config{}, errors.New("HOSTVIGIL_SERVER_URL must use https")
	}

	token := strings.TrimSpace(getenv("HOSTVIGIL_TOKEN"))
	if token == "" {
		return Config{}, errors.New("HOSTVIGIL_TOKEN is required")
	}

	interval := DefaultInterval
	if raw := strings.TrimSpace(getenv("HOSTVIGIL_INTERVAL")); raw != "" {
		interval, err = time.ParseDuration(raw)
		if err != nil {
			return Config{}, fmt.Errorf("HOSTVIGIL_INTERVAL: %w", err)
		}
		if interval < MinInterval {
			return Config{}, fmt.Errorf("HOSTVIGIL_INTERVAL must be at least %s", MinInterval)
		}
	}

	return Config{ServerURL: serverURL, Token: token, Interval: interval}, nil
}
