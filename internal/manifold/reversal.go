package manifold

import (
	"fmt"
	"math"
	"time"
)

type ReversalDwell struct {
	Deadband       float64       `json:"deadband"`
	Required       time.Duration `json:"required"`
	ContinuousFrom time.Time     `json:"continuous_from"`
	LastObservedAt time.Time     `json:"last_observed_at"`
	Ready          bool          `json:"ready"`
}

func NewReversalDwell(deadband float64, required time.Duration) (*ReversalDwell, error) {
	if deadband <= 0 || math.IsNaN(deadband) || required <= 0 {
		return nil, fmt.Errorf("valid deadband and dwell are required")
	}
	return &ReversalDwell{Deadband: deadband, Required: required}, nil
}

func (d *ReversalDwell) Observe(flow float64, now time.Time) (bool, time.Duration, error) {
	if math.IsNaN(flow) || math.IsInf(flow, 0) {
		return false, 0, fmt.Errorf("flow is not finite")
	}
	if !d.LastObservedAt.IsZero() && !now.After(d.LastObservedAt) {
		return false, 0, fmt.Errorf("flow observation time must advance")
	}
	d.LastObservedAt = now.UTC()
	if math.Abs(flow) > d.Deadband {
		d.ContinuousFrom = time.Time{}
		d.Ready = false
		return false, 0, nil
	}
	if d.ContinuousFrom.IsZero() {
		d.ContinuousFrom = now.UTC()
	}
	elapsed := now.Sub(d.ContinuousFrom)
	d.Ready = elapsed >= d.Required
	return d.Ready, elapsed, nil
}
