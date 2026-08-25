package dryer

import (
	"fmt"
	"sync"
	"time"
)

type BedState string

const (
	BedOnline       BedState = "online"
	BedStandby      BedState = "standby"
	BedIsolating    BedState = "isolating"
	BedRegenerating BedState = "regenerating"
)

type Bed struct {
	ID          string    `json:"id"`
	State       BedState  `json:"state"`
	DewpointC   float64   `json:"dewpoint_c"`
	PressureBar float64   `json:"pressure_bar"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Cycle struct {
	mu   sync.RWMutex
	beds map[string]Bed
}

func NewCycle(ids []string, now time.Time) (*Cycle, error) {
	if len(ids) < 2 {
		return nil, fmt.Errorf("dryer cycle requires at least two beds")
	}
	beds := make(map[string]Bed, len(ids))
	for index, id := range ids {
		if id == "" {
			return nil, fmt.Errorf("dryer bed id is required")
		}
		state := BedStandby
		if index == 0 {
			state = BedOnline
		}
		beds[id] = Bed{ID: id, State: state, DewpointC: -50, PressureBar: 80, UpdatedAt: now.UTC()}
	}
	return &Cycle{beds: beds}, nil
}

func (c *Cycle) Update(id string, state BedState, dewpointC, pressureBar float64, now time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	bed, ok := c.beds[id]
	if !ok {
		return fmt.Errorf("dryer bed %s does not exist", id)
	}
	if !validBedState(state) {
		return fmt.Errorf("unsupported dryer bed state")
	}
	bed.State = state
	bed.DewpointC = dewpointC
	bed.PressureBar = pressureBar
	bed.UpdatedAt = now.UTC()
	c.beds[id] = bed
	return nil
}

func (c *Cycle) Bed(id string) (Bed, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	bed, ok := c.beds[id]
	return bed, ok
}

func (c *Cycle) Beds() []Bed {
	c.mu.RLock()
	defer c.mu.RUnlock()
	items := make([]Bed, 0, len(c.beds))
	for _, bed := range c.beds {
		items = append(items, bed)
	}
	return items
}

func validBedState(state BedState) bool {
	switch state {
	case BedOnline, BedStandby, BedIsolating, BedRegenerating:
		return true
	default:
		return false
	}
}
