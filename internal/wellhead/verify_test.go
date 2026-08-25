package wellhead_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/api"
	"github.com/wyw14/cry-125/internal/service"
)

func TestFlowReversalRequiresOneContinuousZeroDwell(t *testing.T) {
	now := time.Now().UTC().Add(-time.Hour)
	app, err := service.NewApp(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.Router(app))
	defer server.Close()
	operationID := "reversal-operation"
	begin := reversalPost(t, server.URL+"/api/wellheads/reversal", map[string]any{"action": "begin", "operation_id": operationID, "observed_at": now})
	if begin.status != http.StatusCreated {
		t.Fatalf("begin status %d: %s", begin.status, begin.raw)
	}
	sequence := []struct {
		flow   float64
		offset time.Duration
	}{
		{flow: 0.1, offset: 20 * time.Second},
		{flow: 0.5, offset: 21 * time.Second},
		{flow: -0.1, offset: 40 * time.Second},
		{flow: -0.5, offset: 41 * time.Second},
		{flow: 0.1, offset: 61 * time.Second},
	}
	var final reversalResult
	for _, item := range sequence {
		final = reversalPost(t, server.URL+"/api/wellheads/reversal", map[string]any{"action": "observe", "operation_id": operationID, "flow": item.flow, "observed_at": now.Add(item.offset)})
		if final.status != http.StatusOK {
			t.Fatalf("observe status %d: %s", final.status, final.raw)
		}
	}
	var body struct {
		Ready bool `json:"ready"`
	}
	if err := json.Unmarshal(final.raw, &body); err != nil {
		t.Fatal(err)
	}
	if body.Ready {
		t.Fatalf("discontinuous zero-flow segments completed reversal dwell: %s", final.raw)
	}
}

type reversalResult struct {
	status int
	raw    []byte
}

func reversalPost(t *testing.T, url string, payload any) reversalResult {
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
	return reversalResult{status: response.StatusCode, raw: raw}
}
