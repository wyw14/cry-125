package cavern

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/site"
)

type StateStore struct {
	mu       sync.RWMutex
	registry *site.Registry
	sessions map[string]model.OperationSession
}

func NewStateStore(registry *site.Registry) (*StateStore, error) {
	if registry == nil {
		return nil, fmt.Errorf("site registry is required")
	}
	return &StateStore{registry: registry, sessions: map[string]model.OperationSession{}}, nil
}

func (s *StateStore) Cavern(id string) (model.Cavern, bool) {
	return s.registry.Cavern(id)
}

func (s *StateStore) Caverns() []model.Cavern {
	return s.registry.Caverns()
}

func (s *StateStore) PutCavern(cavern model.Cavern) error {
	return s.registry.UpdateCavern(cavern)
}

func (s *StateStore) PutSession(session model.OperationSession) error {
	if err := session.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if current, ok := s.sessions[session.ID]; ok && session.UpdatedAt.Before(current.UpdatedAt) {
		return fmt.Errorf("session update is older than current state")
	}
	s.sessions[session.ID] = session
	return nil
}

func (s *StateStore) Session(id string) (model.OperationSession, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, ok := s.sessions[id]
	return session, ok
}

func (s *StateStore) Sessions() []model.OperationSession {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.OperationSession, 0, len(s.sessions))
	for _, session := range s.sessions {
		items = append(items, session)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.Before(items[j].CreatedAt) })
	return items
}

func (s *StateStore) ApplyThermal(cavernID string, thermal model.ThermalState, now time.Time) (model.Cavern, error) {
	cavern, ok := s.registry.Cavern(cavernID)
	if !ok {
		return model.Cavern{}, fmt.Errorf("cavern %s does not exist", cavernID)
	}
	updated, err := cavern.UpdateThermal(thermal, now)
	if err != nil {
		return model.Cavern{}, err
	}
	if err := s.registry.UpdateCavern(updated); err != nil {
		return model.Cavern{}, err
	}
	return updated, nil
}
