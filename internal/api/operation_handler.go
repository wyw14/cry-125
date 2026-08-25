package api

import (
	"fmt"
	"net/http"
	"time"

	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/service"
)

type operationHandler struct {
	app *service.App
}

func newOperationHandler(app *service.App) *operationHandler {
	return &operationHandler{app: app}
}

type dryerSwitchRequest struct {
	SessionID  string `json:"session_id"`
	SpentBed   string `json:"spent_bed"`
	StandbyBed string `json:"standby_bed"`
}

func (h *operationHandler) dryerSwitch(w http.ResponseWriter, r *http.Request) {
	var request dryerSwitchRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := h.app.SwitchDryer(r.Context(), request.SessionID, request.SpentBed, request.StandbyBed, time.Now().UTC()); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"history": h.app.DryerSwitchHistory(), "beds": h.app.DryerBeds()})
}

type alignmentRequest struct {
	OperationID string                         `json:"operation_id"`
	Generation  uint64                         `json:"generation"`
	TimeoutMS   int                            `json:"timeout_ms"`
	Required    map[string]model.ValvePosition `json:"required"`
}

func (h *operationHandler) beginAlignment(w http.ResponseWriter, r *http.Request) {
	var request alignmentRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	timeout := time.Duration(request.TimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = time.Second
	}
	alignment, err := h.app.BeginAlignment(request.OperationID, request.Generation, request.Required, timeout, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, alignment)
}

type feedbackRequest struct {
	OperationID string              `json:"operation_id"`
	Token       string              `json:"token"`
	ValveID     string              `json:"valve_id"`
	Position    model.ValvePosition `json:"position"`
	ObservedAt  time.Time           `json:"observed_at"`
}

func (h *operationHandler) feedback(w http.ResponseWriter, r *http.Request) {
	var request feedbackRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := request.ObservedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	feedback := model.NewValveFeedback(request.Token, request.ValveID, request.Position, now)
	alignment, err := h.app.AcceptAlignmentFeedback(request.OperationID, feedback, now)
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"alignment": alignment, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, alignment)
}

type soakRequest struct {
	Action      string             `json:"action"`
	CavernID    string             `json:"cavern_id"`
	OperationID string             `json:"operation_id"`
	Generation  uint64             `json:"generation"`
	RequiredMS  int                `json:"required_ms"`
	MaxGapMS    int                `json:"max_gap_ms"`
	StableBand  float64            `json:"stable_band"`
	Observation *model.Observation `json:"observation,omitempty"`
}

func (h *operationHandler) soak(w http.ResponseWriter, r *http.Request) {
	var request soakRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if request.Action == "begin" {
		err := h.app.BeginSoak(request.CavernID, request.OperationID, request.Generation, time.Duration(request.RequiredMS)*time.Millisecond, time.Duration(request.MaxGapMS)*time.Millisecond, request.StableBand)
		if err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"operation_id": request.OperationID, "state": "tracking"})
		return
	}
	if request.Action == "observe" && request.Observation != nil {
		ready, accumulated, err := h.app.ObserveSoak(*request.Observation)
		if err != nil {
			writeError(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ready": ready, "accumulated_ns": accumulated.Nanoseconds()})
		return
	}
	writeError(w, http.StatusBadRequest, fmt.Errorf("unsupported soak action"))
}

type quorumRequest struct {
	Observations []model.Observation `json:"observations"`
}

func (h *operationHandler) quorum(w http.ResponseWriter, r *http.Request) {
	var request quorumRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	quorum, err := h.app.PressureQuorum(request.Observations)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, quorum)
}

type reversalRequest struct {
	Action      string    `json:"action"`
	OperationID string    `json:"operation_id"`
	Flow        float64   `json:"flow"`
	ObservedAt  time.Time `json:"observed_at"`
}

func (h *operationHandler) reversal(w http.ResponseWriter, r *http.Request) {
	var request reversalRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := request.ObservedAt
	if now.IsZero() {
		now = time.Now().UTC()
	}
	if request.Action == "begin" {
		if err := h.app.BeginReversal(request.OperationID, now); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"operation_id": request.OperationID, "ready": false})
		return
	}
	if request.Action == "observe" {
		result, err := h.app.ObserveReversal(request.OperationID, request.Flow, now)
		if err != nil {
			writeError(w, http.StatusConflict, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}
	writeError(w, http.StatusBadRequest, fmt.Errorf("unsupported reversal action"))
}
