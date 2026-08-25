package model

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type OperationMode string

const (
	ModeCharge    OperationMode = "charge"
	ModeDischarge OperationMode = "discharge"
)

type SessionState string

const (
	SessionPreparing SessionState = "preparing"
	SessionRunning   SessionState = "running"
	SessionSettling  SessionState = "settling"
	SessionCancelled SessionState = "cancelled"
	SessionCompleted SessionState = "completed"
	SessionEmergency SessionState = "emergency"
)

type OperationSession struct {
	Identity
	CavernID         string        `json:"cavern_id"`
	Mode             OperationMode `json:"mode"`
	State            SessionState  `json:"state"`
	Generation       uint64        `json:"generation"`
	RouteID          string        `json:"route_id,omitempty"`
	FencingToken     uint64        `json:"fencing_token,omitempty"`
	EnvelopeRevision string        `json:"envelope_revision,omitempty"`
	Failure          string        `json:"failure,omitempty"`
}

func NewOperationSession(cavernID string, mode OperationMode, generation uint64, now time.Time) OperationSession {
	return OperationSession{
		Identity:   NewIdentity(now),
		CavernID:   cavernID,
		Mode:       mode,
		State:      SessionPreparing,
		Generation: generation,
	}
}

func (s OperationSession) Validate() error {
	if err := s.Identity.Validate(); err != nil {
		return err
	}
	if s.CavernID == "" {
		return fmt.Errorf("cavern id is required")
	}
	if s.Mode != ModeCharge && s.Mode != ModeDischarge {
		return fmt.Errorf("unsupported operation mode %q", s.Mode)
	}
	if s.Generation == 0 {
		return fmt.Errorf("operation generation must be positive")
	}
	if !validSessionState(s.State) {
		return fmt.Errorf("unsupported session state %q", s.State)
	}
	return nil
}

func (s OperationSession) WithRoute(routeID string, fence uint64, now time.Time) (OperationSession, error) {
	if s.State != SessionPreparing {
		return s, fmt.Errorf("route can only be attached while preparing")
	}
	if routeID == "" || fence == 0 {
		return s, fmt.Errorf("route and fencing token are required")
	}
	s.RouteID = routeID
	s.FencingToken = fence
	s.Identity = s.Identity.Next(now)
	return s, nil
}

func (s OperationSession) Start(envelopeRevision string, now time.Time) (OperationSession, error) {
	if s.State != SessionPreparing {
		return s, fmt.Errorf("session is not preparing")
	}
	if s.RouteID == "" || s.FencingToken == 0 {
		return s, fmt.Errorf("session has no committed route")
	}
	if _, err := uuid.Parse(envelopeRevision); err != nil {
		return s, fmt.Errorf("invalid envelope revision: %w", err)
	}
	s.State = SessionRunning
	s.EnvelopeRevision = envelopeRevision
	s.Identity = s.Identity.Next(now)
	return s, nil
}

func (s OperationSession) Cancel(reason string, now time.Time) OperationSession {
	s.State = SessionCancelled
	s.Failure = reason
	s.Identity = s.Identity.Next(now)
	return s
}

func validSessionState(state SessionState) bool {
	switch state {
	case SessionPreparing, SessionRunning, SessionSettling, SessionCancelled, SessionCompleted, SessionEmergency:
		return true
	default:
		return false
	}
}
