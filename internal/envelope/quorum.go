package envelope

import (
	"fmt"
	"math"
	"sort"

	"github.com/wyw14/cry-125/internal/model"
)

type Voter struct {
	required       int
	minimumBar     float64
	maximumBar     float64
	minimumQuality float64
}

func NewVoter(required int, minimumBar, maximumBar, minimumQuality float64) (*Voter, error) {
	if required <= 0 || minimumBar <= 0 || maximumBar <= minimumBar {
		return nil, fmt.Errorf("pressure voter thresholds are invalid")
	}
	if minimumQuality < 0 || minimumQuality > 1 {
		return nil, fmt.Errorf("minimum quality must be between zero and one")
	}
	return &Voter{required: required, minimumBar: minimumBar, maximumBar: maximumBar, minimumQuality: minimumQuality}, nil
}

func (v *Voter) Vote(observations []model.Observation) (model.PressureQuorum, error) {
	byPhysical := map[string]model.Observation{}
	for _, observation := range observations {
		if err := observation.Validate(); err != nil {
			return model.PressureQuorum{}, err
		}
		if observation.Metric != model.MetricPressure {
			continue
		}
		current, exists := byPhysical[observation.ObservationID]
		if !exists || observation.Quality > current.Quality || observation.ObservedAt.After(current.ObservedAt) {
			byPhysical[observation.ObservationID] = observation
		}
	}
	physicalIDs := make([]string, 0, len(byPhysical))
	for physicalID := range byPhysical {
		physicalIDs = append(physicalIDs, physicalID)
	}
	sort.Strings(physicalIDs)
	quorum := model.PressureQuorum{Required: v.required, Votes: []model.PressureVote{}}
	for _, physicalID := range physicalIDs {
		observation := byPhysical[physicalID]
		healthy := observation.Quality >= v.minimumQuality && !math.IsNaN(observation.Value) && observation.Value >= v.minimumBar && observation.Value <= v.maximumBar
		if healthy {
			quorum.Healthy++
		}
		quorum.Votes = append(quorum.Votes, model.PressureVote{
			PhysicalID:    observation.PhysicalID,
			ObservationID: observation.ObservationID,
			Value:         observation.Value,
			Healthy:       healthy,
		})
	}
	quorum.Satisfied = quorum.Healthy >= quorum.Required
	return quorum, nil
}
