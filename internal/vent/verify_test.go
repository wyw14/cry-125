package vent_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/api"
	"github.com/wyw14/cry-125/internal/service"
	"github.com/wyw14/cry-125/internal/vent"
)

func TestVentValveTimeoutPreventsPressureRelievedState(t *testing.T) {
	now := time.Now().UTC().Add(-time.Hour)
	app, err := service.NewApp(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.Router(app))
	defer server.Close()
	payload, err := json.Marshal(map[string]any{"cavern_id": app.Caverns()[0].ID, "timeout_ms": 50, "failure": "position confirm timeout"})
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(server.URL+"/api/vents", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body struct {
		Result vent.SafingResult `json:"result"`
		Error  string            `json:"error"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusConflict {
		t.Fatalf("timeout status %d: %+v", response.StatusCode, body)
	}
	if body.Result.State == vent.SafingRelieved {
		t.Fatalf("timeout was reported as pressure relieved: %+v", body.Result)
	}
	if len(body.Result.Steps) == 0 || body.Result.Steps[0].Position != "closed" {
		t.Fatalf("missing closed valve evidence: %+v", body.Result)
	}
}
