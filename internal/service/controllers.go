package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/model"
)

type ControllerStatus struct {
	Running   bool      `json:"running"`
	Ticks     uint64    `json:"ticks"`
	StartedAt time.Time `json:"started_at"`
	StoppedAt time.Time `json:"stopped_at,omitempty"`
}

type Controllers struct {
	mu     sync.RWMutex
	status ControllerStatus
	cancel context.CancelFunc
	done   chan struct{}
}

func NewControllers() *Controllers {
	return &Controllers{}
}

func (c *Controllers) Start(parent context.Context, interval time.Duration, tick func(time.Time)) error {
	if interval <= 0 || tick == nil {
		return fmt.Errorf("controller interval and tick are required")
	}
	c.mu.Lock()
	if c.status.Running {
		c.mu.Unlock()
		return fmt.Errorf("controllers are already running")
	}
	ctx, cancel := context.WithCancel(parent)
	c.cancel = cancel
	c.done = make(chan struct{})
	c.status = ControllerStatus{Running: true, StartedAt: time.Now().UTC()}
	done := c.done
	c.mu.Unlock()
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				c.mu.Lock()
				c.status.Running = false
				c.status.StoppedAt = time.Now().UTC()
				c.mu.Unlock()
				return
			case now := <-ticker.C:
				tick(now.UTC())
				c.mu.Lock()
				c.status.Ticks++
				c.mu.Unlock()
			}
		}
	}()
	return nil
}

func (c *Controllers) Stop() error {
	c.mu.RLock()
	cancel := c.cancel
	done := c.done
	running := c.status.Running
	c.mu.RUnlock()
	if !running || cancel == nil || done == nil {
		return nil
	}
	cancel()
	<-done
	return nil
}

func (c *Controllers) Status() ControllerStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

func (a *App) StartControllers(ctx context.Context) error {
	return a.controllers.Start(ctx, time.Second, func(now time.Time) {
		_, _ = a.journal.Append("service", 1, "controller.tick", map[string]any{"caverns": len(a.states.Caverns()), "sessions": len(a.states.Sessions())}, now)
	})
}

func (a *App) StopControllers() error {
	return a.controllers.Stop()
}

func (a *App) ControllerStatus() ControllerStatus {
	return a.controllers.Status()
}

func (a *App) configureRecovery(now time.Time) error {
	if err := a.recovery.Register(journal.RecoveryStep{Stage: journal.RecoveryJournal, Name: "event-log", Run: func(context.Context) error {
		if _, err := a.journal.Events(); err != nil {
			return err
		}
		_, err := a.timing.Load()
		return err
	}}); err != nil {
		return err
	}
	if err := a.recovery.Register(journal.RecoveryStep{Stage: journal.RecoveryManifold, Name: "manifold-fencing", Run: func(context.Context) error {
		if err := a.leases.Restore(a.leases.Snapshot(now), now); err != nil {
			return err
		}
		return a.routes.Restore(a.routes.Routes())
	}}); err != nil {
		return err
	}
	if err := a.recovery.Register(journal.RecoveryStep{Stage: journal.RecoveryCavern, Name: "cavern-state", Run: func(context.Context) error {
		snapshot, err := a.siteSnapshots.Load()
		if err != nil {
			return err
		}
		for cavernID, generation := range snapshot.Generation {
			if err := a.generations.Restore(cavernID, generation); err != nil {
				return err
			}
		}
		return a.states.Restore(a.states.RecoveryBundle(true))
	}}); err != nil {
		return err
	}
	if err := a.recovery.Register(journal.RecoveryStep{Stage: journal.RecoveryEnvelope, Name: "envelope-permits", Run: func(context.Context) error {
		for _, permit := range a.permits.Snapshot() {
			if permit.State == model.PermitClear {
				if _, err := a.evidence.LoadPressureProof(permit.ProofRevision); err != nil {
					return err
				}
			}
		}
		return a.permits.Restore(a.permits.Snapshot())
	}}); err != nil {
		return err
	}
	if err := a.recovery.Register(journal.RecoveryStep{Stage: journal.RecoveryController, Name: "expander-controllers", Run: func(ctx context.Context) error {
		permits := map[string]model.EnvelopePermit{}
		for _, permit := range a.permits.Snapshot() {
			permits[permit.CavernID] = permit
		}
		return a.expanderRestore.Restore(ctx, a.states.Sessions(), permits, now)
	}}); err != nil {
		return err
	}
	if _, err := a.recovery.Recover(context.Background()); err != nil {
		return err
	}
	return a.interlock.Clear("recovery dependencies resolved", now)
}
