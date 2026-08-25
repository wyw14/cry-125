package envelope_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/api"
	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/service"
)

type failingProofWriter struct{}

func (failingProofWriter) SavePressureProof(journal.PressureProof) error {
	return fmt.Errorf("no space left on device")
}

func TestEnvelopePermitWaitsForDurablePressureProof(t *testing.T) {
	now := time.Now().UTC().Add(-time.Hour)
	app, err := service.NewApp(t.TempDir(), now, service.WithProofWriter(failingProofWriter{}))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.Router(app))
	defer server.Close()
	payload, err := json.Marshal(map[string]any{"cavern_id": app.Caverns()[0].ID, "mode": model.ModeDischarge})
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(server.URL+"/api/sessions", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusCreated {
		t.Fatal("discharge started without a durable pressure proof")
	}
	permits := app.Permits()
	if len(permits) != 1 {
		t.Fatalf("expected one held permit, got %d", len(permits))
	}
	if permits[0].State != model.PermitHold || permits[0].ProofRevision != "" {
		t.Fatalf("unexpected permit after persistence failure: %+v", permits[0])
	}
}
