package manifold

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type LeaseManager struct {
	mu       sync.Mutex
	leases   map[string]model.RouteLease
	fences   map[string]uint64
	capacity map[string]int
}

func NewLeaseManager(routes map[string]int) (*LeaseManager, error) {
	if len(routes) == 0 {
		return nil, fmt.Errorf("at least one manifold route is required")
	}
	copy := make(map[string]int, len(routes))
	for routeID, capacity := range routes {
		if routeID == "" || capacity <= 0 {
			return nil, fmt.Errorf("route id and capacity must be valid")
		}
		copy[routeID] = capacity
	}
	return &LeaseManager{
		leases:   map[string]model.RouteLease{},
		fences:   map[string]uint64{},
		capacity: copy,
	}, nil
}

// Acquire reserves a route lease for an operation. The capacity check and the
// lease insertion are performed atomically under m.mu so that two concurrent
// acquisitions of a capacity-1 route (e.g. a charge request and a discharge
// request arriving in the same millisecond) cannot both succeed: the first
// caller records its lease while holding the lock, and the second caller
// observes the now-occupied route and fails. A route may only be owned by a
// single operation at a time.
func (m *LeaseManager) Acquire(routeID, ownerID, cavernID string, direction model.RouteDirection, ttl time.Duration, now time.Time) (model.RouteLease, error) {
	if ownerID == "" || cavernID == "" {
		return model.RouteLease{}, fmt.Errorf("owner and cavern are required")
	}
	if ttl <= 0 {
		return model.RouteLease{}, fmt.Errorf("lease ttl must be positive")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	capacity, ok := m.capacity[routeID]
	if !ok {
		return model.RouteLease{}, fmt.Errorf("route %s does not exist", routeID)
	}
	active := m.activeForRouteLocked(routeID, now)
	if len(active) >= capacity {
		return model.RouteLease{}, fmt.Errorf("route %s is occupied", routeID)
	}
	m.fences[routeID]++
	lease := model.NewRouteLease(routeID, ownerID, cavernID, direction, m.fences[routeID], now, ttl)
	if err := lease.Validate(); err != nil {
		return model.RouteLease{}, err
	}
	m.leases[lease.ID] = lease
	return lease, nil
}

func (m *LeaseManager) Release(leaseID, ownerID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	lease, ok := m.leases[leaseID]
	if !ok {
		return fmt.Errorf("lease does not exist")
	}
	if lease.OwnerID != ownerID {
		return fmt.Errorf("lease owner mismatch")
	}
	delete(m.leases, leaseID)
	return nil
}

func (m *LeaseManager) Snapshot(now time.Time) []model.RouteLease {
	m.mu.Lock()
	defer m.mu.Unlock()
	items := make([]model.RouteLease, 0, len(m.leases))
	for id, lease := range m.leases {
		if !lease.Active(now) {
			delete(m.leases, id)
			continue
		}
		items = append(items, lease)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].RouteID == items[j].RouteID {
			return items[i].FencingToken < items[j].FencingToken
		}
		return items[i].RouteID < items[j].RouteID
	})
	return items
}

func (m *LeaseManager) activeForRouteLocked(routeID string, now time.Time) []model.RouteLease {
	items := []model.RouteLease{}
	for id, lease := range m.leases {
		if !lease.Active(now) {
			delete(m.leases, id)
			continue
		}
		if lease.RouteID == routeID {
			items = append(items, lease)
		}
	}
	return items
}
