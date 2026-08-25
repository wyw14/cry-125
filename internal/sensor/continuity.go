package sensor

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type Continuity struct {
	MaxGap         time.Duration `json:"max_gap"`
	LastObservedAt time.Time     `json:"last_observed_at"`
	ContinuousFrom time.Time     `json:"continuous_from"`
	GapCount       int           `json:"gap_count"`
}

func NewContinuity(maxGap time.Duration) (*Continuity, error) {
	if maxGap <= 0 {
		return nil, fmt.Errorf("maximum sample gap must be positive")
	}
	return &Continuity{MaxGap: maxGap}, nil
}

func (c *Continuity) Observe(observation model.Observation) (time.Duration, bool, error) {
	if err := observation.Validate(); err != nil {
		return 0, false, err
	}
	if observation.Metric != model.MetricTemperature {
		return 0, false, fmt.Errorf("continuity tracker requires temperature observations")
	}
	if c.LastObservedAt.IsZero() {
		c.LastObservedAt = observation.ObservedAt
		c.ContinuousFrom = observation.ObservedAt
		return 0, true, nil
	}
	if !observation.ObservedAt.After(c.LastObservedAt) {
		return 0, false, fmt.Errorf("observation time must advance")
	}
	gap := observation.ObservedAt.Sub(c.LastObservedAt)
	continuous := gap <= c.MaxGap
	if !continuous {
		c.GapCount++
		c.ContinuousFrom = observation.ObservedAt
	}
	c.LastObservedAt = observation.ObservedAt
	return gap, continuous, nil
}

func (c *Continuity) Reset() {
	c.LastObservedAt = time.Time{}
	c.ContinuousFrom = time.Time{}
	c.GapCount = 0
}
