package sensor

import (
	"fmt"
	"sync"

	"github.com/wyw14/cry-125/internal/model"
)

type Ingestor struct {
	mu         sync.RWMutex
	latest     map[string]model.Observation
	byCavern   map[string][]model.Observation
	generation map[string]uint64
}

func NewIngestor() *Ingestor {
	return &Ingestor{
		latest:     map[string]model.Observation{},
		byCavern:   map[string][]model.Observation{},
		generation: map[string]uint64{},
	}
}

func (i *Ingestor) Bind(cavernID, operationID string, generation uint64) error {
	if cavernID == "" || operationID == "" || generation == 0 {
		return fmt.Errorf("cavern, operation and generation are required")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.generation[cavernID] = generation
	return nil
}

func (i *Ingestor) Accept(observation model.Observation) error {
	if err := observation.Validate(); err != nil {
		return err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if expected := i.generation[observation.CavernID]; expected != 0 && observation.Generation != expected {
		return fmt.Errorf("observation generation %d does not match %d", observation.Generation, expected)
	}
	key := observation.CavernID + ":" + string(observation.Metric) + ":" + observation.PhysicalID
	if existing, ok := i.latest[key]; ok && observation.ObservedAt.Before(existing.ObservedAt) {
		return fmt.Errorf("observation precedes latest source sample")
	}
	i.latest[key] = observation
	i.byCavern[observation.CavernID] = append(i.byCavern[observation.CavernID], observation)
	return nil
}

func (i *Ingestor) CavernCount() int {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return len(i.byCavern)
}
