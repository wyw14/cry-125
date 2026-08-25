package wellhead

import (
	"fmt"
	"math"
	"sync"
	"time"
)

type FlowWindow struct {
	Deadband       float64       `json:"deadband"`
	Required       time.Duration `json:"required"`
	ContinuousFrom time.Time     `json:"continuous_from"`
	LastAt         time.Time     `json:"last_at"`
	LastFlow       float64       `json:"last_flow"`
	Ready          bool          `json:"ready"`
}

type FlowMonitor struct {
	mu      sync.Mutex
	windows map[string]*FlowWindow
}

func NewFlowMonitor() *FlowMonitor {
	return &FlowMonitor{windows: map[string]*FlowWindow{}}
}

func (m *FlowMonitor) Begin(operationID string, deadband float64, required time.Duration) error {
	if operationID == "" || deadband <= 0 || math.IsNaN(deadband) || required <= 0 {
		return fmt.Errorf("flow window inputs are invalid")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.windows[operationID] = &FlowWindow{Deadband: deadband, Required: required}
	return nil
}

func (m *FlowMonitor) Observe(operationID string, flow float64, now time.Time) (FlowWindow, error) {
	if math.IsNaN(flow) || math.IsInf(flow, 0) {
		return FlowWindow{}, fmt.Errorf("flow is not finite")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	window, ok := m.windows[operationID]
	if !ok {
		return FlowWindow{}, fmt.Errorf("flow window does not exist")
	}
	if !window.LastAt.IsZero() && !now.After(window.LastAt) {
		return FlowWindow{}, fmt.Errorf("flow time must advance")
	}
	window.LastAt = now.UTC()
	window.LastFlow = flow
	if math.Abs(flow) > window.Deadband {
		window.ContinuousFrom = time.Time{}
		window.Ready = false
		return *window, nil
	}
	if window.ContinuousFrom.IsZero() {
		window.ContinuousFrom = now.UTC()
	}
	window.Ready = now.Sub(window.ContinuousFrom) >= window.Required
	return *window, nil
}
