// Package docker reads the container list and usage from the Docker Engine and
// writes a reduced snapshot that the agent can read without Docker access.
//
// Only two GET requests are ever made. Environment variables, commands, mounts
// and labels never reach the snapshot.
package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	// DefaultSocket is where the Docker Engine listens.
	DefaultSocket = "/var/run/docker.sock"

	maxContainers = 500
	maxName       = 200
	maxImage      = 300
	maxResponse   = 16 << 20
	swarmService  = "com.docker.swarm.service.name"
)

// Container is one entry of the snapshot. A Swarm service with several tasks
// is a single entry.
type Container struct {
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
	State string `json:"state,omitempty"`
	// CPUPercent is the share of the whole host, 0 to 100. It is unknown until
	// the second reading.
	CPUPercent  *float64 `json:"cpu_percent,omitempty"`
	MemoryBytes *uint64  `json:"memory_bytes,omitempty"`
}

// Collector reads from one Docker Engine.
type Collector struct {
	base     string
	http     *http.Client
	previous map[string]cpuReading
}

type cpuReading struct {
	container uint64
	system    uint64
}

// NewCollector returns a collector that talks to the engine on a unix socket.
func NewCollector(socket string) *Collector {
	return newCollector("http://docker", &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "unix", socket)
			},
		},
	})
}

func newCollector(base string, client *http.Client) *Collector {
	return &Collector{base: base, http: client, previous: map[string]cpuReading{}}
}

type listed struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	Image  string            `json:"Image"`
	State  string            `json:"State"`
	Labels map[string]string `json:"Labels"`
}

type statistics struct {
	CPU struct {
		Usage struct {
			Total uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		System uint64 `json:"system_cpu_usage"`
	} `json:"cpu_stats"`
	Memory struct {
		Usage uint64            `json:"usage"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
}

// Collect returns the current containers, sorted by name.
func (c *Collector) Collect(ctx context.Context) ([]Container, error) {
	var list []listed
	if err := c.get(ctx, "/containers/json?all=1", &list); err != nil {
		return nil, err
	}

	entries := map[string]*Container{}
	readings := map[string]cpuReading{}

	for _, item := range list {
		name := displayName(item)
		if name == "" {
			continue
		}
		entry := entries[name]
		if entry == nil {
			if len(entries) == maxContainers {
				continue
			}
			entry = &Container{Name: name, Image: imageName(item.Image), State: item.State}
			entries[name] = entry
		}
		if item.State != "running" {
			continue
		}
		// A running task wins over the stopped ones left by earlier deployments.
		entry.State = item.State
		entry.Image = imageName(item.Image)

		var stats statistics
		if err := c.get(ctx, "/containers/"+url.PathEscape(item.ID)+"/stats?stream=false&one-shot=true", &stats); err != nil {
			// The container may have stopped between the two requests.
			continue
		}
		addMemory(entry, stats)

		reading := cpuReading{container: stats.CPU.Usage.Total, system: stats.CPU.System}
		readings[item.ID] = reading
		if last, found := c.previous[item.ID]; found && reading.system > last.system && reading.container >= last.container {
			addCPU(entry, float64(reading.container-last.container)/float64(reading.system-last.system)*100)
		}
	}
	c.previous = readings

	result := make([]Container, 0, len(entries))
	for _, entry := range entries {
		result = append(result, *entry)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

func addCPU(entry *Container, percent float64) {
	if entry.CPUPercent != nil {
		percent += *entry.CPUPercent
	}
	percent = math.Round(min(percent, 100)*100) / 100
	entry.CPUPercent = &percent
}

// addMemory counts what `docker stats` shows: usage without the file cache that
// the kernel can drop at any time.
func addMemory(entry *Container, stats statistics) {
	used := stats.Memory.Usage
	cache, found := stats.Memory.Stats["inactive_file"]
	if !found {
		cache = stats.Memory.Stats["total_inactive_file"]
	}
	if cache < used {
		used -= cache
	}
	if entry.MemoryBytes != nil {
		used += *entry.MemoryBytes
	}
	entry.MemoryBytes = &used
}

func displayName(item listed) string {
	name := item.Labels[swarmService]
	if name == "" && len(item.Names) > 0 {
		name = strings.TrimPrefix(item.Names[0], "/")
	}
	return cut(name, maxName)
}

func imageName(image string) string {
	name, _, _ := strings.Cut(image, "@")
	return cut(name, maxImage)
}

func cut(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	return strings.ToValidUTF8(text[:limit], "")
}

func (c *Collector) get(ctx context.Context, path string, reply any) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("docker answered %d", response.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(response.Body, maxResponse)).Decode(reply)
}
