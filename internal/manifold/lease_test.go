package manifold

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

// TestAcquireRejectsConcurrentRivalOnSameRoute reproduces the parallel
// double-occupancy defect: two operations (a charge/in request and a
// discharge/out request) arrive on the same millisecond for a capacity-1 route
// that may only belong to one operation. Exactly one must win the lease; the
// other must be rejected so the manifold never reports two owners with opposing
// valve directions on the same header.
func TestAcquireRejectsConcurrentRivalOnSameRoute(t *testing.T) {
	const routeID = "main-header"
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	ttl := 5 * time.Minute

	// One shared manager models the real manifold: all rivals contend for the
	// same capacity-1 header. (Each goroutine using its own manager would be 50
	// isolated managers that trivially each succeed and would prove nothing.)
	mgr, err := NewLeaseManager(map[string]int{routeID: 1})
	if err != nil {
		t.Fatalf("NewLeaseManager: %v", err)
	}

	const rivals = 50
	// Each operation requests the same route at the same instant; half inject
	// (RouteIn) and half discharge (RouteOut).
	type result struct {
		ownerID   string
		direction model.RouteDirection
		lease     model.RouteLease
		err       error
	}
	results := make([]result, rivals)
	var wg sync.WaitGroup
	wg.Add(rivals)

	// A closed start gate makes all goroutines race for Acquire at once,
	// maximising the chance two collide inside the old check-then-act window.
	start := make(chan struct{})
	for i := 0; i < rivals; i++ {
		i := i
		direction := model.RouteIn
		if i%2 == 1 {
			direction = model.RouteOut
		}
		ownerID := fmt.Sprintf("op-%d", i)
		go func() {
			defer wg.Done()
			<-start
			lease, err := mgr.Acquire(routeID, ownerID, "cavern-1", direction, ttl, now)
			results[i] = result{ownerID: ownerID, direction: direction, lease: lease, err: err}
		}()
	}
	close(start)
	wg.Wait()

	var winners []result
	for _, r := range results {
		if r.err == nil {
			winners = append(winners, r)
		}
	}
	if len(winners) != 1 {
		owners := make([]string, 0, len(winners))
		directions := make([]model.RouteDirection, 0, len(winners))
		for _, w := range winners {
			owners = append(owners, w.ownerID)
			directions = append(directions, w.direction)
		}
		t.Fatalf("expected exactly one lease holder for capacity-1 route, got %d (owners=%v directions=%v)",
			len(winners), owners, directions)
	}

	w := winners[0]
	if w.lease.OwnerID == "" || w.lease.RouteID != routeID {
		t.Fatalf("winning lease malformed: %+v", w.lease)
	}

	// Every loser must have been rejected with an occupancy error, never a
	// silent second lease.
	for _, r := range results {
		if r.err == nil {
			continue
		}
		if !strings.Contains(r.err.Error(), "occupied") {
			t.Fatalf("unexpected rejection reason %q for %s", r.err, r.ownerID)
		}
	}
}

// TestAcquireHonoursCapacityForSharedRoute confirms the capacity-2 route still
// admits two concurrent owners but rejects the third, so the fix did not
// collapse shared (multi-capacity) headers to one.
func TestAcquireHonoursCapacityForSharedRoute(t *testing.T) {
	const routeID = "emergency-header"
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	ttl := 5 * time.Minute

	mgr, err := NewLeaseManager(map[string]int{routeID: 2})
	if err != nil {
		t.Fatalf("NewLeaseManager: %v", err)
	}
	if _, err := mgr.Acquire(routeID, "op-a", "cavern-1", model.RouteIn, ttl, now); err != nil {
		t.Fatalf("first acquire failed: %v", err)
	}
	if _, err := mgr.Acquire(routeID, "op-b", "cavern-1", model.RouteOut, ttl, now); err != nil {
		t.Fatalf("second acquire failed: %v", err)
	}
	if _, err := mgr.Acquire(routeID, "op-c", "cavern-1", model.RouteIn, ttl, now); err == nil {
		t.Fatalf("third acquire on capacity-2 route should have failed")
	}
}
