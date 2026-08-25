package wellhead

import (
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/wyw14/cry-125/internal/model"
)

type AlignmentState string

const (
	AlignmentWaiting  AlignmentState = "waiting"
	AlignmentComplete AlignmentState = "complete"
	AlignmentExpired  AlignmentState = "expired"
)

type Alignment struct {
	Token       string                         `json:"token"`
	OperationID string                         `json:"operation_id"`
	Generation  uint64                         `json:"generation"`
	Required    map[string]model.ValvePosition `json:"required"`
	Observed    map[string]model.ValveFeedback `json:"observed"`
	Deadline    time.Time                      `json:"deadline"`
	State       AlignmentState                 `json:"state"`
}

type Aligner struct {
	mu       sync.Mutex
	current  map[string]*Alignment
	archived map[string]Alignment
}

func NewAligner() *Aligner {
	return &Aligner{current: map[string]*Alignment{}, archived: map[string]Alignment{}}
}

func (a *Aligner) Begin(operationID string, generation uint64, required map[string]model.ValvePosition, timeout time.Duration, now time.Time) (Alignment, error) {
	if operationID == "" || generation == 0 || len(required) == 0 || timeout <= 0 {
		return Alignment{}, fmt.Errorf("alignment inputs are incomplete")
	}
	copy := make(map[string]model.ValvePosition, len(required))
	for valveID, position := range required {
		if valveID == "" || (position != model.ValveOpen && position != model.ValveClosed) {
			return Alignment{}, fmt.Errorf("alignment requirement is invalid")
		}
		copy[valveID] = position
	}
	alignment := Alignment{
		Token:       uuid.NewString(),
		OperationID: operationID,
		Generation:  generation,
		Required:    copy,
		Observed:    map[string]model.ValveFeedback{},
		Deadline:    now.Add(timeout).UTC(),
		State:       AlignmentWaiting,
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if previous, ok := a.current[operationID]; ok {
		previous.State = AlignmentExpired
		a.archived[previous.Token] = cloneAlignment(*previous)
	}
	stored := cloneAlignment(alignment)
	a.current[operationID] = &stored
	return cloneAlignment(alignment), nil
}

func (a *Aligner) Accept(operationID string, feedback model.ValveFeedback, now time.Time) (Alignment, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	alignment, ok := a.current[operationID]
	if !ok {
		return Alignment{}, fmt.Errorf("operation has no active alignment")
	}
	if now.After(alignment.Deadline) {
		alignment.State = AlignmentExpired
		a.archived[alignment.Token] = cloneAlignment(*alignment)
		delete(a.current, operationID)
		return cloneAlignment(*alignment), fmt.Errorf("alignment timed out")
	}
	// Feedback must belong to this alignment's own token. A late receipt from a
	// previous (timed-out / archived) alignment must never be retagged onto the
	// current one, otherwise a retry can complete on stale receipts without ever
	// waiting for the full valve combination it asked for.
	if feedback.AlignmentToken != alignment.Token {
		return cloneAlignment(*alignment), fmt.Errorf("feedback does not satisfy alignment")
	}
	expected, ok := alignment.Required[feedback.ValveID]
	if !ok || expected != feedback.Position {
		return cloneAlignment(*alignment), fmt.Errorf("feedback does not satisfy alignment")
	}
	alignment.Observed[feedback.ValveID] = feedback
	if len(alignment.Observed) == len(alignment.Required) {
		alignment.State = AlignmentComplete
		a.archived[alignment.Token] = cloneAlignment(*alignment)
		delete(a.current, operationID)
	}
	return cloneAlignment(*alignment), nil
}

func cloneAlignment(source Alignment) Alignment {
	copy := source
	copy.Required = make(map[string]model.ValvePosition, len(source.Required))
	copy.Observed = make(map[string]model.ValveFeedback, len(source.Observed))
	for key, value := range source.Required {
		copy.Required[key] = value
	}
	for key, value := range source.Observed {
		copy.Observed[key] = value
	}
	return copy
}
