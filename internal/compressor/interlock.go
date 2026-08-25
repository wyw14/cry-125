package compressor

import (
	"fmt"
	"sync"
	"time"
)

type Interlock struct {
	mu        sync.RWMutex
	blocked   bool
	reason    string
	revision  uint64
	updatedAt time.Time
}

func NewInterlock() *Interlock {
	return &Interlock{blocked: true, reason: "startup recovery pending"}
}

func (i *Interlock) Block(reason string, now time.Time) error {
	if reason == "" {
		return fmt.Errorf("interlock reason is required")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.blocked = true
	i.reason = reason
	i.revision++
	i.updatedAt = now.UTC()
	return nil
}

func (i *Interlock) Clear(reason string, now time.Time) error {
	if reason == "" {
		return fmt.Errorf("clear evidence is required")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.blocked = false
	i.reason = reason
	i.revision++
	i.updatedAt = now.UTC()
	return nil
}

func (i *Interlock) Status() (bool, string, uint64, time.Time) {
	i.mu.RLock()
	defer i.mu.RUnlock()
	return i.blocked, i.reason, i.revision, i.updatedAt
}

func (i *Interlock) RequireClear() error {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.blocked {
		return fmt.Errorf("compressor interlock is blocked: %s", i.reason)
	}
	return nil
}
