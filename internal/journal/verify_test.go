package journal_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/wyw14/cry-125/internal/expander"
	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/model"
)

func TestRecoveryLoadsManifoldFencingBeforeExpanderControllers(t *testing.T) {
	planner := journal.NewRecoveryPlanner()
	order := []string{}
	steps := []journal.RecoveryStep{
		{Stage: journal.RecoveryController, Name: "expander", Run: func(context.Context) error { order = append(order, "expander"); return nil }},
		{Stage: journal.RecoveryCavern, Name: "cavern", Run: func(context.Context) error { order = append(order, "cavern"); return nil }},
		{Stage: journal.RecoveryManifold, Name: "manifold", Run: func(context.Context) error { order = append(order, "manifold"); return nil }},
		{Stage: journal.RecoveryJournal, Name: "journal", Run: func(context.Context) error { order = append(order, "journal"); return nil }},
	}
	for _, step := range steps {
		if err := planner.Register(step); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := planner.Recover(context.Background()); err != nil {
		t.Fatal(err)
	}
	expected := []string{"journal", "manifold", "cavern", "expander"}
	if !reflect.DeepEqual(order, expected) {
		t.Fatalf("unsafe recovery order: %v", order)
	}
	loader := expander.NewLoader()
	controller, err := expander.NewRecoveryController(loader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 25, 9, 20, 0, 0, time.UTC)
	session := model.NewOperationSession("cavern-2", model.ModeDischarge, 7, now)
	session.State = model.SessionRunning
	permit := model.NewHoldPermit("cavern-2", session.ID, uuid.NewString(), "", now)
	permit, err = permit.Clear(uuid.NewString(), now)
	if err != nil {
		t.Fatal(err)
	}
	err = controller.Restore(context.Background(), []model.OperationSession{session}, map[string]model.EnvelopePermit{"cavern-2": permit}, now)
	if err == nil {
		t.Fatal("expander controller started before route fencing was restored")
	}
}
