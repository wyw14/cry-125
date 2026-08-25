package wellhead

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/wyw14/cry-125/internal/model"
)

type Isolator struct {
	bus        *CommandBus
	aligner    *Aligner
	feedback   *FeedbackBook
	mainValve  string
	checkValve string
}

func NewIsolator(bus *CommandBus, aligner *Aligner, feedback *FeedbackBook, mainValve, checkValve string) (*Isolator, error) {
	if bus == nil || aligner == nil || feedback == nil || mainValve == "" || checkValve == "" {
		return nil, fmt.Errorf("isolator dependencies are required")
	}
	return &Isolator{bus: bus, aligner: aligner, feedback: feedback, mainValve: mainValve, checkValve: checkValve}, nil
}

func (i *Isolator) Isolate(ctx context.Context, operationID string, generation, fence uint64, now time.Time) error {
	token := uuid.NewString()
	for _, valveID := range []string{i.mainValve, i.checkValve} {
		if err := ctx.Err(); err != nil {
			return err
		}
		command := model.NewValveCommand(operationID, generation, token, valveID, model.ValveClosed, fence, now)
		if err := i.bus.Issue(command); err != nil {
			return err
		}
		feedback := model.NewValveFeedback(token, valveID, model.ValveClosed, now)
		if err := i.feedback.Record(feedback); err != nil {
			return err
		}
	}
	return nil
}

func (i *Isolator) AlignOpen(ctx context.Context, operationID string, generation, fence uint64, timeout time.Duration, now time.Time) (Alignment, error) {
	required := map[string]model.ValvePosition{i.mainValve: model.ValveOpen, i.checkValve: model.ValveOpen}
	alignment, err := i.aligner.Begin(operationID, generation, required, timeout, now)
	if err != nil {
		return Alignment{}, err
	}
	for _, valveID := range []string{i.checkValve, i.mainValve} {
		if err := ctx.Err(); err != nil {
			return Alignment{}, err
		}
		command := model.NewValveCommand(operationID, generation, alignment.Token, valveID, model.ValveOpen, fence, now)
		if err := i.bus.Issue(command); err != nil {
			return Alignment{}, err
		}
		feedback := model.NewValveFeedback(alignment.Token, valveID, model.ValveOpen, now)
		if err := i.feedback.Record(feedback); err != nil {
			return Alignment{}, err
		}
		alignment, err = i.aligner.Accept(operationID, feedback, now)
		if err != nil {
			return Alignment{}, err
		}
	}
	return alignment, nil
}
