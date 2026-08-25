package vent

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type DriveStatus string

const (
	DriveConfirmed DriveStatus = "confirmed"
	DrivePending   DriveStatus = "pending"
	DriveFailed    DriveStatus = "failed"
)

type DriveResult struct {
	ValveID   string      `json:"valve_id"`
	Status    DriveStatus `json:"status"`
	Position  string      `json:"position"`
	ErrorText string      `json:"error,omitempty"`
	At        time.Time   `json:"at"`
}

type ValveDriver interface {
	Open(context.Context, string, time.Duration, time.Time) (DriveResult, error)
}

type MemoryDriver struct {
	mu      sync.Mutex
	results map[string]DriveResult
}

func NewMemoryDriver() *MemoryDriver {
	return &MemoryDriver{results: map[string]DriveResult{}}
}

func (d *MemoryDriver) Set(valveID string, result DriveResult) {
	d.mu.Lock()
	d.results[valveID] = result
	d.mu.Unlock()
}

func (d *MemoryDriver) Open(ctx context.Context, valveID string, timeout time.Duration, now time.Time) (DriveResult, error) {
	if valveID == "" || timeout <= 0 {
		return DriveResult{}, fmt.Errorf("vent valve and timeout are required")
	}
	if err := ctx.Err(); err != nil {
		return DriveResult{}, err
	}
	d.mu.Lock()
	result, ok := d.results[valveID]
	d.mu.Unlock()
	if !ok {
		return DriveResult{ValveID: valveID, Status: DriveConfirmed, Position: "open", At: now.UTC()}, nil
	}
	result.ValveID = valveID
	result.At = now.UTC()
	if result.Status == DriveFailed {
		if result.ErrorText == "" {
			result.ErrorText = "position confirm timeout"
		}
		return result, fmt.Errorf("%s", result.ErrorText)
	}
	if result.Status == DrivePending {
		return result, fmt.Errorf("position confirm timeout")
	}
	return result, nil
}

func (d *MemoryDriver) Snapshot() map[string]DriveResult {
	d.mu.Lock()
	defer d.mu.Unlock()
	copy := make(map[string]DriveResult, len(d.results))
	for key, result := range d.results {
		copy[key] = result
	}
	return copy
}
