package dryer_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/api"
	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/service"
)

func TestBreakthroughSwitchIsolatesSpentBedBeforeStandbyConnects(t *testing.T) {
	now := time.Now().UTC().Add(-time.Hour)
	app, err := service.NewApp(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.Router(app))
	defer server.Close()
	caverns := app.Caverns()
	start := postJSON(t, server.URL+"/api/sessions", map[string]any{"cavern_id": caverns[0].ID, "mode": model.ModeDischarge})
	if start.status != http.StatusCreated {
		t.Fatalf("start status %d: %s", start.status, start.raw)
	}
	var session model.OperationSession
	if err := json.Unmarshal(start.raw, &session); err != nil {
		t.Fatal(err)
	}
	switchResult := postJSON(t, server.URL+"/api/dryers/switch", map[string]any{"session_id": session.ID, "spent_bed": "bed-a", "standby_bed": "bed-b"})
	if switchResult.status != http.StatusOK {
		t.Fatalf("switch status %d: %s", switchResult.status, switchResult.raw)
	}
	var body struct {
		History []struct {
			Action string `json:"action"`
		} `json:"history"`
	}
	if err := json.Unmarshal(switchResult.raw, &body); err != nil {
		t.Fatal(err)
	}
	isolate := -1
	connect := -1
	for index, step := range body.History {
		if step.Action == "isolate_outlet" {
			isolate = index
		}
		if step.Action == "connect_standby" {
			connect = index
		}
	}
	if isolate < 0 || connect < 0 || isolate >= connect {
		t.Fatalf("unsafe dryer switch history: %+v", body.History)
	}
}

type httpResult struct {
	status int
	raw    []byte
}

func postJSON(t *testing.T, url string, payload any) httpResult {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var raw json.RawMessage
	if err := json.NewDecoder(response.Body).Decode(&raw); err != nil {
		t.Fatal(err)
	}
	return httpResult{status: response.StatusCode, raw: raw}
}
