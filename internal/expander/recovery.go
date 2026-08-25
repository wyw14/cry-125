package expander

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type RecoveryController struct {
	loader *Loader
}

func NewRecoveryController(loader *Loader) (*RecoveryController, error) {
	if loader == nil {
		return nil, fmt.Errorf("recovery loader is required")
	}
	return &RecoveryController{loader: loader}, nil
}

func (r *RecoveryController) Restore(ctx context.Context, sessions []model.OperationSession, permits map[string]model.EnvelopePermit, now time.Time) error {
	for _, session := range sessions {
		if err := ctx.Err(); err != nil {
			return err
		}
		if session.Mode != model.ModeDischarge || session.State != model.SessionRunning {
			continue
		}
		permit, ok := permits[session.CavernID]
		if !ok || permit.OperationID != session.ID || permit.State != model.PermitClear {
			continue
		}
		if session.RouteID == "" || session.FencingToken == 0 {
			return fmt.Errorf("recovered discharge session lacks manifold fencing")
		}
		if err := r.loader.Apply(LoadCommand{OperationID: session.ID, Generation: session.Generation, Megawatts: 1, IssuedAt: now.UTC()}); err != nil {
			return err
		}
	}
	return nil
}
