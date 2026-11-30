// Command hostvigil-agent runs on a monitored server.
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"github.com/yusufkizgin/hostvigil-agent/internal/agent"
	"github.com/yusufkizgin/hostvigil-agent/internal/client"
	"github.com/yusufkizgin/hostvigil-agent/internal/config"
	"github.com/yusufkizgin/hostvigil-agent/internal/docker"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `usage: hostvigil-agent <command>

commands:
  run             enroll if needed, send heartbeats and report containers
  docker-reader   write the container snapshot (needs access to Docker)
  check           validate the configuration and exit
  version         print the version
`

// 78 is EX_CONFIG; the systemd unit does not restart on it.
const exitConfig = 78

func main() {
	if len(os.Args) != 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}

	switch os.Args[1] {
	case "version":
		fmt.Println(version)
	case "check":
		load()
		fmt.Println("configuration is valid")
	case "run":
		run(load())
	case "docker-reader":
		readContainers()
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
}

func load() config.Config {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		os.Exit(exitConfig)
	}
	return cfg
}

func run(cfg config.Config) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hostname, err := os.Hostname()
	if err != nil {
		slog.Error("cannot read the hostname", "error", err)
		os.Exit(1)
	}

	// Neither the token nor the credential is ever logged.
	slog.Info("agent started", "version", version, "server", cfg.ServerURL.Host, "interval", cfg.Interval.String())

	a := &agent.Agent{
		Config:  cfg,
		Version: version,
		Host: client.Registration{
			Hostname:     hostname,
			AgentVersion: version,
			OS:           osName("/etc/os-release"),
			Arch:         runtime.GOARCH,
		},
	}
	if err := a.Run(ctx); err != nil {
		slog.Error("agent cannot continue", "error", err)
		if errors.Is(err, agent.ErrNotEnrolled) || strings.Contains(err.Error(), "rejected the enrollment") {
			os.Exit(exitConfig)
		}
		os.Exit(1)
	}
	slog.Info("agent stopped")
}

// readContainers runs apart from the agent so that only this process, which has
// no network access and takes no input, can reach Docker.
func readContainers() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	socket := valueOr(os.Getenv("HOSTVIGIL_DOCKER_SOCKET"), docker.DefaultSocket)
	snapshot := valueOr(os.Getenv("HOSTVIGIL_DOCKER_SNAPSHOT"), docker.DefaultSnapshot)

	slog.Info("docker reader started", "version", version, "snapshot", snapshot)
	docker.Run(ctx, socket, snapshot)
	slog.Info("docker reader stopped")
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// osName returns the distribution name, or the Go operating system name.
func osName(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return runtime.GOOS
	}
	defer file.Close()

	for scanner := bufio.NewScanner(file); scanner.Scan(); {
		if value, found := strings.CutPrefix(scanner.Text(), "PRETTY_NAME="); found {
			if unquoted, err := strconv.Unquote(value); err == nil {
				return unquoted
			}
			return value
		}
	}
	return runtime.GOOS
}
