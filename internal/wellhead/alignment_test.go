package wellhead

import (
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

// TestAlignmentRetryRejectsStaleReceipt reproduces the wellhead alignment feedback
// mismatch: the first alignment times out waiting for the main-valve open receipt,
// and a retry must not complete on the first attempt's late/stale receipt. Each
// alignment must wait for its own complete valve combination.
func TestAlignmentRetryRejectsStaleReceipt(t *testing.T) {
	aligner := NewAligner()
	book := NewFeedbackBook()
	operationID := "op-alignment-retry"
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)
	required := map[string]model.ValvePosition{
		"main-valve":  model.ValveOpen,
		"check-valve": model.ValveOpen,
	}

	// --- First alignment (token A): check-valve arrives on time, main-valve is late.
	const timeout = 200 * time.Millisecond
	first, err := aligner.Begin(operationID, 1, required, timeout, now)
	if err != nil {
		t.Fatalf("begin first alignment: %v", err)
	}
	tokenA := first.Token

	// check-valve receipt arrives within the deadline.
	checkFB := model.NewValveFeedback(tokenA, "check-valve", model.ValveOpen, now.Add(10*time.Millisecond))
	if _, err := aligner.Accept(operationID, checkFB, now.Add(10*time.Millisecond)); err != nil {
		t.Fatalf("accept first check-valve: %v", err)
	}

	// The main-valve open receipt only arrives AFTER the first alignment deadline.
	late := now.Add(timeout + 50*time.Millisecond)
	mainFBA := model.NewValveFeedback(tokenA, "main-valve", model.ValveOpen, late)
	if _, err := aligner.Accept(operationID, mainFBA, late); err == nil {
		t.Fatalf("first alignment should have timed out, got success")
	}

	// --- Second alignment (token B): a fresh attempt for the same operation.
	second, err := aligner.Begin(operationID, 1, required, timeout, late)
	if err != nil {
		t.Fatalf("begin second alignment: %v", err)
	}
	tokenB := second.Token
	if tokenB == tokenA {
		t.Fatalf("retry must mint a new alignment token")
	}

	// Replay the first attempt's late main-valve receipt (carrying token A) against
	// the second alignment. It must be rejected, never retagged onto token B.
	if _, err := aligner.Accept(operationID, mainFBA, late.Add(time.Millisecond)); err == nil {
		t.Fatalf("retry accepted a stale main-valve receipt from the first alignment")
	}

	// Even after the stale replay, the second alignment must still be waiting — it has
	// not yet seen its own complete valve combination.
	current := book // feedback book is not consulted by Accept; the guard is token-based
	_ = current
	if _, err := aligner.Accept(operationID,
		model.NewValveFeedback(tokenB, "main-valve", model.ValveOpen, late.Add(2*time.Millisecond)),
		late.Add(2*time.Millisecond)); err != nil {
		t.Fatalf("accept second main-valve: %v", err)
	}
	// Still waiting on check-valve for the second alignment: the second alignment is NOT complete.
	if _, err := aligner.Accept(operationID,
		model.NewValveFeedback(tokenB, "check-valve", model.ValveOpen, late.Add(3*time.Millisecond)),
		late.Add(3*time.Millisecond)); err != nil {
		t.Fatalf("accept second check-valve: %v", err)
	}

	// Verify the first alignment is archived as expired and the second as complete.
	archivedFirst, ok := aligner.archived[tokenA]
	if !ok {
		t.Fatalf("first alignment was not archived")
	}
	if archivedFirst.State != AlignmentExpired {
		t.Fatalf("first alignment archived state = %q, want expired", archivedFirst.State)
	}
	archivedSecond, ok := aligner.archived[tokenB]
	if !ok {
		t.Fatalf("second alignment was not archived")
	}
	if archivedSecond.State != AlignmentComplete {
		t.Fatalf("second alignment archived state = %q, want complete", archivedSecond.State)
	}
}

// TestFeedbackBookRecordIsolatesLateReceipt verifies that a late receipt from a
// previous alignment does not occupy the "latest" slot for a valve and therefore
// cannot leak into a subsequent alignment's observations.
func TestFeedbackBookRecordIsolatesLateReceipt(t *testing.T) {
	book := NewFeedbackBook()
	now := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)

	tokenA := "token-a"
	tokenB := "token-b"

	// Late main-valve receipt from alignment A.
	fbA := model.NewValveFeedback(tokenA, "main-valve", model.ValveOpen, now.Add(1*time.Second))
	if err := book.Record(fbA); err != nil {
		t.Fatalf("record first receipt: %v", err)
	}

	// A fresh main-valve receipt for alignment B must be accepted independently:
	// the per-valve latest slot is keyed by alignment token, so B is not blocked by A.
	fbB := model.NewValveFeedback(tokenB, "main-valve", model.ValveOpen, now)
	if err := book.Record(fbB); err != nil {
		t.Fatalf("record second receipt: %v", err)
	}

	// Replaying A's receipt again must be rejected as non-advancing for its own token.
	if err := book.Record(fbA); err == nil {
		t.Fatalf("replayed receipt for alignment A should not advance")
	}

	if got := book.Count(); got != 2 {
		t.Fatalf("feedback count = %d, want 2", got)
	}
}
