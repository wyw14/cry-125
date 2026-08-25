package wellhead_test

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

func TestAlignmentRetryRequiresCurrentValveFeedbackSet(t *testing.T) {
	now := time.Now().UTC().Add(-time.Hour)
	app, err := service.NewApp(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.Router(app))
	defer server.Close()
	required := map[string]model.ValvePosition{"main-valve": model.ValveOpen, "check-valve": model.ValveOpen}
	first := alignmentPost(t, server.URL+"/api/wellheads/alignments", map[string]any{"operation_id": "alignment-op", "generation": 1, "timeout_ms": 1000, "required": required})
	second := alignmentPost(t, server.URL+"/api/wellheads/alignments", map[string]any{"operation_id": "alignment-op", "generation": 2, "timeout_ms": 1000, "required": required})
	var firstBody, secondBody struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(first.raw, &firstBody); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(second.raw, &secondBody); err != nil {
		t.Fatal(err)
	}
	stale := alignmentPost(t, server.URL+"/api/wellheads/feedback", map[string]any{"operation_id": "alignment-op", "token": firstBody.Token, "valve_id": "main-valve", "position": model.ValveOpen, "observed_at": now.Add(time.Millisecond)})
	if stale.status != http.StatusConflict {
		t.Fatalf("stale feedback status %d: %s", stale.status, stale.raw)
	}
	currentCheck := alignmentPost(t, server.URL+"/api/wellheads/feedback", map[string]any{"operation_id": "alignment-op", "token": secondBody.Token, "valve_id": "check-valve", "position": model.ValveOpen, "observed_at": now.Add(2 * time.Millisecond)})
	var waiting struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(currentCheck.raw, &waiting); err != nil {
		t.Fatal(err)
	}
	if waiting.State != "waiting" {
		t.Fatalf("retry completed with stale feedback: %s", currentCheck.raw)
	}
	currentMain := alignmentPost(t, server.URL+"/api/wellheads/feedback", map[string]any{"operation_id": "alignment-op", "token": secondBody.Token, "valve_id": "main-valve", "position": model.ValveOpen, "observed_at": now.Add(3 * time.Millisecond)})
	var complete struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal(currentMain.raw, &complete); err != nil {
		t.Fatal(err)
	}
	if complete.State != "complete" {
		t.Fatalf("current feedback set did not complete: %s", currentMain.raw)
	}
}

type alignmentResult struct {
	status int
	raw    []byte
}

func alignmentPost(t *testing.T, url string, payload any) alignmentResult {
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
	return alignmentResult{status: response.StatusCode, raw: raw}
}
