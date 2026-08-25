package cavern

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-125/internal/envelope"
	"github.com/wyw14/cry-125/internal/model"
)

type Settlement struct {
	evaluator *envelope.Evaluator
	permits   *envelope.PermitManager
}

func NewSettlement(evaluator *envelope.Evaluator, permits *envelope.PermitManager) (*Settlement, error) {
	if evaluator == nil || permits == nil {
		return nil, fmt.Errorf("settlement dependencies are required")
	}
	return &Settlement{evaluator: evaluator, permits: permits}, nil
}

func (s *Settlement) Review(cavern model.Cavern, session model.OperationSession, observations []model.Observation, quorum model.PressureQuorum, now time.Time) (model.EnvelopePermit, error) {
	if cavern.ID != session.CavernID {
		return model.EnvelopePermit{}, fmt.Errorf("session and cavern do not match")
	}
	evaluation, err := s.evaluator.Evaluate(cavern.Thermal, quorum, now)
	if err != nil {
		return model.EnvelopePermit{}, err
	}
	if !evaluation.Allowed {
		return s.permits.Hold(cavern.ID, session.ID, evaluation.PolicyRevision, "settlement evidence is incomplete", now), fmt.Errorf("settlement does not satisfy envelope")
	}
	permit, err := s.permits.CommitClear(evaluation, cavern.ID, session.ID, observations, now)
	if err != nil {
		// A settlement error (e.g. pressure proof not durable) means the clear
		// permit could not be committed with recoverable evidence. The cavern
		// must stay on hold; never release it on a failed commit.
		return permit, err
	}
	return permit, nil
}
