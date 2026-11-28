// Package state keeps the host credential on disk.
package state

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const fileName = "credentials"

// Credentials is what the agent remembers after enrolling.
type Credentials struct {
	// Server the credential was issued by. It is never sent anywhere else.
	Server     string `json:"server"`
	HostID     string `json:"host_id"`
	Credential string `json:"credential"`
	// TokenHash identifies the enrollment token that was used, so that a new
	// token in the configuration triggers a new enrollment.
	TokenHash string `json:"token_hash"`
}

// HashToken returns the identifier stored for an enrollment token.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Load returns nil without an error when the host has not enrolled yet.
func Load(dir string) (*Credentials, error) {
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var credentials Credentials
	if err := json.Unmarshal(data, &credentials); err != nil {
		return nil, fmt.Errorf("credentials file is corrupt: %w", err)
	}
	return &credentials, nil
}

// Save writes the credentials readable by the agent only, replacing the file in one step.
func Save(dir string, credentials Credentials) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(credentials)
	if err != nil {
		return err
	}
	// CreateTemp creates the file with mode 0600.
	file, err := os.CreateTemp(dir, fileName+".*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())

	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, fileName))
}
