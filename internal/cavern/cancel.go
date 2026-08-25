package cavern

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

func (m *SessionManager) Cancel(ctx context.Context, sessionID, reason string, now time.Time) (model.OperationSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	session, ok := m.store.Session(sessionID)
	if !ok {
		return model.OperationSession{}, fmt.Errorf("session %s does not exist", sessionID)
	}
	if session.State != model.SessionRunning && session.State != model.SessionPreparing {
		return model.OperationSession{}, fmt.Errorf("session cannot be cancelled from %s", session.State)
	}
	if session.State == model.SessionRunning {
		if session.Mode == model.ModeCharge {
			if err := m.charger.Cancel(session, now); err != nil {
				return model.OperationSession{}, err
			}
		} else {
			if err := m.expander.Stop(session, now); err != nil {
				return model.OperationSession{}, err
			}
		}
	}
	lease, hasLease := m.leaseByOp[session.ID]
	if hasLease {
		if err := m.wellhead.Isolate(ctx, session.ID, session.Generation, lease.FencingToken, now); err != nil {
			return model.OperationSession{}, err
		}
		if _, err := m.routes.BeginClose(lease.RouteID, session.ID, now); err != nil {
			return model.OperationSession{}, err
		}
		if _, err := m.routes.FinishClose(lease.RouteID, session.ID, now); err != nil {
			return model.OperationSession{}, err
		}
		if err := m.leases.Release(lease.ID, session.ID); err != nil {
			return model.OperationSession{}, err
		}
		delete(m.leaseByOp, session.ID)
	}
	cancelled := session.Cancel(reason, now)
	if err := m.store.PutSession(cancelled); err != nil {
		return model.OperationSession{}, err
	}
	if _, err := m.journal.Append(cancelled.ID, cancelled.Generation, "session.cancelled", cancelled, now); err != nil {
		return model.OperationSession{}, err
	}
	return cancelled, nil
}
