package service

import (
	"context"
	"fmt"
	"time"

	"github.com/wyw14/cry-125/internal/cavern"
	"github.com/wyw14/cry-125/internal/manifold"
	"github.com/wyw14/cry-125/internal/model"
	"github.com/wyw14/cry-125/internal/sensor"
	"github.com/wyw14/cry-125/internal/vent"
	"github.com/wyw14/cry-125/internal/wellhead"
)

func (a *App) StartSession(ctx context.Context, cavernID string, mode model.OperationMode, now time.Time) (model.OperationSession, error) {
	if err := a.interlock.RequireClear(); err != nil {
		return model.OperationSession{}, err
	}
	session, err := a.sessions.Prepare(cavernID, mode, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	cavernState, ok := a.states.Cavern(cavernID)
	if !ok {
		return model.OperationSession{}, fmt.Errorf("cavern %s disappeared", cavernID)
	}
	observations, err := a.operationObservations(cavernState, session, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	thermal, err := a.aggregator.Thermal(session.ID, session.Generation, observations, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	updated, err := a.states.ApplyThermal(cavernID, thermal, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	quorum, err := a.voter.Vote(observations)
	if err != nil {
		return model.OperationSession{}, err
	}
	permit, err := a.settlement.Review(updated, session, observations, quorum, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	running, err := a.sessions.Activate(ctx, session.ID, "main-header", permit, now)
	if err != nil {
		return model.OperationSession{}, err
	}
	return running, nil
}

func (a *App) operationObservations(cavernState model.Cavern, session model.OperationSession, now time.Time) ([]model.Observation, error) {
	p1 := model.NewObservation("downhole-p1", "pressure-string-1", cavernState.ID, model.MetricPressure, cavernState.Thermal.PressureBar, now).ForOperation(session.ID, session.Generation)
	p2 := model.NewObservation("wellhead-p2", "pressure-string-2", cavernState.ID, model.MetricPressure, cavernState.Thermal.PressureBar+0.2, now).ForOperation(session.ID, session.Generation)
	derived, err := a.compensator.Pressure(p1, cavernState.Thermal.TemperatureC, now)
	if err != nil {
		return nil, err
	}
	temperature := model.NewObservation("downhole-t1", "temperature-string-1", cavernState.ID, model.MetricTemperature, cavernState.Thermal.TemperatureC, now).ForOperation(session.ID, session.Generation)
	water := model.NewObservation("dryer-water", "water-analyzer-1", cavernState.ID, model.MetricWater, cavernState.Thermal.WaterPPM, now).ForOperation(session.ID, session.Generation)
	flow := model.NewObservation("flow-main", "flow-meter-1", cavernState.ID, model.MetricFlow, cavernState.Thermal.MassFlowKgS, now).ForOperation(session.ID, session.Generation)
	observations := []model.Observation{p1, derived, p2, temperature, water, flow}
	if len(sensor.TraceLineage(observations)) != len(observations) {
		return nil, fmt.Errorf("observation lineage is incomplete")
	}
	if err := a.sensors.Bind(cavernState.ID, session.ID, session.Generation); err != nil {
		return nil, err
	}
	for _, observation := range observations {
		if err := a.sensors.Accept(observation); err != nil {
			return nil, err
		}
	}
	return observations, nil
}

func (a *App) CancelSession(ctx context.Context, sessionID, reason string, now time.Time) (model.OperationSession, error) {
	return a.sessions.Cancel(ctx, sessionID, reason, now)
}

func (a *App) TriggerVent(ctx context.Context, cavernID string, timeout time.Duration, now time.Time) (vent.SafingResult, error) {
	if err := a.interlock.Block("emergency vent in progress", now); err != nil {
		return vent.SafingResult{}, err
	}
	result, err := a.vents.Relieve(ctx, cavernID, []string{"vent-a", "vent-b"}, timeout, now)
	if err != nil {
		if cavernState, ok := a.states.Cavern(cavernID); ok {
			_ = a.states.PutCavern(cavernState.Emergency(err.Error(), now))
		}
		return result, err
	}
	if result.State != vent.SafingRelieved {
		return result, fmt.Errorf("pressure is not relieved")
	}
	if err := a.interlock.Clear("vent valves confirmed open", now); err != nil {
		return result, err
	}
	return result, nil
}

func (a *App) SwitchDryer(ctx context.Context, sessionID, spentBed, standbyBed string, now time.Time) error {
	session, ok := a.sessions.Session(sessionID)
	if !ok {
		return fmt.Errorf("session does not exist")
	}
	return a.discharger.DewpointBreakthrough(ctx, session, spentBed, standbyBed, 2, now)
}

func (a *App) BeginReversal(operationID string, now time.Time) error {
	routeDwell, err := manifold.NewReversalDwell(0.25, time.Minute)
	if err != nil {
		return err
	}
	if err := a.flow.Begin(operationID, 0.25, time.Minute); err != nil {
		return err
	}
	a.mu.Lock()
	a.reversals[operationID] = routeDwell
	a.mu.Unlock()
	_, err = a.flow.Observe(operationID, 0, now)
	if err == nil {
		_, _, err = routeDwell.Observe(0, now)
	}
	return err
}

func (a *App) ObserveReversal(operationID string, flow float64, now time.Time) (wellheadFlowResult, error) {
	window, err := a.flow.Observe(operationID, flow, now)
	if err != nil {
		return wellheadFlowResult{}, err
	}
	a.mu.RLock()
	routeDwell := a.reversals[operationID]
	a.mu.RUnlock()
	if routeDwell == nil {
		return wellheadFlowResult{}, fmt.Errorf("manifold reversal window does not exist")
	}
	routeReady, routeElapsed, err := routeDwell.Observe(flow, now)
	if err != nil {
		return wellheadFlowResult{}, err
	}
	return wellheadFlowResult{OperationID: operationID, Ready: window.Ready && routeReady, ContinuousFrom: window.ContinuousFrom, LastFlow: window.LastFlow, RouteElapsed: routeElapsed}, nil
}

type wellheadFlowResult struct {
	OperationID    string        `json:"operation_id"`
	Ready          bool          `json:"ready"`
	ContinuousFrom time.Time     `json:"continuous_from"`
	LastFlow       float64       `json:"last_flow"`
	RouteElapsed   time.Duration `json:"route_elapsed"`
}

func (a *App) BeginSoak(cavernID, operationID string, generation uint64, required, maxGap time.Duration, stableBand float64) error {
	tracker, err := cavern.NewSoakTracker(cavernID, operationID, generation, required, maxGap, stableBand, a.timing)
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.soaks[operationID] = tracker
	a.mu.Unlock()
	return nil
}

func (a *App) ObserveSoak(observation model.Observation) (bool, time.Duration, error) {
	a.mu.RLock()
	tracker := a.soaks[observation.OperationID]
	a.mu.RUnlock()
	if tracker == nil {
		return false, 0, fmt.Errorf("thermal soak does not exist")
	}
	return tracker.Observe(observation)
}

func (a *App) PressureQuorum(observations []model.Observation) (model.PressureQuorum, error) {
	return a.voter.Vote(observations)
}

func (a *App) BeginAlignment(operationID string, generation uint64, required map[string]model.ValvePosition, timeout time.Duration, now time.Time) (wellhead.Alignment, error) {
	return a.aligner.Begin(operationID, generation, required, timeout, now)
}

func (a *App) AcceptAlignmentFeedback(operationID string, feedback model.ValveFeedback, now time.Time) (wellhead.Alignment, error) {
	if err := a.feedback.Record(feedback); err != nil {
		return wellhead.Alignment{}, err
	}
	return a.aligner.Accept(operationID, feedback, now)
}

func (a *App) ConfigureVentFailure(valveID string, result vent.DriveResult) {
	a.ventDriver.Set(valveID, result)
}
