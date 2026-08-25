package manifold

import (
	"fmt"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type RecoveryState struct {
	Leases []model.RouteLease `json:"leases"`
	Routes []Route            `json:"routes"`
}

func (m *LeaseManager) Restore(leases []model.RouteLease, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	staged := map[string]model.RouteLease{}
	fences := map[string]uint64{}
	counts := map[string]int{}
	for _, lease := range leases {
		if err := lease.Validate(); err != nil {
			return err
		}
		if _, ok := m.capacity[lease.RouteID]; !ok {
			return fmt.Errorf("recovered lease references unknown route %s", lease.RouteID)
		}
		if !lease.Active(now) {
			continue
		}
		counts[lease.RouteID]++
		if counts[lease.RouteID] > m.capacity[lease.RouteID] {
			return fmt.Errorf("recovered route %s exceeds capacity", lease.RouteID)
		}
		staged[lease.ID] = lease
		if lease.FencingToken > fences[lease.RouteID] {
			fences[lease.RouteID] = lease.FencingToken
		}
	}
	m.leases = staged
	for routeID, fence := range fences {
		if fence > m.fences[routeID] {
			m.fences[routeID] = fence
		}
	}
	return nil
}

func (p *RoutePlanner) Restore(routes []Route) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	staged := make(map[string]Route, len(p.routes))
	for routeID, current := range p.routes {
		staged[routeID] = current
	}
	for _, route := range routes {
		if _, ok := staged[route.ID]; !ok {
			return fmt.Errorf("recovered route %s is unknown", route.ID)
		}
		if !validRouteState(route.State) {
			return fmt.Errorf("recovered route %s has invalid state", route.ID)
		}
		if route.State != RouteIsolated && (route.OwnerID == "" || route.FencingToken == 0) {
			return fmt.Errorf("active recovered route %s lacks ownership", route.ID)
		}
		staged[route.ID] = route
	}
	p.routes = staged
	return nil
}

func validRouteState(state RouteState) bool {
	switch state {
	case RouteIsolated, RouteAligning, RouteOpen, RouteClosing:
		return true
	default:
		return false
	}
}
