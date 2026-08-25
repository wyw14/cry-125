package cavern

import (
	"fmt"

	"github.com/wyw14/cry-125/internal/model"
)

type RecoveryBundle struct {
	Caverns          []model.Cavern           `json:"caverns"`
	Sessions         []model.OperationSession `json:"sessions"`
	ManifoldResolved bool                     `json:"manifold_resolved"`
}

func (s *StateStore) Restore(bundle RecoveryBundle) error {
	if !bundle.ManifoldResolved {
		return fmt.Errorf("manifold ownership and fencing must be restored first")
	}
	for _, cavern := range bundle.Caverns {
		if err := cavern.Validate(); err != nil {
			return err
		}
		if _, ok := s.registry.Cavern(cavern.ID); !ok {
			return fmt.Errorf("recovered cavern %s is not registered", cavern.ID)
		}
	}
	for _, session := range bundle.Sessions {
		if err := session.Validate(); err != nil {
			return err
		}
		if session.State == model.SessionRunning && (session.RouteID == "" || session.FencingToken == 0) {
			return fmt.Errorf("running recovered session lacks route fencing")
		}
	}
	for _, cavern := range bundle.Caverns {
		if err := s.registry.UpdateCavern(cavern); err != nil {
			return err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, session := range bundle.Sessions {
		s.sessions[session.ID] = session
	}
	return nil
}

func (s *StateStore) RecoveryBundle(manifoldResolved bool) RecoveryBundle {
	return RecoveryBundle{
		Caverns: s.Caverns(), Sessions: s.Sessions(), ManifoldResolved: manifoldResolved,
	}
}
