package wellhead

import (
	"fmt"
	"sync"

	"github.com/wyw14/cry-125/internal/model"
)

type FeedbackBook struct {
	mu       sync.RWMutex
	latest   map[string]model.ValveFeedback
	byToken  map[string][]model.ValveFeedback
	accepted int
}

func NewFeedbackBook() *FeedbackBook {
	return &FeedbackBook{latest: map[string]model.ValveFeedback{}, byToken: map[string][]model.ValveFeedback{}}
}

func (b *FeedbackBook) Record(feedback model.ValveFeedback) error {
	if feedback.FeedbackID == "" || feedback.AlignmentToken == "" || feedback.ValveID == "" || feedback.ObservedAt.IsZero() {
		return fmt.Errorf("feedback identity is incomplete")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// Key the latest observation by alignment token AND valve so that a late
	// receipt from a previous (timed-out) alignment cannot occupy the "latest"
	// slot for a valve and leak into the next alignment attempt. Per-token
	// ordering is still enforced within each alignment's own valve combination.
	key := feedback.AlignmentToken + "|" + feedback.ValveID
	if existing, ok := b.latest[key]; ok && !feedback.ObservedAt.After(existing.ObservedAt) {
		return fmt.Errorf("feedback does not advance valve observation")
	}
	b.latest[key] = feedback
	b.byToken[feedback.AlignmentToken] = append(b.byToken[feedback.AlignmentToken], feedback)
	b.accepted++
	return nil
}

func (b *FeedbackBook) Count() int {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.accepted
}
