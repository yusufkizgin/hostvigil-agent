package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const containerList = `[
  {"Id":"a1","Names":["/web.1.xyz"],"Image":"shop/web:42@sha256:abc","State":"running",
   "Labels":{"com.docker.swarm.service.name":"web","secret":"do-not-send"},"Command":"run --password=x"},
  {"Id":"a2","Names":["/web.2.xyz"],"Image":"shop/web:42","State":"running","Labels":{"com.docker.swarm.service.name":"web"}},
  {"Id":"a0","Names":["/web.1.old"],"Image":"shop/web:41","State":"exited","Labels":{"com.docker.swarm.service.name":"web"}},
  {"Id":"b1","Names":["/worker"],"Image":"shop/worker","State":"exited"}
]`

func TestCollectReducesAndAggregates(t *testing.T) {
	reading := uint64(0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method %s", r.Method)
		}
		if r.URL.Path == "/containers/json" {
			reading++
			fmt.Fprint(w, containerList)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/stats") || strings.Contains(r.URL.Path, "a0") || strings.Contains(r.URL.Path, "b1") {
			t.Errorf("unexpected request %s", r.URL.Path)
		}
		// Each task uses 10% of the host between two readings.
		fmt.Fprintf(w, `{"cpu_stats":{"cpu_usage":{"total_usage":%d},"system_cpu_usage":%d},
			"memory_stats":{"usage":1000,"stats":{"inactive_file":400}}}`, reading*100, reading*1000)
	}))
	defer server.Close()
	collector := newCollector(server.URL, server.Client())

	first, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first[0].CPUPercent != nil {
		t.Error("the first reading cannot know the CPU use")
	}

	second, err := collector.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(second) != 2 {
		t.Fatalf("expected web and worker, got %d entries", len(second))
	}
	web, worker := second[0], second[1]
	if web.Name != "web" || web.State != "running" || web.Image != "shop/web:42" {
		t.Errorf("unexpected entry %+v", web)
	}
	if web.CPUPercent == nil || *web.CPUPercent != 20 || web.MemoryBytes == nil || *web.MemoryBytes != 1200 {
		t.Errorf("tasks were not summed: %+v", web)
	}
	if worker.State != "exited" || worker.CPUPercent != nil || worker.MemoryBytes != nil {
		t.Errorf("unexpected entry %+v", worker)
	}

	data, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	for _, hidden := range []string{"do-not-send", "password", "com.docker"} {
		if strings.Contains(string(data), hidden) {
			t.Errorf("snapshot contains %q", hidden)
		}
	}
}

func TestSnapshotRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "containers.json")

	if missing, err := Read(path); missing != nil || err != nil {
		t.Fatalf("a missing file means no snapshot, got %v %v", missing, err)
	}

	observed := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	if err := Write(path, Snapshot{ObservedAt: observed}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.ObservedAt.Equal(observed) || snapshot.Containers == nil {
		t.Errorf("unexpected snapshot %+v", snapshot)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Errorf("temporary files were left behind: %v %v", entries, err)
	}
}
