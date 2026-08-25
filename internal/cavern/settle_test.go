package cavern

import (
	"errors"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/envelope"
	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/model"
)

// failingProofWriter simulates the "no space left on device" condition
// reported while saving the envelope pressure/temperature trace.
type failingProofWriter struct{}

func (failingProofWriter) SavePressureProof(journal.PressureProof) error {
	return errors.New("no space left on device")
}

func TestSettlement_Review_DiskFailureBlocksClear(t *testing.T) {
	now := time.Date(2026, 8, 25, 9, 0, 0, 0, time.UTC)
	policy, err := envelope.NewPolicy(40, 180, 5, 70, 100, 40*time.Minute)
	if err != nil {
		t.Fatalf("NewPolicy: %v", err)
	}
	evaluator := envelope.NewEvaluator(policy)
	permits, err := envelope.NewPermitManager(failingProofWriter{})
	if err != nil {
		t.Fatalf("NewPermitManager: %v", err)
	}
	settlement, err := NewSettlement(evaluator, permits)
	if err != nil {
		t.Fatalf("NewSettlement: %v", err)
	}

	cavern := model.NewCavern("CA-01", "site-1", now)
	cavern, err = cavern.Begin("op-1", model.ModeDischarge, now)
	if err != nil {
		t.Fatalf("Begin: %v", err)
	}
	cavern, err = cavern.Activate(model.ModeDischarge, now)
	if err != nil {
		t.Fatalf("Activate: %v", err)
	}
	session := model.NewOperationSession(cavern.ID, model.ModeDischarge, 1, now)

	// Healthy thermal state + satisfied quorum: the envelope evaluation is
	// clear, so the only thing that can block the permit is the disk write.
	observations := []model.Observation{
		model.NewObservation("downhole-p1", "pressure-string-1", cavern.ID, model.MetricPressure, cavern.Thermal.PressureBar, now).ForOperation(session.ID, session.Generation),
		model.NewObservation("wellhead-p2", "pressure-string-2", cavern.ID, model.MetricPressure, cavern.Thermal.PressureBar+0.2, now).ForOperation(session.ID, session.Generation),
	}
	quorum := model.PressureQuorum{Required: 2, Healthy: 2, Satisfied: true, Votes: []model.PressureVote{
		{PhysicalID: "pressure-string-1", Value: cavern.Thermal.PressureBar, Healthy: true},
		{PhysicalID: "pressure-string-2", Value: cavern.Thermal.PressureBar + 0.2, Healthy: true},
	}}

	permit, err := settlement.Review(cavern, session, observations, quorum, now)
	if err == nil {
		t.Fatalf("Review must surface an error when the pressure proof write fails")
	}
	if permit.State != model.PermitHold {
		t.Fatalf("permit must stay on hold after write failure, got state=%q", permit.State)
	}
	if permit.ProofRevision != "" {
		t.Fatalf("held permit must not carry a proof revision, got %q", permit.ProofRevision)
	}
}
