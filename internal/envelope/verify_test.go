package envelope_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/api"
	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/sensor"
	"github.com/wyw14/cry-125/internal/service"
)

func TestPressureQuorumCountsIndependentPhysicalSources(t *testing.T) {
	now := time.Now().UTC().Add(-time.Hour)
	app, err := service.NewApp(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.Router(app))
	defer server.Close()
	cavernID := app.Caverns()[0].ID
	raw := model.NewObservation("p1-raw", "physical-p1", cavernID, model.MetricPressure, 80, now)
	compensator, err := sensor.NewCompensator(20, 0.0004)
	if err != nil {
		t.Fatal(err)
	}
	derived, err := compensator.Pressure(raw, 26, now.Add(time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	biased := model.NewObservation("p3-wellhead", "physical-p3", cavernID, model.MetricPressure, 240, now)
	payload, err := json.Marshal(map[string]any{"observations": []model.Observation{raw, derived, biased}})
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(server.URL+"/api/envelopes/quorum", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("quorum status %d", response.StatusCode)
	}
	var quorum model.PressureQuorum
	if err := json.NewDecoder(response.Body).Decode(&quorum); err != nil {
		t.Fatal(err)
	}
	if quorum.Satisfied || quorum.Healthy != 1 {
		t.Fatalf("derived observation increased independent votes: %+v", quorum)
	}
}
