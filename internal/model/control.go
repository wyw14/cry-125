package model

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type RouteDirection string

const (
	RouteIn  RouteDirection = "in"
	RouteOut RouteDirection = "out"
)

type RouteLease struct {
	Identity
	RouteID      string         `json:"route_id"`
	OwnerID      string         `json:"owner_id"`
	CavernID     string         `json:"cavern_id"`
	Direction    RouteDirection `json:"direction"`
	FencingToken uint64         `json:"fencing_token"`
	ExpiresAt    time.Time      `json:"expires_at"`
}

func NewRouteLease(routeID, ownerID, cavernID string, direction RouteDirection, fence uint64, now time.Time, ttl time.Duration) RouteLease {
	return RouteLease{
		Identity:     NewIdentity(now),
		RouteID:      routeID,
		OwnerID:      ownerID,
		CavernID:     cavernID,
		Direction:    direction,
		FencingToken: fence,
		ExpiresAt:    now.Add(ttl).UTC(),
	}
}

func (l RouteLease) Active(now time.Time) bool {
	return l.OwnerID != "" && l.FencingToken > 0 && now.Before(l.ExpiresAt)
}

func (l RouteLease) Validate() error {
	if err := l.Identity.Validate(); err != nil {
		return err
	}
	if l.RouteID == "" || l.OwnerID == "" || l.CavernID == "" {
		return fmt.Errorf("route, owner and cavern are required")
	}
	if l.Direction != RouteIn && l.Direction != RouteOut {
		return fmt.Errorf("unsupported route direction")
	}
	if l.FencingToken == 0 || l.ExpiresAt.IsZero() {
		return fmt.Errorf("route fencing and expiry are required")
	}
	return nil
}

type ValvePosition string

const (
	ValveClosed ValvePosition = "closed"
	ValveOpen   ValvePosition = "open"
)

type ValveCommand struct {
	CommandID      string        `json:"command_id"`
	OperationID    string        `json:"operation_id"`
	Generation     uint64        `json:"generation"`
	AlignmentToken string        `json:"alignment_token"`
	ValveID        string        `json:"valve_id"`
	Position       ValvePosition `json:"position"`
	FencingToken   uint64        `json:"fencing_token"`
	IssuedAt       time.Time     `json:"issued_at"`
}

func NewValveCommand(operationID string, generation uint64, alignmentToken, valveID string, position ValvePosition, fence uint64, now time.Time) ValveCommand {
	return ValveCommand{
		CommandID:      uuid.NewString(),
		OperationID:    operationID,
		Generation:     generation,
		AlignmentToken: alignmentToken,
		ValveID:        valveID,
		Position:       position,
		FencingToken:   fence,
		IssuedAt:       now.UTC(),
	}
}

type ValveFeedback struct {
	FeedbackID     string        `json:"feedback_id"`
	AlignmentToken string        `json:"alignment_token"`
	ValveID        string        `json:"valve_id"`
	Position       ValvePosition `json:"position"`
	ObservedAt     time.Time     `json:"observed_at"`
}

func NewValveFeedback(token, valveID string, position ValvePosition, now time.Time) ValveFeedback {
	return ValveFeedback{
		FeedbackID:     uuid.NewString(),
		AlignmentToken: token,
		ValveID:        valveID,
		Position:       position,
		ObservedAt:     now.UTC(),
	}
}

type PermitState string

const (
	PermitHold  PermitState = "hold"
	PermitClear PermitState = "clear"
)

type EnvelopePermit struct {
	Identity
	CavernID       string      `json:"cavern_id"`
	OperationID    string      `json:"operation_id"`
	State          PermitState `json:"state"`
	ProofRevision  string      `json:"proof_revision,omitempty"`
	PolicyRevision string      `json:"policy_revision"`
	Reason         string      `json:"reason,omitempty"`
}

func NewHoldPermit(cavernID, operationID, policyRevision, reason string, now time.Time) EnvelopePermit {
	return EnvelopePermit{
		Identity:       NewIdentity(now),
		CavernID:       cavernID,
		OperationID:    operationID,
		State:          PermitHold,
		PolicyRevision: policyRevision,
		Reason:         reason,
	}
}

func (p EnvelopePermit) Clear(proofRevision string, now time.Time) (EnvelopePermit, error) {
	if _, err := uuid.Parse(proofRevision); err != nil {
		return p, fmt.Errorf("invalid proof revision: %w", err)
	}
	p.State = PermitClear
	p.ProofRevision = proofRevision
	p.Reason = ""
	p.Identity = p.Identity.Next(now)
	return p, nil
}
