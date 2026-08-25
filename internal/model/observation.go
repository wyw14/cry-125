package model

import (
	"fmt"
	"math"
	"time"

	"github.com/google/uuid"
)

type Metric string

const (
	MetricPressure    Metric = "pressure_bar"
	MetricTemperature Metric = "temperature_c"
	MetricWater       Metric = "water_ppm"
	MetricFlow        Metric = "mass_flow_kg_s"
)

type Observation struct {
	ObservationID string    `json:"observation_id"`
	SourceID      string    `json:"source_id"`
	PhysicalID    string    `json:"physical_id"`
	DerivedFrom   string    `json:"derived_from,omitempty"`
	CavernID      string    `json:"cavern_id"`
	OperationID   string    `json:"operation_id,omitempty"`
	Generation    uint64    `json:"generation"`
	Metric        Metric    `json:"metric"`
	Value         float64   `json:"value"`
	Quality       float64   `json:"quality"`
	ObservedAt    time.Time `json:"observed_at"`
}

func NewObservation(sourceID, physicalID, cavernID string, metric Metric, value float64, now time.Time) Observation {
	return Observation{
		ObservationID: uuid.NewString(),
		SourceID:      sourceID,
		PhysicalID:    physicalID,
		CavernID:      cavernID,
		Metric:        metric,
		Value:         value,
		Quality:       1,
		ObservedAt:    now.UTC(),
	}
}

func (o Observation) Validate() error {
	if _, err := uuid.Parse(o.ObservationID); err != nil {
		return fmt.Errorf("invalid observation id: %w", err)
	}
	if o.SourceID == "" || o.PhysicalID == "" || o.CavernID == "" {
		return fmt.Errorf("source, physical source and cavern are required")
	}
	if !validMetric(o.Metric) {
		return fmt.Errorf("unsupported metric %q", o.Metric)
	}
	if math.IsNaN(o.Value) || math.IsInf(o.Value, 0) {
		return fmt.Errorf("observation is not finite")
	}
	if o.Quality < 0 || o.Quality > 1 {
		return fmt.Errorf("quality must be between zero and one")
	}
	if o.ObservedAt.IsZero() {
		return fmt.Errorf("observation time is required")
	}
	return nil
}

func (o Observation) ForOperation(operationID string, generation uint64) Observation {
	o.OperationID = operationID
	o.Generation = generation
	return o
}

func (o Observation) Derive(sourceID string, value float64, now time.Time) Observation {
	return Observation{
		ObservationID: uuid.NewString(),
		SourceID:      sourceID,
		PhysicalID:    o.PhysicalID,
		DerivedFrom:   o.ObservationID,
		CavernID:      o.CavernID,
		OperationID:   o.OperationID,
		Generation:    o.Generation,
		Metric:        o.Metric,
		Value:         value,
		Quality:       o.Quality,
		ObservedAt:    now.UTC(),
	}
}

func validMetric(metric Metric) bool {
	switch metric {
	case MetricPressure, MetricTemperature, MetricWater, MetricFlow:
		return true
	default:
		return false
	}
}

type PressureVote struct {
	PhysicalID    string  `json:"physical_id"`
	ObservationID string  `json:"observation_id"`
	Value         float64 `json:"value"`
	Healthy       bool    `json:"healthy"`
}

type PressureQuorum struct {
	Required  int            `json:"required"`
	Healthy   int            `json:"healthy"`
	Satisfied bool           `json:"satisfied"`
	Votes     []PressureVote `json:"votes"`
}
