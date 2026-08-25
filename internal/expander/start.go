package expander

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type Starter struct {
	loader *Loader
}

func NewStarter(loader *Loader) (*Starter, error) {
	if loader == nil {
		return nil, fmt.Errorf("expander loader is required")
	}
	return &Starter{loader: loader}, nil
}

func (s *Starter) Start(session model.OperationSession, permit model.EnvelopePermit, megawatts float64, now time.Time) error {
	if session.Mode != model.ModeDischarge || session.State != model.SessionRunning {
		return fmt.Errorf("expander requires a running discharge session")
	}
	if permit.State != model.PermitClear || permit.OperationID != session.ID || permit.ProofRevision == "" {
		return fmt.Errorf("expander has no durable envelope permit")
	}
	if megawatts <= 0 {
		return fmt.Errorf("expander load must be positive")
	}
	return s.loader.Apply(LoadCommand{OperationID: session.ID, Generation: session.Generation, Megawatts: megawatts, IssuedAt: now.UTC()})
}

func (s *Starter) Reduce(session model.OperationSession, megawatts float64, now time.Time) error {
	if megawatts < 0 {
		return fmt.Errorf("expander load cannot be negative")
	}
	return s.loader.Apply(LoadCommand{OperationID: session.ID, Generation: session.Generation, Megawatts: megawatts, IssuedAt: now.UTC()})
}

func (s *Starter) Stop(session model.OperationSession, now time.Time) error {
	return s.loader.Stop(session.ID, session.Generation, now)
}
