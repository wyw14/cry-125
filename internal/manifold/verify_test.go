package manifold_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/api"
	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/service"
)

func TestConcurrentCavernSessionsKeepManifoldRouteExclusive(t *testing.T) {
	now := time.Now().UTC().Add(-time.Hour)
	app, err := service.NewApp(t.TempDir(), now)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(api.Router(app))
	defer server.Close()
	caverns := app.Caverns()
	if len(caverns) < 2 {
		t.Fatalf("need two caverns, got %d", len(caverns))
	}
	type result struct {
		status int
		body   map[string]any
		err    error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	for index, mode := range []model.OperationMode{model.ModeCharge, model.ModeDischarge} {
		go func(cavernID string, mode model.OperationMode) {
			ready.Done()
			<-start
			payload, _ := json.Marshal(map[string]any{"cavern_id": cavernID, "mode": mode})
			response, err := http.Post(server.URL+"/api/sessions", "application/json", bytes.NewReader(payload))
			if err != nil {
				results <- result{err: err}
				return
			}
			defer response.Body.Close()
			var body map[string]any
			err = json.NewDecoder(response.Body).Decode(&body)
			results <- result{status: response.StatusCode, body: body, err: err}
		}(caverns[index].ID, mode)
	}
	ready.Wait()
	close(start)
	started := 0
	for index := 0; index < 2; index++ {
		result := <-results
		if result.err != nil {
			t.Fatal(result.err)
		}
		t.Logf("response %d status=%d body=%v", index+1, result.status, result.body)
		if result.status == http.StatusCreated {
			started++
		}
	}
	if started != 1 {
		t.Fatalf("expected one started operation, got %d", started)
	}
	leases := app.Routes(time.Now().UTC())
	mainOwners := 0
	for _, lease := range leases {
		if lease.RouteID == "main-header" {
			mainOwners++
		}
	}
	if mainOwners != 1 {
		t.Fatalf("expected one main-header owner, got %d", mainOwners)
	}
}
