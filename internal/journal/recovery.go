package journal

import (
	"context"
	"fmt"
	"sync"
)

type RecoveryStage string

const (
	RecoveryJournal    RecoveryStage = "journal"
	RecoveryManifold   RecoveryStage = "manifold"
	RecoveryCavern     RecoveryStage = "cavern"
	RecoveryEnvelope   RecoveryStage = "envelope"
	RecoveryController RecoveryStage = "controller"
)

type RecoveryStep struct {
	Stage RecoveryStage               `json:"stage"`
	Name  string                      `json:"name"`
	Run   func(context.Context) error `json:"-"`
}

type RecoveryReport struct {
	Completed []string `json:"completed"`
	Failed    string   `json:"failed,omitempty"`
}

type RecoveryPlanner struct {
	mu    sync.Mutex
	steps []RecoveryStep
}

func NewRecoveryPlanner() *RecoveryPlanner {
	return &RecoveryPlanner{}
}

func (p *RecoveryPlanner) Register(step RecoveryStep) error {
	if step.Name == "" || step.Run == nil {
		return fmt.Errorf("recovery step name and runner are required")
	}
	if !validRecoveryStage(step.Stage) {
		return fmt.Errorf("unsupported recovery stage %q", step.Stage)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, existing := range p.steps {
		if existing.Name == step.Name {
			return fmt.Errorf("recovery step %q already exists", step.Name)
		}
	}
	p.steps = append(p.steps, step)
	return nil
}

func (p *RecoveryPlanner) OrderedSteps() []RecoveryStep {
	p.mu.Lock()
	defer p.mu.Unlock()
	stages := []RecoveryStage{RecoveryJournal, RecoveryManifold, RecoveryCavern, RecoveryEnvelope, RecoveryController}
	ordered := make([]RecoveryStep, 0, len(p.steps))
	for _, stage := range stages {
		for _, step := range p.steps {
			if step.Stage == stage {
				ordered = append(ordered, step)
			}
		}
	}
	return ordered
}

func (p *RecoveryPlanner) Recover(ctx context.Context) (RecoveryReport, error) {
	report := RecoveryReport{}
	for _, step := range p.OrderedSteps() {
		if err := ctx.Err(); err != nil {
			report.Failed = step.Name
			return report, err
		}
		if err := step.Run(ctx); err != nil {
			report.Failed = step.Name
			return report, fmt.Errorf("recover %s: %w", step.Name, err)
		}
		report.Completed = append(report.Completed, step.Name)
	}
	return report, nil
}

func validRecoveryStage(stage RecoveryStage) bool {
	switch stage {
	case RecoveryJournal, RecoveryManifold, RecoveryCavern, RecoveryEnvelope, RecoveryController:
		return true
	default:
		return false
	}
}
