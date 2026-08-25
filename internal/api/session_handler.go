package api

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/service"
)

type sessionHandler struct {
	app *service.App
}

type startSessionRequest struct {
	CavernID string              `json:"cavern_id"`
	Mode     model.OperationMode `json:"mode"`
}

type cancelSessionRequest struct {
	Reason string `json:"reason"`
}

func newSessionHandler(app *service.App) *sessionHandler {
	return &sessionHandler{app: app}
}

func (h *sessionHandler) collection(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"sessions": h.app.Sessions()})
	case http.MethodPost:
		h.start(w, r)
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (h *sessionHandler) start(w http.ResponseWriter, r *http.Request) {
	var request startSessionRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if request.CavernID == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("cavern_id is required"))
		return
	}
	if request.Mode != model.ModeCharge && request.Mode != model.ModeDischarge {
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode must be charge or discharge"))
		return
	}
	session, err := h.app.StartSession(r.Context(), request.CavernID, request.Mode, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusCreated, session)
}

func (h *sessionHandler) cancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	var request cancelSessionRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	reason := strings.TrimSpace(request.Reason)
	if reason == "" {
		reason = "operator request"
	}
	session, err := h.app.CancelSession(r.Context(), chi.URLParam(r, "sessionID"), reason, time.Now().UTC())
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, session)
}
