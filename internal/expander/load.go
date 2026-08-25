package expander

import (
	"fmt"
	"sync"
	"time"
)

type LoadCommand struct {
	OperationID string    `json:"operation_id"`
	Generation  uint64    `json:"generation"`
	Megawatts   float64   `json:"megawatts"`
	IssuedAt    time.Time `json:"issued_at"`
}

type Loader struct {
	mu       sync.Mutex
	commands []LoadCommand
	current  map[string]LoadCommand
}

func NewLoader() *Loader {
	return &Loader{current: map[string]LoadCommand{}}
}

func (l *Loader) Apply(command LoadCommand) error {
	if command.OperationID == "" || command.Generation == 0 || command.Megawatts < 0 || command.IssuedAt.IsZero() {
		return fmt.Errorf("expander load command is invalid")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if current, ok := l.current[command.OperationID]; ok && command.Generation < current.Generation {
		return fmt.Errorf("expander command belongs to stale generation")
	} else if ok && command.Megawatts > 0 && command.Megawatts < current.Megawatts {
		command.Megawatts = current.Megawatts
	}
	l.current[command.OperationID] = command
	l.commands = append(l.commands, command)
	return nil
}

func (l *Loader) Stop(operationID string, generation uint64, now time.Time) error {
	return l.Apply(LoadCommand{OperationID: operationID, Generation: generation, Megawatts: 0, IssuedAt: now.UTC()})
}
