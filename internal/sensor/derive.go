package sensor

import (
	"fmt"
	"math"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type Compensator struct {
	referenceC  float64
	coefficient float64
}

func NewCompensator(referenceC, coefficient float64) (*Compensator, error) {
	if math.IsNaN(referenceC) || math.IsNaN(coefficient) || coefficient == 0 {
		return nil, fmt.Errorf("valid compensation parameters are required")
	}
	return &Compensator{referenceC: referenceC, coefficient: coefficient}, nil
}

func (c *Compensator) Pressure(raw model.Observation, temperatureC float64, now time.Time) (model.Observation, error) {
	if err := raw.Validate(); err != nil {
		return model.Observation{}, err
	}
	if raw.Metric != model.MetricPressure {
		return model.Observation{}, fmt.Errorf("pressure compensation requires pressure input")
	}
	if math.IsNaN(temperatureC) || math.IsInf(temperatureC, 0) {
		return model.Observation{}, fmt.Errorf("temperature is not finite")
	}
	value := raw.Value * (1 + c.coefficient*(temperatureC-c.referenceC))
	derived := raw.Derive(raw.SourceID+"-temperature-compensated", value, now)
	derived.PhysicalID = derived.SourceID
	derived.Quality = raw.Quality * 0.98
	return derived, nil
}

type Lineage struct {
	ObservationID string `json:"observation_id"`
	PhysicalID    string `json:"physical_id"`
	DerivedFrom   string `json:"derived_from,omitempty"`
}

func TraceLineage(observations []model.Observation) []Lineage {
	lineage := make([]Lineage, 0, len(observations))
	for _, observation := range observations {
		lineage = append(lineage, Lineage{
			ObservationID: observation.ObservationID,
			PhysicalID:    observation.PhysicalID,
			DerivedFrom:   observation.DerivedFrom,
		})
	}
	return lineage
}
