package agent

import (
	"context"
	"crypto/rand"
	"log/slog"
	"time"

	"github.com/yusufkizgin/hostvigil-agent/internal/client"
	"github.com/yusufkizgin/hostvigil-agent/internal/docker"
)

const (
	reportEvery = 30 * time.Second
	// A snapshot older than this means the reader stopped; stale data is not sent.
	maxSnapshotAge = 2 * time.Minute
)

type discovery struct {
	attempted time.Time
	observed  time.Time
	failing   bool
}

// report sends the container snapshot when there is a new one. It never affects
// the heartbeat: a failure is logged and the next round tries again.
func (a *Agent) report(ctx context.Context, credential string, now time.Time) {
	if a.Config.DockerSnapshot == "" || now.Sub(a.discovery.attempted) < reportEvery {
		return
	}

	snapshot, err := docker.Read(a.Config.DockerSnapshot)
	if err == nil {
		if snapshot == nil || now.Sub(snapshot.ObservedAt) > maxSnapshotAge || !snapshot.ObservedAt.After(a.discovery.observed) {
			return
		}
		a.discovery.attempted = now
		err = a.client.SendDiscovery(ctx, credential, client.Discovery{
			MessageID:  "m_" + rand.Text(),
			ObservedAt: snapshot.ObservedAt,
			Containers: snapshot.Containers,
		})
	} else {
		a.discovery.attempted = now
	}

	if ctx.Err() != nil {
		return
	}
	if err != nil {
		if !a.discovery.failing {
			slog.Error("cannot report the containers", "error", err)
		}
		a.discovery.failing = true
		return
	}
	if a.discovery.observed.IsZero() || a.discovery.failing {
		slog.Info("reporting containers", "count", len(snapshot.Containers))
	}
	a.discovery.failing = false
	a.discovery.observed = snapshot.ObservedAt
}
