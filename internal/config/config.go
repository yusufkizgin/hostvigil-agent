// Package config reads the agent settings from the environment.
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/yusufkizgin/hostvigil-agent/internal/docker"
)

const (
	DefaultInterval = 10 * time.Second
	MinInterval     = 5 * time.Second
	DefaultStateDir = "/var/lib/hostvigil"
)

// Config holds the validated agent settings.
type Config struct {
	ServerURL *url.URL
	// Token is the single use enrollment token. It may be empty once the host is enrolled.
	Token    string
	Interval time.Duration
	StateDir string
	// DockerSnapshot is the file written by the optional Docker reader service.
	DockerSnapshot string
}

// Load builds a Config using getenv, normally os.Getenv.
func Load(getenv func(string) string) (Config, error) {
	rawURL := strings.TrimSpace(getenv("HOSTVIGIL_SERVER_URL"))
	if rawURL == "" {
		return Config{}, errors.New("HOSTVIGIL_SERVER_URL is required")
	}
	serverURL, err := url.Parse(strings.TrimRight(rawURL, "/"))
	if err != nil || serverURL.Hostname() == "" {
		return Config{}, errors.New("HOSTVIGIL_SERVER_URL is not a valid URL")
	}
	// The credential travels with every request, so plain HTTP is only accepted
	// for a server on this same machine, where it never reaches a network.
	if serverURL.Scheme != "https" && !(serverURL.Scheme == "http" && isLoopback(serverURL.Hostname())) {
		return Config{}, errors.New("HOSTVIGIL_SERVER_URL must use https")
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

	stateDir := strings.TrimSpace(getenv("HOSTVIGIL_STATE_DIR"))
	if stateDir == "" {
		stateDir = DefaultStateDir
	}

	snapshot := strings.TrimSpace(getenv("HOSTVIGIL_DOCKER_SNAPSHOT"))
	if snapshot == "" {
		snapshot = docker.DefaultSnapshot
	}

	return Config{
		DockerSnapshot: snapshot,
		ServerURL:      serverURL,
		Token:          strings.TrimSpace(getenv("HOSTVIGIL_TOKEN")),
		Interval:       interval,
		StateDir:       stateDir,
	}, nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
