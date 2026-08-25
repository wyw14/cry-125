package vent

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type SafingState string

const (
	SafingRunning  SafingState = "running"
	SafingRelieved SafingState = "pressure_relieved"
	SafingBlocked  SafingState = "blocked"
)

type SafingResult struct {
	CavernID string        `json:"cavern_id"`
	State    SafingState   `json:"state"`
	Steps    []DriveResult `json:"steps"`
	Failed   string        `json:"failed,omitempty"`
	At       time.Time     `json:"at"`
}

type SafingCoordinator struct {
	mu      sync.RWMutex
	driver  ValveDriver
	results map[string]SafingResult
}

func NewSafingCoordinator(driver ValveDriver) (*SafingCoordinator, error) {
	if driver == nil {
		return nil, fmt.Errorf("vent valve driver is required")
	}
	return &SafingCoordinator{driver: driver, results: map[string]SafingResult{}}, nil
}

func (s *SafingCoordinator) Relieve(ctx context.Context, cavernID string, valves []string, timeout time.Duration, now time.Time) (SafingResult, error) {
	if cavernID == "" || len(valves) == 0 || timeout <= 0 {
		return SafingResult{}, fmt.Errorf("safing inputs are incomplete")
	}
	result := SafingResult{CavernID: cavernID, State: SafingRunning, At: now.UTC()}
	for _, valveID := range valves {
		drive, err := s.driver.Open(ctx, valveID, timeout, now)
		result.Steps = append(result.Steps, drive)
		if err != nil || drive.Status != DriveConfirmed || drive.Position != "open" {
			result.State = SafingBlocked
			result.Failed = valveID
			s.store(result)
			if err != nil {
				return result, fmt.Errorf("vent valve %s: %w", valveID, err)
			}
			return result, fmt.Errorf("vent valve %s was not confirmed open", valveID)
		}
	}
	result.State = SafingRelieved
	s.store(result)
	return result, nil
}

func (s *SafingCoordinator) store(result SafingResult) {
	s.mu.Lock()
	s.results[result.CavernID] = result
	s.mu.Unlock()
}

func (s *SafingCoordinator) Result(cavernID string) (SafingResult, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result, ok := s.results[cavernID]
	result.Steps = append([]DriveResult(nil), result.Steps...)
	return result, ok
}

func (s *SafingCoordinator) Results() []SafingResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]SafingResult, 0, len(s.results))
	for _, result := range s.results {
		result.Steps = append([]DriveResult(nil), result.Steps...)
		items = append(items, result)
	}
	return items
}
