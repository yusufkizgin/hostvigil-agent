package docker

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

const (
	// DefaultSnapshot is the file the reader writes and the agent reads.
	DefaultSnapshot = "/run/hostvigil-docker/containers.json"

	// ReadEvery is how often the reader refreshes the snapshot.
	ReadEvery = 15 * time.Second

	maxSnapshot = 1 << 20
)

// Snapshot is the whole content of the file.
type Snapshot struct {
	ObservedAt time.Time   `json:"observed_at"`
	Containers []Container `json:"containers"`
}

// Write replaces the file in one step. The group of the directory owner can
// read it, nobody else.
func Write(path string, snapshot Snapshot) error {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".snapshot-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	_, err = file.Write(data)
	err = errors.Join(err, file.Chmod(0o640), file.Close())
	if err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

// Read returns nil without an error when there is no snapshot, which means the
// reader service is not enabled.
func Read(path string) (*Snapshot, error) {
	file, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var snapshot Snapshot
	if err := json.NewDecoder(io.LimitReader(file, maxSnapshot)).Decode(&snapshot); err != nil {
		return nil, err
	}
	if snapshot.Containers == nil {
		snapshot.Containers = []Container{}
	}
	return &snapshot, nil
}

// Run refreshes the snapshot until ctx is cancelled.
func Run(ctx context.Context, socket, path string) {
	collector := NewCollector(socket)
	failing := false
	ticker := time.NewTicker(ReadEvery)
	defer ticker.Stop()

	for {
		containers, err := collector.Collect(ctx)
		if err == nil {
			err = Write(path, Snapshot{ObservedAt: time.Now().UTC(), Containers: containers})
		}
		if ctx.Err() != nil {
			return
		}
		// One line when it starts failing and one when it recovers.
		if err != nil && !failing {
			slog.Error("cannot read the containers", "error", err)
		}
		if err == nil && failing {
			slog.Info("reading the containers again")
		}
		failing = err != nil

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
