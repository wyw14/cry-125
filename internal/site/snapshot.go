package site

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type Snapshot struct {
	Site       Site              `json:"site"`
	Generation map[string]uint64 `json:"generation"`
	SavedAt    time.Time         `json:"saved_at"`
}

type SnapshotStore struct {
	path string
}

func NewSnapshotStore(root string) (*SnapshotStore, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create snapshot root: %w", err)
	}
	return &SnapshotStore{path: filepath.Join(root, "site.json")}, nil
}

func (s *SnapshotStore) Save(snapshot Snapshot) error {
	if snapshot.Site.ID == "" || snapshot.SavedAt.IsZero() {
		return fmt.Errorf("snapshot site and time are required")
	}
	data, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("encode site snapshot: %w", err)
	}
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write site snapshot: %w", err)
	}
	if err := os.Rename(temp, s.path); err != nil {
		os.Remove(temp)
		return fmt.Errorf("commit site snapshot: %w", err)
	}
	return nil
}

func (s *SnapshotStore) Load() (Snapshot, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read site snapshot: %w", err)
	}
	var snapshot Snapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return Snapshot{}, fmt.Errorf("decode site snapshot: %w", err)
	}
	return snapshot, nil
}

func (s *SnapshotStore) Path() string {
	return s.path
}
