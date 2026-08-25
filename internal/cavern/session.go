package cavern

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/compressor"
	"github.com/wyw14/cry-125/internal/expander"
	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/manifold"
	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/site"
	"github.com/wyw14/cry-125/internal/wellhead"
)

type SessionManager struct {
	mu          sync.Mutex
	store       *StateStore
	generations *site.GenerationBook
	leases      *manifold.LeaseManager
	routes      *manifold.RoutePlanner
	wellhead    *wellhead.Isolator
	charger     *compressor.Charger
	expander    *expander.Starter
	journal     *journal.Store
	leaseByOp   map[string]model.RouteLease
}

func NewSessionManager(store *StateStore, generations *site.GenerationBook, leases *manifold.LeaseManager, routes *manifold.RoutePlanner, isolator *wellhead.Isolator, charger *compressor.Charger, expanderStarter *expander.Starter, eventStore *journal.Store) (*SessionManager, error) {
	if store == nil || generations == nil || leases == nil || routes == nil || isolator == nil || charger == nil || expanderStarter == nil || eventStore == nil {
		return nil, fmt.Errorf("session manager dependencies are required")
	}
	return &SessionManager{
		store: store, generations: generations, leases: leases, routes: routes,
		wellhead: isolator, charger: charger, expander: expanderStarter, journal: eventStore,
		leaseByOp: map[string]model.RouteLease{},
	}, nil
}

func (m *SessionManager) Prepare(cavernID string, mode model.OperationMode, now time.Time) (model.OperationSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cavern, ok := m.store.Cavern(cavernID)
	if !ok {
		return model.OperationSession{}, fmt.Errorf("cavern %s does not exist", cavernID)
	}
	generation, err := m.generations.Next(cavernID)
	if err != nil {
		return model.OperationSession{}, err
	}
	session := model.NewOperationSession(cavernID, mode, generation, now)
	prepared, err := cavern.Begin(session.ID, mode, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	if err := m.store.PutCavern(prepared); err != nil {
		return model.OperationSession{}, err
	}
	if err := m.store.PutSession(session); err != nil {
		return model.OperationSession{}, err
	}
	if _, err := m.journal.Append(session.ID, session.Generation, "session.prepared", session, now); err != nil {
		return model.OperationSession{}, err
	}
	return session, nil
}

func (m *SessionManager) Activate(ctx context.Context, sessionID, routeID string, permit model.EnvelopePermit, now time.Time) (model.OperationSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.store.Session(sessionID)
	if !ok {
		return model.OperationSession{}, fmt.Errorf("session %s does not exist", sessionID)
	}
	if permit.State != model.PermitClear || permit.OperationID != session.ID || permit.ProofRevision == "" {
		return model.OperationSession{}, fmt.Errorf("session has no matching durable permit")
	}
	direction := model.RouteIn
	if session.Mode == model.ModeDischarge {
		direction = model.RouteOut
	}
	lease, err := m.leases.Acquire(routeID, session.ID, session.CavernID, direction, 5*time.Minute, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	alignment, err := m.wellhead.AlignOpen(ctx, session.ID, session.Generation, lease.FencingToken, 2*time.Second, now)
	if err != nil {
		m.leases.Release(lease.ID, session.ID)
		return model.OperationSession{}, err
	}
	if _, err := m.routes.BeginAlignment(lease, alignment.Token, now); err != nil {
		m.leases.Release(lease.ID, session.ID)
		return model.OperationSession{}, err
	}
	if _, err := m.routes.MarkOpen(routeID, alignment.Token, lease.FencingToken, now); err != nil {
		m.leases.Release(lease.ID, session.ID)
		return model.OperationSession{}, err
	}
	withRoute, err := session.WithRoute(routeID, lease.FencingToken, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	running, err := withRoute.Start(permit.Revision, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	cavernState, _ := m.store.Cavern(session.CavernID)
	activeCavern, err := cavernState.Activate(session.Mode, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	if err := m.store.PutCavern(activeCavern); err != nil {
		return model.OperationSession{}, err
	}
	if err := m.store.PutSession(running); err != nil {
		return model.OperationSession{}, err
	}
	m.leaseByOp[session.ID] = lease
	if _, err := m.journal.Append(session.ID, session.Generation, "session.running", running, now); err != nil {
		return model.OperationSession{}, err
	}
	if session.Mode == model.ModeCharge {
		if err := m.charger.Start(context.Background(), running, now); err != nil {
			return model.OperationSession{}, err
		}
	} else {
		if err := m.expander.Start(running, permit, 8, now); err != nil {
			return model.OperationSession{}, err
		}
	}
	return running, nil
}

func (m *SessionManager) Session(id string) (model.OperationSession, bool) {
	return m.store.Session(id)
}

func (m *SessionManager) Sessions() []model.OperationSession {
	return m.store.Sessions()
}
