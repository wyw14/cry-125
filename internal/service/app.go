package service

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/cavern"
	"github.com/wyw14/cry-125/internal/compressor"
	"github.com/wyw14/cry-125/internal/dryer"
	"github.com/wyw14/cry-125/internal/envelope"
	"github.com/wyw14/cry-125/internal/expander"
	"github.com/wyw14/cry-125/internal/journal"
	"github.com/wyw14/cry-125/internal/manifold"
	"github.com/wyw14/cry-125/internal/sensor"
	"github.com/wyw14/cry-125/internal/site"
	"github.com/wyw14/cry-125/internal/vent"
	"github.com/wyw14/cry-125/internal/wellhead"
)

type App struct {
	mu                sync.RWMutex
	startedAt         time.Time
	dataDir           string
	registry          *site.Registry
	generations       *site.GenerationBook
	siteSnapshots     *site.SnapshotStore
	states            *cavern.StateStore
	sessions          *cavern.SessionManager
	settlement        *cavern.Settlement
	aggregator        *cavern.Aggregator
	discharger        *cavern.Discharger
	sensors           *sensor.Ingestor
	compensator       *sensor.Compensator
	voter             *envelope.Voter
	permits           *envelope.PermitManager
	leases            *manifold.LeaseManager
	routes            *manifold.RoutePlanner
	flow              *wellhead.FlowMonitor
	commandBus        *wellhead.CommandBus
	feedback          *wellhead.FeedbackBook
	aligner           *wellhead.Aligner
	dryerCycle        *dryer.Cycle
	ventDriver        *vent.MemoryDriver
	vents             *vent.SafingCoordinator
	interlock         *compressor.Interlock
	compressorMachine *compressor.Machine
	journal           *journal.Store
	evidence          *journal.EvidenceStore
	timing            *journal.TimingStore
	recovery          *journal.RecoveryPlanner
	expanderRestore   *expander.RecoveryController
	controllers       *Controllers
	soaks             map[string]*cavern.SoakTracker
	reversals         map[string]*manifold.ReversalDwell
}

func NewApp(dataDir string, now time.Time, options ...Option) (*App, error) {
	if dataDir == "" {
		return nil, fmt.Errorf("data directory is required")
	}
	resolved, err := resolveOptions(options)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	eventStore, err := journal.NewStore(filepath.Join(dataDir, "journal"))
	if err != nil {
		return nil, err
	}
	evidenceStore, err := journal.NewEvidenceStore(filepath.Join(dataDir, "journal"))
	if err != nil {
		return nil, err
	}
	timingStore, err := journal.NewTimingStore(filepath.Join(dataDir, "journal"))
	if err != nil {
		return nil, err
	}
	registry := site.NewRegistry("CavernAir Demonstration Site", now)
	for _, name := range []string{"CA-01", "CA-02"} {
		if _, err := registry.AddCavern(name, now); err != nil {
			return nil, err
		}
	}
	generations := site.NewGenerationBook()
	snapshotStore, err := site.NewSnapshotStore(filepath.Join(dataDir, "snapshots"))
	if err != nil {
		return nil, err
	}
	if err := snapshotStore.Save(site.Snapshot{Site: registry.Site(), Generation: generations.Snapshot(), SavedAt: now.UTC()}); err != nil {
		return nil, err
	}
	if _, err := snapshotStore.Load(); err != nil {
		return nil, err
	}
	states, err := cavern.NewStateStore(registry)
	if err != nil {
		return nil, err
	}
	leases, err := manifold.NewLeaseManager(map[string]int{"main-header": 1, "emergency-header": 2})
	if err != nil {
		return nil, err
	}
	routes, err := manifold.NewRoutePlanner([]string{"main-header", "emergency-header"}, now)
	if err != nil {
		return nil, err
	}
	commandBus, err := wellhead.NewCommandBus([]string{"main-valve", "check-valve", "vent-a", "vent-b"})
	if err != nil {
		return nil, err
	}
	aligner := wellhead.NewAligner()
	feedback := wellhead.NewFeedbackBook()
	isolator, err := wellhead.NewIsolator(commandBus, aligner, feedback, "main-valve", "check-valve")
	if err != nil {
		return nil, err
	}
	machine := compressor.NewMachine()
	ramp, err := compressor.NewRampController(machine)
	if err != nil {
		return nil, err
	}
	charger, err := compressor.NewCharger(machine, ramp)
	if err != nil {
		return nil, err
	}
	interlock := compressor.NewInterlock()
	expanderLoader := expander.NewLoader()
	expanderStarter, err := expander.NewStarter(expanderLoader)
	if err != nil {
		return nil, err
	}
	expanderRestore, err := expander.NewRecoveryController(expanderLoader)
	if err != nil {
		return nil, err
	}
	dryerCycle, err := dryer.NewCycle([]string{"bed-a", "bed-b"}, now)
	if err != nil {
		return nil, err
	}
	dryerDriver := dryer.NewMemoryValveDriver("")
	dryerSwitcher, err := dryer.NewSwitcher(dryerCycle, dryerDriver)
	if err != nil {
		return nil, err
	}
	discharger, err := cavern.NewDischarger(dryerSwitcher, expanderStarter)
	if err != nil {
		return nil, err
	}
	policy, err := envelope.NewPolicy(40, 180, 5, 70, 100, 40*time.Minute)
	if err != nil {
		return nil, err
	}
	evaluator := envelope.NewEvaluator(policy)
	proofWriter := journal.ProofWriter(evidenceStore)
	if resolved.proofWriter != nil {
		proofWriter = resolved.proofWriter
	}
	permits, err := envelope.NewPermitManager(proofWriter)
	if err != nil {
		return nil, err
	}
	settlement, err := cavern.NewSettlement(evaluator, permits)
	if err != nil {
		return nil, err
	}
	voter, err := envelope.NewVoter(2, 40, 180, 0.8)
	if err != nil {
		return nil, err
	}
	compensator, err := sensor.NewCompensator(20, 0.0004)
	if err != nil {
		return nil, err
	}
	sessions, err := cavern.NewSessionManager(states, generations, leases, routes, isolator, charger, expanderStarter, eventStore)
	if err != nil {
		return nil, err
	}
	ventDriver := vent.NewMemoryDriver()
	vents, err := vent.NewSafingCoordinator(ventDriver)
	if err != nil {
		return nil, err
	}
	controllers := NewControllers()
	app := &App{
		startedAt: now.UTC(), dataDir: dataDir, registry: registry, generations: generations,
		siteSnapshots: snapshotStore, states: states, sessions: sessions, settlement: settlement,
		aggregator: cavern.NewAggregator(), discharger: discharger, sensors: sensor.NewIngestor(),
		compensator: compensator, voter: voter, permits: permits, leases: leases, routes: routes,
		flow: wellhead.NewFlowMonitor(), commandBus: commandBus, feedback: feedback, aligner: aligner,
		dryerCycle: dryerCycle, ventDriver: ventDriver, vents: vents, interlock: interlock,
		compressorMachine: machine,
		journal:           eventStore, evidence: evidenceStore, timing: timingStore,
		recovery: journal.NewRecoveryPlanner(), expanderRestore: expanderRestore, controllers: controllers,
		soaks: map[string]*cavern.SoakTracker{}, reversals: map[string]*manifold.ReversalDwell{},
	}
	if err := app.configureRecovery(now); err != nil {
		return nil, err
	}
	return app, nil
}

func (a *App) DataDir() string {
	return a.dataDir
}

func (a *App) StartedAt() time.Time {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.startedAt
}
