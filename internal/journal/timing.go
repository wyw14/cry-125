package journal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type TimingWindow struct {
	CavernID       string        `json:"cavern_id"`
	OperationID    string        `json:"operation_id"`
	Generation     uint64        `json:"generation"`
	Accumulated    time.Duration `json:"accumulated"`
	LastObservedAt time.Time     `json:"last_observed_at"`
	ContinuityOpen bool          `json:"continuity_open"`
	GapCount       int           `json:"gap_count"`
}

func (w TimingWindow) Validate() error {
	if w.CavernID == "" || w.OperationID == "" || w.Generation == 0 {
		return fmt.Errorf("timing window ownership is incomplete")
	}
	if w.Accumulated < 0 || w.GapCount < 0 {
		return fmt.Errorf("timing window counters cannot be negative")
	}
	return nil
}

type TimingStore struct {
	mu   sync.Mutex
	path string
}

func NewTimingStore(root string) (*TimingStore, error) {
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create timing root: %w", err)
	}
	return &TimingStore{path: filepath.Join(root, "timing.json")}, nil
}

func (s *TimingStore) Save(windows []TimingWindow) error {
	for _, window := range windows {
		if err := window.Validate(); err != nil {
			return err
		}
	}
	data, err := json.MarshalIndent(windows, "", "  ")
	if err != nil {
		return fmt.Errorf("encode timing windows: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	temp := s.path + ".tmp"
	if err := os.WriteFile(temp, append(data, '\n'), 0o644); err != nil {
		return fmt.Errorf("write timing windows: %w", err)
	}
	if err := os.Rename(temp, s.path); err != nil {
		os.Remove(temp)
		return fmt.Errorf("commit timing windows: %w", err)
	}
	return nil
}

func (s *TimingStore) Load() ([]TimingWindow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return []TimingWindow{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read timing windows: %w", err)
	}
	var windows []TimingWindow
	if err := json.Unmarshal(data, &windows); err != nil {
		return nil, fmt.Errorf("decode timing windows: %w", err)
	}
	for _, window := range windows {
		if err := window.Validate(); err != nil {
			return nil, err
		}
	}
	return windows, nil
}
