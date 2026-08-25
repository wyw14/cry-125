package site

import (
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type Site struct {
	model.Identity
	Name      string   `json:"name"`
	CavernIDs []string `json:"cavern_ids"`
}

func NewSite(name string, now time.Time) Site {
	return Site{Identity: model.NewIdentity(now), Name: name, CavernIDs: []string{}}
}

type Registry struct {
	mu      sync.RWMutex
	site    Site
	caverns map[string]model.Cavern
}

func NewRegistry(name string, now time.Time) *Registry {
	return &Registry{site: NewSite(name, now), caverns: map[string]model.Cavern{}}
}

func (r *Registry) AddCavern(name string, now time.Time) (model.Cavern, error) {
	if name == "" {
		return model.Cavern{}, fmt.Errorf("cavern name is required")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cavern := range r.caverns {
		if cavern.Name == name {
			return model.Cavern{}, fmt.Errorf("cavern %q already exists", name)
		}
	}
	cavern := model.NewCavern(name, r.site.ID, now)
	r.caverns[cavern.ID] = cavern
	r.site.CavernIDs = append(r.site.CavernIDs, cavern.ID)
	r.site.Identity = r.site.Identity.Next(now)
	return cavern, nil
}

func (r *Registry) Cavern(id string) (model.Cavern, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cavern, ok := r.caverns[id]
	return cavern, ok
}

func (r *Registry) UpdateCavern(cavern model.Cavern) error {
	if err := cavern.Validate(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.caverns[cavern.ID]; !ok {
		return fmt.Errorf("cavern %s is not registered", cavern.ID)
	}
	r.caverns[cavern.ID] = cavern
	return nil
}

func (r *Registry) Caverns() []model.Cavern {
	r.mu.RLock()
	defer r.mu.RUnlock()
	items := make([]model.Cavern, 0, len(r.caverns))
	for _, cavern := range r.caverns {
		items = append(items, cavern)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Name < items[j].Name })
	return items
}

func (r *Registry) Site() Site {
	r.mu.RLock()
	defer r.mu.RUnlock()
	copy := r.site
	copy.CavernIDs = append([]string(nil), r.site.CavernIDs...)
	return copy
}
