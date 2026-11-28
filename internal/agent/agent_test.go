package agent

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/yusufkizgin/hostvigil-agent/internal/client"
	"github.com/yusufkizgin/hostvigil-agent/internal/config"
	"github.com/yusufkizgin/hostvigil-agent/internal/state"
)

type fakeServer struct {
	mu            sync.Mutex
	registrations int
	bearers       []string
	cancel        context.CancelFunc
}

func (f *fakeServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()

	bearer := r.Header.Get("Authorization")
	switch r.URL.Path {
	case "/api/agent/v1/register":
		if bearer != "Bearer good-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.registrations++
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(client.Enrollment{HostID: "h_1", Credential: "secret-credential"})
	case "/api/agent/v1/heartbeat":
		f.bearers = append(f.bearers, bearer)
		json.NewEncoder(w).Encode(client.HeartbeatReply{ServerTime: time.Now().UTC(), ConfigVersion: 1})
		f.cancel() // one heartbeat is enough for the test
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func run(t *testing.T, fake *fakeServer, address, token, dir string) error {
	t.Helper()
	serverURL, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	fake.cancel = cancel

	a := &Agent{
		Config:  config.Config{ServerURL: serverURL, Token: token, Interval: time.Second, StateDir: dir},
		Version: "test",
		Host:    client.Registration{Hostname: "web-1", AgentVersion: "test"},
	}
	return a.Run(ctx)
}

func TestEnrollsOnceAndThenReusesTheCredential(t *testing.T) {
	fake := &fakeServer{}
	server := httptest.NewServer(fake)
	defer server.Close()
	dir := t.TempDir()

	for range 2 {
		if err := run(t, fake, server.URL, "good-token", dir); err != nil {
			t.Fatalf("run: %v", err)
		}
	}

	if fake.registrations != 1 {
		t.Errorf("registrations = %d, want 1", fake.registrations)
	}
	if len(fake.bearers) != 2 || fake.bearers[1] != "Bearer secret-credential" {
		t.Errorf("heartbeat bearers = %v", fake.bearers)
	}
	stored, err := state.Load(dir)
	if err != nil || stored == nil || stored.HostID != "h_1" || stored.TokenHash == "good-token" {
		t.Errorf("stored = %+v, err = %v", stored, err)
	}
}

func TestRejectedTokenStopsTheAgent(t *testing.T) {
	fake := &fakeServer{}
	server := httptest.NewServer(fake)
	defer server.Close()

	if err := run(t, fake, server.URL, "wrong-token", t.TempDir()); err == nil {
		t.Fatal("expected an error")
	}
}

func TestWithoutTokenOrCredential(t *testing.T) {
	fake := &fakeServer{}
	server := httptest.NewServer(fake)
	defer server.Close()

	if err := run(t, fake, server.URL, "", t.TempDir()); !errors.Is(err, ErrNotEnrolled) {
		t.Fatalf("err = %v", err)
	}
}

func TestCredentialIsNotSentToAnotherServer(t *testing.T) {
	fake := &fakeServer{}
	server := httptest.NewServer(fake)
	defer server.Close()
	dir := t.TempDir()
	err := state.Save(dir, state.Credentials{Server: "https://old.example.com", HostID: "h_0", Credential: "old"})
	if err != nil {
		t.Fatal(err)
	}

	if err := run(t, fake, server.URL, "", dir); !errors.Is(err, ErrNotEnrolled) {
		t.Fatalf("err = %v", err)
	}
	if len(fake.bearers) != 0 {
		t.Errorf("sent %v", fake.bearers)
	}
}

func TestRetryDelay(t *testing.T) {
	rejected := &client.StatusError{Code: http.StatusUnauthorized}
	if got := retryDelay(rejected, time.Second, 1); got != rejectedRetry {
		t.Errorf("401 delay = %s", got)
	}
	limited := &client.StatusError{Code: http.StatusTooManyRequests, RetryAfter: 7 * time.Second}
	if got := retryDelay(limited, time.Second, 1); got != 7*time.Second {
		t.Errorf("429 delay = %s", got)
	}
	for failures := 1; failures < 40; failures++ {
		if got := retryDelay(errors.New("network"), 10*time.Second, failures); got > maxBackoff || got < 5*time.Second {
			t.Fatalf("delay after %d failures = %s", failures, got)
		}
	}
}
