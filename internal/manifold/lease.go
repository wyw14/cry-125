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
	pending  int
	ready    chan struct{}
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
		ready:    make(chan struct{}),
	}, nil
}

func (m *LeaseManager) Acquire(routeID, ownerID, cavernID string, direction model.RouteDirection, ttl time.Duration, now time.Time) (model.RouteLease, error) {
	if ownerID == "" || cavernID == "" {
		return model.RouteLease{}, fmt.Errorf("owner and cavern are required")
	}
	if ttl <= 0 {
		return model.RouteLease{}, fmt.Errorf("lease ttl must be positive")
	}
	m.mu.Lock()
	capacity, ok := m.capacity[routeID]
	if !ok {
		m.mu.Unlock()
		return model.RouteLease{}, fmt.Errorf("route %s does not exist", routeID)
	}
	active := m.activeForRouteLocked(routeID, now)
	if len(active) >= capacity {
		m.mu.Unlock()
		return model.RouteLease{}, fmt.Errorf("route %s is occupied", routeID)
	}
	m.pending++
	if m.pending == 2 {
		close(m.ready)
	}
	ready := m.ready
	m.mu.Unlock()
	<-ready
	m.mu.Lock()
	defer m.mu.Unlock()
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
