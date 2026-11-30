// Package agent enrolls the host, keeps telling the server that it is alive and
// reports the containers.
package agent

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/yusufkizgin/hostvigil-agent/internal/client"
	"github.com/yusufkizgin/hostvigil-agent/internal/config"
	"github.com/yusufkizgin/hostvigil-agent/internal/state"
)

const (
	maxBackoff    = time.Minute
	rejectedRetry = 5 * time.Minute
	maxClockSkew  = 5 * time.Second
)

// ErrNotEnrolled means there is neither a stored credential nor a token to get one.
var ErrNotEnrolled = errors.New("not enrolled: set HOSTVIGIL_TOKEN to a token issued by the server")

// Agent runs against one server.
type Agent struct {
	Config  config.Config
	Version string
	Host    client.Registration

	client    *client.Client
	discovery discovery
}

// Run blocks until ctx is cancelled. It returns an error only when the agent
// cannot work without the operator changing something.
func (a *Agent) Run(ctx context.Context) error {
	a.client = client.New(a.Config.ServerURL, a.Version)
	started := time.Now()

	credentials, err := a.enroll(ctx)
	if err != nil || credentials == nil {
		return err
	}

	failures := 0
	connected := false

	for {
		sentAt := time.Now().UTC()
		reply, err := a.client.SendHeartbeat(ctx, credentials.Credential, client.Heartbeat{
			SentAt:        sentAt,
			AgentVersion:  a.Version,
			UptimeSeconds: int64(time.Since(started).Seconds()),
		})

		var wait time.Duration
		switch {
		case ctx.Err() != nil:
			return nil
		case err != nil:
			failures++
			connected = false
			wait = retryDelay(err, a.Config.Interval, failures)
			slog.Error("heartbeat failed", "error", err, "retry_in", wait.Round(time.Second).String())
		default:
			if !connected {
				slog.Info("connected to the server", "host_id", credentials.HostID)
				if skew := reply.ServerTime.Sub(sentAt).Abs(); skew > maxClockSkew {
					slog.Warn("clock differs from the server", "skew", skew.Round(time.Second).String())
				}
			}
			failures = 0
			connected = true
			a.report(ctx, credentials.Credential, time.Now())
			wait = a.Config.Interval
		}

		if !sleep(ctx, wait) {
			return nil
		}
	}
}

// enroll returns the stored credential, or gets a new one when the configured
// token has not been used yet. A nil result without an error means ctx ended.
func (a *Agent) enroll(ctx context.Context) (*state.Credentials, error) {
	stored, err := state.Load(a.Config.StateDir)
	if err != nil {
		return nil, err
	}
	server := a.Config.ServerURL.String()
	if stored != nil && stored.Server != server {
		slog.Warn("stored credential belongs to another server and is ignored")
		stored = nil
	}

	token := a.Config.Token
	if stored != nil && (token == "" || stored.TokenHash == state.HashToken(token)) {
		return stored, nil
	}
	if token == "" {
		return nil, ErrNotEnrolled
	}

	for failures := 1; ; failures++ {
		enrollment, err := a.client.Register(ctx, token, a.Host)
		if err == nil {
			credentials := state.Credentials{
				Server:     server,
				HostID:     enrollment.HostID,
				Credential: enrollment.Credential,
				TokenHash:  state.HashToken(token),
			}
			if err := state.Save(a.Config.StateDir, credentials); err != nil {
				return nil, fmt.Errorf("enrolled, but the credential could not be saved: %w", err)
			}
			slog.Info("enrolled", "host_id", credentials.HostID)
			return &credentials, nil
		}
		if ctx.Err() != nil {
			return nil, nil
		}

		var status *client.StatusError
		if errors.As(err, &status) && (status.Code == http.StatusUnauthorized || status.Code == http.StatusForbidden || status.Code == http.StatusUnprocessableEntity) {
			return nil, fmt.Errorf("the server rejected the enrollment (is the token expired or already used?): %w", err)
		}

		wait := retryDelay(err, a.Config.Interval, failures)
		slog.Error("enrollment failed", "error", err, "retry_in", wait.Round(time.Second).String())
		if !sleep(ctx, wait) {
			return nil, nil
		}
	}
}

// retryDelay follows section 10 of the protocol.
func retryDelay(err error, interval time.Duration, failures int) time.Duration {
	var status *client.StatusError
	if errors.As(err, &status) {
		switch {
		case status.Code == http.StatusUnauthorized || status.Code == http.StatusForbidden:
			return rejectedRetry
		case status.RetryAfter > 0:
			return status.RetryAfter
		}
	}

	delay := interval
	for i := 1; i < failures && delay < maxBackoff; i++ {
		delay *= 2
	}
	delay = min(delay, maxBackoff)

	// Jitter keeps many agents from returning at the same moment.
	return delay/2 + rand.N(delay/2+1)
}

func sleep(ctx context.Context, duration time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(duration):
		return true
	}
}
