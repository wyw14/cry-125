package envelope

import (
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/model"
)

type PermitManager struct {
	mu      sync.RWMutex
	writer  journal.ProofWriter
	permits map[string]model.EnvelopePermit
}

func NewPermitManager(writer journal.ProofWriter) (*PermitManager, error) {
	if writer == nil {
		return nil, fmt.Errorf("pressure proof writer is required")
	}
	return &PermitManager{writer: writer, permits: map[string]model.EnvelopePermit{}}, nil
}

func (m *PermitManager) Hold(cavernID, operationID, policyRevision, reason string, now time.Time) model.EnvelopePermit {
	permit := model.NewHoldPermit(cavernID, operationID, policyRevision, reason, now)
	m.mu.Lock()
	m.permits[cavernID] = permit
	m.mu.Unlock()
	return permit
}

func (m *PermitManager) CommitClear(evaluation Evaluation, cavernID, operationID string, observations []model.Observation, now time.Time) (model.EnvelopePermit, error) {
	if !evaluation.Allowed {
		return m.Hold(cavernID, operationID, evaluation.PolicyRevision, "envelope evaluation blocked", now), fmt.Errorf("envelope evaluation is not clear")
	}
	proof := journal.NewPressureProof(cavernID, operationID, evaluation.PolicyRevision, evaluation.Thermal, observations, evaluation.Quorum, now)
	// The durable pressure proof is the recoverable evidence for a clear permit,
	// so it must be written before the in-memory permit is marked clear. A write
	// failure leaves the permit on hold and surfaces an error instead of
	// releasing the cavern without recoverable evidence.
	if err := m.writer.SavePressureProof(proof); err != nil {
		return m.Hold(cavernID, operationID, evaluation.PolicyRevision, "pressure proof not durable", now), fmt.Errorf("save envelope trace: %w", err)
	}
	permit := model.NewHoldPermit(cavernID, operationID, evaluation.PolicyRevision, "proof committed", now)
	cleared, err := permit.Clear(proof.Revision, now)
	if err != nil {
		return permit, err
	}
	m.mu.Lock()
	m.permits[cavernID] = cleared
	m.mu.Unlock()
	return cleared, nil
}

func (m *PermitManager) Restore(permits []model.EnvelopePermit) error {
	staged := make(map[string]model.EnvelopePermit, len(permits))
	for _, permit := range permits {
		if permit.CavernID == "" || permit.PolicyRevision == "" {
			return fmt.Errorf("recovered permit identity is incomplete")
		}
		if permit.State == model.PermitClear && permit.ProofRevision == "" {
			return fmt.Errorf("clear permit lacks pressure proof")
		}
		staged[permit.CavernID] = permit
	}
	m.mu.Lock()
	m.permits = staged
	m.mu.Unlock()
	return nil
}

func (m *PermitManager) Snapshot() []model.EnvelopePermit {
	m.mu.RLock()
	defer m.mu.RUnlock()
	items := make([]model.EnvelopePermit, 0, len(m.permits))
	for _, permit := range m.permits {
		items = append(items, permit)
	}
	return items
}
