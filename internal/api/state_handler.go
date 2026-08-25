package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/wyw14/cry-125/internal/service"
	"github.com/wyw14/cry-125/internal/vent"
)

type stateHandler struct {
	app *service.App
}

func newStateHandler(app *service.App) *stateHandler {
	return &stateHandler{app: app}
}

func (h *stateHandler) health(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, h.app.Health())
}

func (h *stateHandler) caverns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"caverns": h.app.Caverns()})
}

func (h *stateHandler) wellheads(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, h.app.Wellhead())
}

func (h *stateHandler) manifolds(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"leases": h.app.Routes(time.Now().UTC()), "routes": h.app.RouteStates()})
}

func (h *stateHandler) envelopes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permits": h.app.Permits(), "evidence_root": h.app.EvidenceRoot()})
}

type ventRequest struct {
	CavernID  string `json:"cavern_id"`
	TimeoutMS int    `json:"timeout_ms"`
	Failure   string `json:"failure,omitempty"`
}

func (h *stateHandler) vents(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"vents": h.app.Vents()})
	case http.MethodPost:
		var request ventRequest
		if err := decodeJSON(r, &request); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if request.CavernID == "" {
			writeError(w, http.StatusBadRequest, fmt.Errorf("cavern_id is required"))
			return
		}
		timeout := time.Duration(request.TimeoutMS) * time.Millisecond
		if timeout <= 0 {
			timeout = 2 * time.Second
		}
		if request.Failure != "" {
			h.app.ConfigureVentFailure("vent-a", vent.DriveResult{Status: vent.DrivePending, Position: "closed", ErrorText: request.Failure})
		}
		result, err := h.app.TriggerVent(r.Context(), request.CavernID, timeout, time.Now().UTC())
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]any{"result": result, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, result)
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (h *stateHandler) dryers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"beds": h.app.DryerBeds()})
}
