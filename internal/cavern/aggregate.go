package cavern

import (
	"fmt"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/wyw14/cry-125/internal/model"
)

type Aggregator struct{}

func NewAggregator() *Aggregator {
	return &Aggregator{}
}

func (a *Aggregator) Thermal(operationID string, generation uint64, observations []model.Observation, now time.Time) (model.ThermalState, error) {
	if operationID == "" || generation == 0 {
		return model.ThermalState{}, fmt.Errorf("operation identity is required")
	}
	byMetric := map[model.Metric][]model.Observation{}
	for _, observation := range observations {
		if err := observation.Validate(); err != nil {
			return model.ThermalState{}, err
		}
		if observation.OperationID != operationID || observation.Generation != generation {
			continue
		}
		byMetric[observation.Metric] = append(byMetric[observation.Metric], observation)
	}
	pressure, err := weightedAverage(byMetric[model.MetricPressure])
	if err != nil {
		return model.ThermalState{}, fmt.Errorf("pressure aggregation: %w", err)
	}
	temperature, err := weightedAverage(byMetric[model.MetricTemperature])
	if err != nil {
		return model.ThermalState{}, fmt.Errorf("temperature aggregation: %w", err)
	}
	water, err := weightedAverage(byMetric[model.MetricWater])
	if err != nil {
		return model.ThermalState{}, fmt.Errorf("water aggregation: %w", err)
	}
	flow := 0.0
	if values := byMetric[model.MetricFlow]; len(values) > 0 {
		flow, err = weightedAverage(values)
		if err != nil {
			return model.ThermalState{}, err
		}
	}
	return model.ThermalState{
		PressureBar: pressure, TemperatureC: temperature, WaterPPM: water, MassFlowKgS: flow,
		ObservedAt: now.UTC(), StateRevision: uuid.NewString(), OperationID: operationID, Generation: generation,
	}, nil
}

func weightedAverage(observations []model.Observation) (float64, error) {
	if len(observations) == 0 {
		return 0, fmt.Errorf("no observations")
	}
	sort.Slice(observations, func(i, j int) bool { return observations[i].PhysicalID < observations[j].PhysicalID })
	total := 0.0
	weight := 0.0
	seen := map[string]bool{}
	for _, observation := range observations {
		if seen[observation.PhysicalID] {
			continue
		}
		seen[observation.PhysicalID] = true
		total += observation.Value * observation.Quality
		weight += observation.Quality
	}
	if weight == 0 {
		return 0, fmt.Errorf("observation quality is zero")
	}
	return total / weight, nil
}
