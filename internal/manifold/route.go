package manifold

import (
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type RouteState string

const (
	RouteIsolated RouteState = "isolated"
	RouteAligning RouteState = "aligning"
	RouteOpen     RouteState = "open"
	RouteClosing  RouteState = "closing"
)

type Route struct {
	ID             string               `json:"id"`
	State          RouteState           `json:"state"`
	Direction      model.RouteDirection `json:"direction"`
	OwnerID        string               `json:"owner_id,omitempty"`
	AlignmentToken string               `json:"alignment_token,omitempty"`
	FencingToken   uint64               `json:"fencing_token"`
	UpdatedAt      time.Time            `json:"updated_at"`
}

type RoutePlanner struct {
	mu     sync.RWMutex
	routes map[string]Route
}

func NewRoutePlanner(routeIDs []string, now time.Time) (*RoutePlanner, error) {
	if len(routeIDs) == 0 {
		return nil, fmt.Errorf("route ids are required")
	}
	routes := make(map[string]Route, len(routeIDs))
	for _, routeID := range routeIDs {
		if routeID == "" {
			return nil, fmt.Errorf("route id cannot be empty")
		}
		if _, exists := routes[routeID]; exists {
			return nil, fmt.Errorf("duplicate route %s", routeID)
		}
		routes[routeID] = Route{ID: routeID, State: RouteIsolated, UpdatedAt: now.UTC()}
	}
	return &RoutePlanner{routes: routes}, nil
}

func (p *RoutePlanner) BeginAlignment(lease model.RouteLease, alignmentToken string, now time.Time) (Route, error) {
	if err := lease.Validate(); err != nil {
		return Route{}, err
	}
	if alignmentToken == "" {
		return Route{}, fmt.Errorf("alignment token is required")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	route, ok := p.routes[lease.RouteID]
	if !ok {
		return Route{}, fmt.Errorf("route %s does not exist", lease.RouteID)
	}
	if route.State != RouteIsolated {
		return Route{}, fmt.Errorf("route %s is not isolated", lease.RouteID)
	}
	route.State = RouteAligning
	route.Direction = lease.Direction
	route.OwnerID = lease.OwnerID
	route.AlignmentToken = alignmentToken
	route.FencingToken = lease.FencingToken
	route.UpdatedAt = now.UTC()
	p.routes[route.ID] = route
	return route, nil
}

func (p *RoutePlanner) MarkOpen(routeID, alignmentToken string, fence uint64, now time.Time) (Route, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	route, ok := p.routes[routeID]
	if !ok {
		return Route{}, fmt.Errorf("route does not exist")
	}
	if route.State != RouteAligning || route.AlignmentToken != alignmentToken {
		return Route{}, fmt.Errorf("route alignment identity mismatch")
	}
	if route.FencingToken != fence {
		return Route{}, fmt.Errorf("route fencing token mismatch")
	}
	route.State = RouteOpen
	route.UpdatedAt = now.UTC()
	p.routes[routeID] = route
	return route, nil
}

func (p *RoutePlanner) BeginClose(routeID, ownerID string, now time.Time) (Route, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	route, ok := p.routes[routeID]
	if !ok || route.OwnerID != ownerID {
		return Route{}, fmt.Errorf("route ownership mismatch")
	}
	route.State = RouteClosing
	route.UpdatedAt = now.UTC()
	p.routes[routeID] = route
	return route, nil
}

func (p *RoutePlanner) FinishClose(routeID, ownerID string, now time.Time) (Route, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	route, ok := p.routes[routeID]
	if !ok || route.OwnerID != ownerID || route.State != RouteClosing {
		return Route{}, fmt.Errorf("route is not closing for owner")
	}
	route = Route{ID: routeID, State: RouteIsolated, UpdatedAt: now.UTC(), FencingToken: route.FencingToken}
	p.routes[routeID] = route
	return route, nil
}

func (p *RoutePlanner) Routes() []Route {
	p.mu.RLock()
	defer p.mu.RUnlock()
	items := make([]Route, 0, len(p.routes))
	for _, route := range p.routes {
		items = append(items, route)
	}
	return items
}
