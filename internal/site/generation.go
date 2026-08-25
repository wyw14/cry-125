package site

import (
	"fmt"
	"sync"
)

type GenerationBook struct {
	mu         sync.Mutex
	generation map[string]uint64
}

func NewGenerationBook() *GenerationBook {
	return &GenerationBook{generation: map[string]uint64{}}
}

func (b *GenerationBook) Next(cavernID string) (uint64, error) {
	if cavernID == "" {
		return 0, fmt.Errorf("cavern id is required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.generation[cavernID]++
	return b.generation[cavernID], nil
}

func (b *GenerationBook) Restore(cavernID string, generation uint64) error {
	if cavernID == "" || generation == 0 {
		return fmt.Errorf("cavern and positive generation are required")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if current := b.generation[cavernID]; generation < current {
		return fmt.Errorf("generation %d is older than %d", generation, current)
	}
	b.generation[cavernID] = generation
	return nil
}

func (b *GenerationBook) Snapshot() map[string]uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	copy := make(map[string]uint64, len(b.generation))
	for cavernID, generation := range b.generation {
		copy[cavernID] = generation
	}
	return copy
}
