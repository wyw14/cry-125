package cavern

import (
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/sensor"
)

type SoakTracker struct {
	mu          sync.Mutex
	operationID string
	cavernID    string
	generation  uint64
	required    time.Duration
	continuity  *sensor.Continuity
	accumulated time.Duration
	lastValue   float64
	stableBand  float64
	ready       bool
	store       *journal.TimingStore
}

func NewSoakTracker(cavernID, operationID string, generation uint64, required, maxGap time.Duration, stableBand float64, store *journal.TimingStore) (*SoakTracker, error) {
	if cavernID == "" || operationID == "" || generation == 0 || required <= 0 || stableBand <= 0 || store == nil {
		return nil, fmt.Errorf("soak tracker inputs are incomplete")
	}
	continuity, err := sensor.NewContinuity(maxGap)
	if err != nil {
		return nil, err
	}
	return &SoakTracker{cavernID: cavernID, operationID: operationID, generation: generation, required: required, continuity: continuity, stableBand: stableBand, store: store}, nil
}

func (s *SoakTracker) Observe(observation model.Observation) (bool, time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if observation.CavernID != s.cavernID || observation.OperationID != s.operationID || observation.Generation != s.generation {
		return false, s.accumulated, fmt.Errorf("temperature observation belongs to another soak")
	}
	gap, continuous, err := s.continuity.Observe(observation)
	if err != nil {
		return false, s.accumulated, err
	}
	if s.lastValue != 0 && abs(observation.Value-s.lastValue) > s.stableBand {
		s.accumulated = 0
		s.continuity.Reset()
		_, _, _ = s.continuity.Observe(observation)
		continuous = false
	}
	if continuous && gap > 0 {
		s.accumulated += gap
	}
	s.lastValue = observation.Value
	s.ready = s.accumulated >= s.required
	window := journal.TimingWindow{
		CavernID: s.cavernID, OperationID: s.operationID, Generation: s.generation,
		Accumulated: s.accumulated, LastObservedAt: observation.ObservedAt,
		ContinuityOpen: continuous, GapCount: s.continuity.GapCount,
	}
	if err := s.store.Save([]journal.TimingWindow{window}); err != nil {
		return false, s.accumulated, err
	}
	return s.ready, s.accumulated, nil
}

func abs(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}
