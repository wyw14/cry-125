package envelope

import (
	"errors"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/model"
)

// failingWriter is a ProofWriter that always fails, simulating the
// "no space left on device" condition reported during envelope settlement.
type failingWriter struct{ calls int }

func (f *failingWriter) SavePressureProof(_ journal.PressureProof) error {
	f.calls++
	return errors.New("no space left on device")
}

func newAllowedEvaluation(now time.Time) Evaluation {
	return Evaluation{
		PolicyRevision: "11111111-1111-1111-1111-111111111111",
		Thermal: model.ThermalState{
			PressureBar:   80,
			TemperatureC: 32,
			WaterPPM:      15,
			MassFlowKgS:   0,
			ObservedAt:    now,
			StateRevision: "11111111-1111-1111-1111-111111111112",
		},
		Quorum:      model.PressureQuorum{Required: 2, Healthy: 2, Satisfied: true},
		Allowed:     true,
		EvaluatedAt: now,
	}
}

// Reproduces the original defect: when SavePressureProof failed (ENOSPC), the
// permit was marked clear in memory and the caller swallowed the error, so the
// cavern was released to discharge without recoverable evidence on disk.
func TestCommitClear_DiskFailureKeepsPermitOnHold(t *testing.T) {
	now := time.Date(2026, 8, 25, 9, 0, 0, 0, time.UTC)
	writer := &failingWriter{}
	mgr, err := NewPermitManager(writer)
	if err != nil {
		t.Fatalf("NewPermitManager: %v", err)
	}
	evaluation := newAllowedEvaluation(now)
	observations := []model.Observation{}

	permit, err := mgr.CommitClear(evaluation, "CA-01", "op-1", observations, now)
	if err == nil {
		t.Fatalf("expected error when pressure proof write fails")
	}
	if permit.State != model.PermitHold {
		t.Fatalf("permit must stay on hold after write failure, got state=%q reason=%q", permit.State, permit.Reason)
	}
	if permit.ProofRevision != "" {
		t.Fatalf("permit must not carry a proof revision when the proof is not durable, got %q", permit.ProofRevision)
	}
	if writer.calls != 1 {
		t.Fatalf("expected exactly one write attempt, got %d", writer.calls)
	}

	// The held permit is the recoverable state: no clear permit without evidence.
	snapshot := mgr.Snapshot()
	if len(snapshot) != 1 {
		t.Fatalf("expected one staged permit, got %d", len(snapshot))
	}
	if snapshot[0].State != model.PermitHold {
		t.Fatalf("staged permit must be hold, got %q", snapshot[0].State)
	}
}

func TestCommitClear_SuccessMarksClearAndPersists(t *testing.T) {
	now := time.Date(2026, 8, 25, 9, 0, 0, 0, time.UTC)
	writer := &recordingWriter{}
	mgr, err := NewPermitManager(writer)
	if err != nil {
		t.Fatalf("NewPermitManager: %v", err)
	}
	evaluation := newAllowedEvaluation(now)
	permit, err := mgr.CommitClear(evaluation, "CA-01", "op-1", nil, now)
	if err != nil {
		t.Fatalf("CommitClear: %v", err)
	}
	if permit.State != model.PermitClear {
		t.Fatalf("permit must be clear on success, got %q", permit.State)
	}
	if permit.ProofRevision == "" {
		t.Fatalf("clear permit must carry a proof revision")
	}
	if permit.ProofRevision != writer.written.Revision {
		t.Fatalf("permit proof revision %q must match persisted proof %q", permit.ProofRevision, writer.written.Revision)
	}
}

// recordingWriter captures the proof and never fails.
type recordingWriter struct {
	written journal.PressureProof
}

func (r *recordingWriter) SavePressureProof(proof journal.PressureProof) error {
	r.written = proof
	return nil
}
