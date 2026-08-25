package model

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Identity struct {
	ID        string    `json:"id"`
	Revision  string    `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func NewIdentity(now time.Time) Identity {
	return Identity{
		ID:        uuid.NewString(),
		Revision:  uuid.NewString(),
		CreatedAt: now.UTC(),
		UpdatedAt: now.UTC(),
	}
}

func (i Identity) Next(now time.Time) Identity {
	i.Revision = uuid.NewString()
	i.UpdatedAt = now.UTC()
	return i
}

func (i Identity) Validate() error {
	if _, err := uuid.Parse(i.ID); err != nil {
		return fmt.Errorf("invalid identity id: %w", err)
	}
	if _, err := uuid.Parse(i.Revision); err != nil {
		return fmt.Errorf("invalid revision id: %w", err)
	}
	if i.CreatedAt.IsZero() || i.UpdatedAt.IsZero() {
		return fmt.Errorf("identity timestamps are required")
	}
	if i.UpdatedAt.Before(i.CreatedAt) {
		return fmt.Errorf("identity update precedes creation")
	}
	return nil
}

type EventIdentity struct {
	EventID     string    `json:"event_id"`
	OperationID string    `json:"operation_id"`
	Generation  uint64    `json:"generation"`
	OccurredAt  time.Time `json:"occurred_at"`
}

func NewEventIdentity(operationID string, generation uint64, now time.Time) EventIdentity {
	return EventIdentity{
		EventID:     uuid.NewString(),
		OperationID: operationID,
		Generation:  generation,
		OccurredAt:  now.UTC(),
	}
}

func (e EventIdentity) Validate() error {
	if _, err := uuid.Parse(e.EventID); err != nil {
		return fmt.Errorf("invalid event id: %w", err)
	}
	if e.OperationID == "" {
		return fmt.Errorf("operation id is required")
	}
	if e.Generation == 0 {
		return fmt.Errorf("generation must be positive")
	}
	if e.OccurredAt.IsZero() {
		return fmt.Errorf("event time is required")
	}
	return nil
}
