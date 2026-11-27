// Command hostvigil-agent runs on a monitored server.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yusufkizgin/hostvigil-agent/internal/config"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `usage: hostvigil-agent <command>

commands:
  run       start the agent
  check     validate the configuration and exit
  version   print the version
`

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
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
}

func load() config.Config {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		slog.Error("invalid configuration", "error", err)
		// 78 is EX_CONFIG; the systemd unit does not restart on it.
		os.Exit(78)
	}
	return cfg
}

func run(cfg config.Config) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// The token is never logged.
	slog.Info("agent started", "version", version, "server", cfg.ServerURL.Host, "interval", cfg.Interval.String())
	slog.Warn("pre-alpha: no data is collected or sent yet")

	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			slog.Info("agent stopped")
			return
		case <-ticker.C:
			slog.Debug("tick")
		}
	}
}
