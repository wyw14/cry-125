package service

import (
	"time"

	"github.com/wyw14/cry-125/internal/compressor"
	"github.com/wyw14/cry-125/internal/dryer"
	"github.com/wyw14/cry-125/internal/manifold"
	"github.com/wyw14/cry-125/internal/model"
)

type Health struct {
	Status            string           `json:"status"`
	StartedAt         time.Time        `json:"started_at"`
	Controllers       ControllerStatus `json:"controllers"`
	DataDir           string           `json:"data_dir"`
	EventCount        int              `json:"event_count"`
	SnapshotPath      string           `json:"snapshot_path"`
	SensorCaverns     int              `json:"sensor_caverns"`
	CompressorBlocked bool             `json:"compressor_blocked"`
	InterlockReason   string           `json:"interlock_reason"`
	InterlockRevision uint64           `json:"interlock_revision"`
}

func (a *App) Health() Health {
	blocked, reason, revision, _ := a.interlock.Status()
	return Health{Status: "ok", StartedAt: a.StartedAt(), Controllers: a.ControllerStatus(), DataDir: a.DataDir(), EventCount: a.EventCount(), SnapshotPath: a.SnapshotPath(), SensorCaverns: a.sensors.CavernCount(), CompressorBlocked: blocked, InterlockReason: reason, InterlockRevision: revision}
}

func (a *App) Caverns() []model.Cavern {
	return a.states.Caverns()
}

func (a *App) Sessions() []model.OperationSession {
	return a.sessions.Sessions()
}

func (a *App) Routes(now time.Time) []model.RouteLease {
	return a.leases.Snapshot(now)
}

func (a *App) RouteStates() []manifold.Route {
	return a.routes.Routes()
}

func (a *App) Wellhead() map[string]any {
	return map[string]any{
		"positions":            a.commandBus.Positions(),
		"commands":             a.commandBus.Commands(),
		"feedback":             a.feedback.Count(),
		"compressor_speed_rpm": a.compressorMachine.Speed(),
		"compressor_commands":  a.CompressorCommands(),
	}
}

func (a *App) Permits() []model.EnvelopePermit {
	return a.permits.Snapshot()
}

func (a *App) DryerBeds() []dryer.Bed {
	return a.dryerCycle.Beds()
}

func (a *App) DryerSwitchHistory() []dryer.SwitchStep {
	return a.discharger.SwitchHistory()
}

func (a *App) Vents() map[string]any {
	return map[string]any{"results": a.vents.Results(), "driver": a.ventDriver.Snapshot()}
}

func (a *App) EventCount() int {
	events, err := a.journal.Events()
	if err != nil {
		return 0
	}
	return len(events)
}

func (a *App) EvidenceRoot() string {
	return a.evidence.Root()
}

func (a *App) CompressorCommands() []compressor.StageCommand {
	return a.compressorMachine.Commands()
}

func (a *App) SnapshotPath() string {
	return a.siteSnapshots.Path()
}
