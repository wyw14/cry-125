package dryer

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type ValveAction string

const (
	ActionFreeze         ValveAction = "freeze_flow"
	ActionIsolateOutlet  ValveAction = "isolate_outlet"
	ActionConfirmDelta   ValveAction = "confirm_pressure_delta"
	ActionConnectStandby ValveAction = "connect_standby"
	ActionResume         ValveAction = "resume_flow"
)

type SwitchStep struct {
	Action ValveAction `json:"action"`
	BedID  string      `json:"bed_id"`
	At     time.Time   `json:"at"`
}

type ValveDriver interface {
	Execute(context.Context, SwitchStep) error
}

type Switcher struct {
	mu      sync.Mutex
	cycle   *Cycle
	driver  ValveDriver
	history []SwitchStep
}

func NewSwitcher(cycle *Cycle, driver ValveDriver) (*Switcher, error) {
	if cycle == nil || driver == nil {
		return nil, fmt.Errorf("dryer switch dependencies are required")
	}
	return &Switcher{cycle: cycle, driver: driver}, nil
}

func (s *Switcher) BreakthroughSwitch(ctx context.Context, spentID, standbyID string, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	spent, ok := s.cycle.Bed(spentID)
	if !ok || spent.State != BedOnline {
		return fmt.Errorf("spent bed is not online")
	}
	standby, ok := s.cycle.Bed(standbyID)
	if !ok || standby.State != BedStandby {
		return fmt.Errorf("standby bed is not available")
	}
	steps := []SwitchStep{
		{Action: ActionFreeze, BedID: spentID, At: now.UTC()},
		{Action: ActionConnectStandby, BedID: standbyID, At: now.UTC()},
		{Action: ActionConfirmDelta, BedID: standbyID, At: now.UTC()},
		{Action: ActionIsolateOutlet, BedID: spentID, At: now.UTC()},
		{Action: ActionResume, BedID: standbyID, At: now.UTC()},
	}
	for _, step := range steps {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.driver.Execute(ctx, step); err != nil {
			return fmt.Errorf("dryer switch %s: %w", step.Action, err)
		}
		s.history = append(s.history, step)
		if step.Action == ActionIsolateOutlet {
			if err := s.cycle.Update(spentID, BedIsolating, spent.DewpointC, spent.PressureBar, now); err != nil {
				return err
			}
		}
		if step.Action == ActionConnectStandby {
			if err := s.cycle.Update(standbyID, BedOnline, standby.DewpointC, standby.PressureBar, now); err != nil {
				return err
			}
		}
	}
	return s.cycle.Update(spentID, BedRegenerating, spent.DewpointC, spent.PressureBar, now)
}

func (s *Switcher) History() []SwitchStep {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SwitchStep(nil), s.history...)
}

type MemoryValveDriver struct {
	mu     sync.Mutex
	failAt ValveAction
}

func NewMemoryValveDriver(failAt ValveAction) *MemoryValveDriver {
	return &MemoryValveDriver{failAt: failAt}
}

func (d *MemoryValveDriver) Execute(ctx context.Context, step SwitchStep) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.failAt != "" && d.failAt == step.Action {
		return fmt.Errorf("driver rejected %s", step.Action)
	}
	return nil
}
