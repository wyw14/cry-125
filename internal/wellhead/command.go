package wellhead

import (
	"fmt"
	"sync"

	"github.com/wyw14/cry-125/internal/model"
)

type CommandBus struct {
	mu       sync.Mutex
	latest   map[string]uint64
	commands []model.ValveCommand
	position map[string]model.ValvePosition
}

func NewCommandBus(valveIDs []string) (*CommandBus, error) {
	if len(valveIDs) == 0 {
		return nil, fmt.Errorf("valve ids are required")
	}
	positions := make(map[string]model.ValvePosition, len(valveIDs))
	for _, valveID := range valveIDs {
		if valveID == "" {
			return nil, fmt.Errorf("valve id cannot be empty")
		}
		positions[valveID] = model.ValveClosed
	}
	return &CommandBus{latest: map[string]uint64{}, position: positions}, nil
}

func (b *CommandBus) Issue(command model.ValveCommand) error {
	if command.CommandID == "" || command.OperationID == "" || command.ValveID == "" {
		return fmt.Errorf("command identity is incomplete")
	}
	if command.Position != model.ValveOpen && command.Position != model.ValveClosed {
		return fmt.Errorf("unsupported valve position")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, ok := b.position[command.ValveID]; !ok {
		return fmt.Errorf("valve %s does not exist", command.ValveID)
	}
	if command.FencingToken < b.latest[command.ValveID] {
		return fmt.Errorf("stale fencing token for valve %s", command.ValveID)
	}
	b.latest[command.ValveID] = command.FencingToken
	b.position[command.ValveID] = command.Position
	b.commands = append(b.commands, command)
	return nil
}

func (b *CommandBus) Commands() []model.ValveCommand {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]model.ValveCommand(nil), b.commands...)
}

func (b *CommandBus) Positions() map[string]model.ValvePosition {
	b.mu.Lock()
	defer b.mu.Unlock()
	copy := make(map[string]model.ValvePosition, len(b.position))
	for valveID, position := range b.position {
		copy[valveID] = position
	}
	return copy
}
