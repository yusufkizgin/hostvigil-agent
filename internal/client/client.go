// Package client talks to the monitoring server. See docs/protocol.md.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/yusufkizgin/hostvigil-agent/internal/docker"
)

const (
	basePath    = "/api/agent/v1"
	timeout     = 10 * time.Second
	maxResponse = 64 << 10
)

// StatusError is returned when the server answers with a status other than success.
type StatusError struct {
	Code int
	// RetryAfter is set when the server asked the agent to wait.
	RetryAfter time.Duration
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("server answered %d %s", e.Code, http.StatusText(e.Code))
}

// Client sends protocol requests to one server.
type Client struct {
	server    string
	userAgent string
	http      *http.Client
}

// New returns a client for the server. TLS certificates are always verified.
func New(server *url.URL, version string) *Client {
	return &Client{
		server:    server.String(),
		userAgent: "hostvigil-agent/" + version,
		http: &http.Client{
			Timeout: timeout,
			// A redirect could carry the credential to another place, so none is followed.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Registration describes this host to the server.
type Registration struct {
	Hostname     string `json:"hostname"`
	AgentVersion string `json:"agent_version"`
	OS           string `json:"os,omitempty"`
	Arch         string `json:"arch,omitempty"`
}

// Enrollment is the identity the server issued.
type Enrollment struct {
	HostID     string `json:"host_id"`
	Credential string `json:"credential"`
}

// Heartbeat tells the server that the agent is alive.
type Heartbeat struct {
	SentAt          time.Time `json:"sent_at"`
	AgentVersion    string    `json:"agent_version"`
	UptimeSeconds   int64     `json:"uptime_s"`
	DroppedMessages int64     `json:"dropped_messages"`
}

// HeartbeatReply is the server's answer to a heartbeat.
type HeartbeatReply struct {
	ServerTime    time.Time `json:"server_time"`
	ConfigVersion int       `json:"config_version"`
}

// Discovery lists what runs on the host.
type Discovery struct {
	MessageID  string             `json:"message_id"`
	ObservedAt time.Time          `json:"observed_at"`
	Containers []docker.Container `json:"containers"`
}

// SendDiscovery sends the container list. The server answers with no content.
func (c *Client) SendDiscovery(ctx context.Context, credential string, discovery Discovery) error {
	return c.post(ctx, "/discovery", credential, discovery, nil)
}

// Register exchanges a single use enrollment token for a host credential.
func (c *Client) Register(ctx context.Context, token string, registration Registration) (Enrollment, error) {
	var enrollment Enrollment
	if err := c.post(ctx, "/register", token, registration, &enrollment); err != nil {
		return Enrollment{}, err
	}
	if enrollment.HostID == "" || enrollment.Credential == "" {
		return Enrollment{}, fmt.Errorf("server returned an incomplete enrollment")
	}
	return enrollment, nil
}

// SendHeartbeat sends one heartbeat.
func (c *Client) SendHeartbeat(ctx context.Context, credential string, heartbeat Heartbeat) (HeartbeatReply, error) {
	var reply HeartbeatReply
	err := c.post(ctx, "/heartbeat", credential, heartbeat, &reply)
	return reply, err
}

func (c *Client) post(ctx context.Context, path, bearer string, body, reply any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.server+basePath+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+bearer)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", c.userAgent)

	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode > 299 {
		failure := &StatusError{Code: response.StatusCode}
		if seconds, err := strconv.Atoi(response.Header.Get("Retry-After")); err == nil && seconds > 0 {
			failure.RetryAfter = time.Duration(seconds) * time.Second
		}
		return failure
	}

	if reply == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(response.Body, maxResponse)).Decode(reply)
}
