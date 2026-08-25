package cavern

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-125/internal/dryer"
	"github.com/wyw14/cry-125/internal/expander"
	"github.com/wyw14/cry-125/internal/model"
)

type Discharger struct {
	dryer    *dryer.Switcher
	expander *expander.Starter
}

func NewDischarger(switcher *dryer.Switcher, starter *expander.Starter) (*Discharger, error) {
	if switcher == nil || starter == nil {
		return nil, fmt.Errorf("discharge dependencies are required")
	}
	return &Discharger{dryer: switcher, expander: starter}, nil
}

func (d *Discharger) DewpointBreakthrough(ctx context.Context, session model.OperationSession, spentBed, standbyBed string, reducedMegawatts float64, now time.Time) error {
	if session.Mode != model.ModeDischarge || session.State != model.SessionRunning {
		return fmt.Errorf("dryer switch requires running discharge")
	}
	if err := d.expander.Reduce(session, reducedMegawatts, now); err != nil {
		return err
	}
	if err := d.dryer.BreakthroughSwitch(ctx, spentBed, standbyBed, now); err != nil {
		d.expander.Stop(session, now)
		return err
	}
	return nil
}

func (d *Discharger) SwitchHistory() []dryer.SwitchStep {
	return d.dryer.History()
}
