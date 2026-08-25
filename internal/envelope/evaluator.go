package envelope

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wyw14/cry-125/internal/model"
)

type Policy struct {
	Revision        string        `json:"revision"`
	MinimumBar      float64       `json:"minimum_bar"`
	MaximumBar      float64       `json:"maximum_bar"`
	MinimumTempC    float64       `json:"minimum_temp_c"`
	MaximumTempC    float64       `json:"maximum_temp_c"`
	MaximumWaterPPM float64       `json:"maximum_water_ppm"`
	StableFor       time.Duration `json:"stable_for"`
}

func NewPolicy(minimumBar, maximumBar, minimumTempC, maximumTempC, maximumWaterPPM float64, stableFor time.Duration) (Policy, error) {
	if minimumBar <= 0 || maximumBar <= minimumBar || maximumTempC <= minimumTempC || maximumWaterPPM <= 0 || stableFor <= 0 {
		return Policy{}, fmt.Errorf("envelope policy bounds are invalid")
	}
	return Policy{
		Revision:        uuid.NewString(),
		MinimumBar:      minimumBar,
		MaximumBar:      maximumBar,
		MinimumTempC:    minimumTempC,
		MaximumTempC:    maximumTempC,
		MaximumWaterPPM: maximumWaterPPM,
		StableFor:       stableFor,
	}, nil
}

type Evaluation struct {
	PolicyRevision string               `json:"policy_revision"`
	Thermal        model.ThermalState   `json:"thermal"`
	Quorum         model.PressureQuorum `json:"quorum"`
	Allowed        bool                 `json:"allowed"`
	Reasons        []string             `json:"reasons"`
	EvaluatedAt    time.Time            `json:"evaluated_at"`
}

type Evaluator struct {
	mu     sync.RWMutex
	policy Policy
}

func NewEvaluator(policy Policy) *Evaluator {
	return &Evaluator{policy: policy}
}

func (e *Evaluator) Evaluate(thermal model.ThermalState, quorum model.PressureQuorum, now time.Time) (Evaluation, error) {
	if err := thermal.Validate(); err != nil {
		return Evaluation{}, err
	}
	e.mu.RLock()
	policy := e.policy
	e.mu.RUnlock()
	reasons := []string{}
	if thermal.PressureBar < policy.MinimumBar || thermal.PressureBar > policy.MaximumBar {
		reasons = append(reasons, "pressure outside policy")
	}
	if thermal.TemperatureC < policy.MinimumTempC || thermal.TemperatureC > policy.MaximumTempC {
		reasons = append(reasons, "temperature outside policy")
	}
	if thermal.WaterPPM > policy.MaximumWaterPPM {
		reasons = append(reasons, "water content outside policy")
	}
	if !quorum.Satisfied {
		reasons = append(reasons, "pressure quorum is not satisfied")
	}
	return Evaluation{
		PolicyRevision: policy.Revision,
		Thermal:        thermal,
		Quorum:         quorum,
		Allowed:        len(reasons) == 0,
		Reasons:        reasons,
		EvaluatedAt:    now.UTC(),
	}, nil
}
