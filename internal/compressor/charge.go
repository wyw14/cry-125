package compressor

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type Machine struct {
	mu       sync.Mutex
	commands []StageCommand
	speedRPM int
	fence    map[string]uint64
}

func NewMachine() *Machine {
	return &Machine{fence: map[string]uint64{}}
}

func (m *Machine) ApplyStage(command StageCommand) error {
	if command.OperationID == "" || command.Generation == 0 || command.Stage <= 0 || command.SpeedRPM <= 0 {
		return fmt.Errorf("stage command is invalid")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if command.Generation < m.fence[command.OperationID] {
		return fmt.Errorf("stage command belongs to stale generation")
	}
	m.fence[command.OperationID] = command.Generation
	m.speedRPM = command.SpeedRPM
	m.commands = append(m.commands, command)
	return nil
}

func (m *Machine) Stop(operationID string, generation uint64, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if generation < m.fence[operationID] {
		return fmt.Errorf("stop belongs to stale generation")
	}
	m.fence[operationID] = generation
	m.speedRPM = 0
	m.commands = append(m.commands, StageCommand{OperationID: operationID, Generation: generation, Stage: 0, SpeedRPM: 0, IssuedAt: now.UTC()})
	return nil
}

func (m *Machine) Commands() []StageCommand {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]StageCommand(nil), m.commands...)
}

func (m *Machine) Speed() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.speedRPM
}

type Charger struct {
	machine *Machine
	ramp    *RampController
}

func NewCharger(machine *Machine, ramp *RampController) (*Charger, error) {
	if machine == nil || ramp == nil {
		return nil, fmt.Errorf("charger dependencies are required")
	}
	return &Charger{machine: machine, ramp: ramp}, nil
}

func (c *Charger) Start(ctx context.Context, session model.OperationSession, now time.Time) error {
	if session.Mode != model.ModeCharge || session.State != model.SessionRunning {
		return fmt.Errorf("charger requires a running charge session")
	}
	return c.ramp.Start(ctx, session.ID, session.Generation, []int{2400, 4200, 6000}, 25*time.Millisecond)
}

func (c *Charger) Cancel(session model.OperationSession, now time.Time) error {
	snapshot, err := c.ramp.Cancel(session.ID)
	if err != nil {
		return err
	}
	if snapshot.Running {
		return fmt.Errorf("ramp worker is still running")
	}
	return c.machine.Stop(session.ID, session.Generation, now)
}
