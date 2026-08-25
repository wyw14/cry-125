package journal

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wyw14/cry-125/internal/model"
)

type Event struct {
	model.EventIdentity
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

type Store struct {
	mu      sync.Mutex
	segment string
}

func NewStore(root string) (*Store, error) {
	if root == "" {
		return nil, fmt.Errorf("journal root is required")
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, fmt.Errorf("create journal root: %w", err)
	}
	return &Store{segment: filepath.Join(root, "events.jsonl")}, nil
}

func (s *Store) Append(operationID string, generation uint64, kind string, value any, now time.Time) (Event, error) {
	if kind == "" {
		return Event{}, fmt.Errorf("event kind is required")
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return Event{}, fmt.Errorf("encode event payload: %w", err)
	}
	event := Event{
		EventIdentity: model.NewEventIdentity(operationID, generation, now),
		Kind:          kind,
		Payload:       payload,
	}
	if err := event.EventIdentity.Validate(); err != nil {
		return Event{}, err
	}
	line, err := json.Marshal(event)
	if err != nil {
		return Event{}, fmt.Errorf("encode event: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := os.OpenFile(s.segment, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return Event{}, fmt.Errorf("open event segment: %w", err)
	}
	if _, err := file.Write(append(line, '\n')); err != nil {
		file.Close()
		return Event{}, fmt.Errorf("append event: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return Event{}, fmt.Errorf("sync event: %w", err)
	}
	if err := file.Close(); err != nil {
		return Event{}, fmt.Errorf("close event segment: %w", err)
	}
	return event, nil
}

func (s *Store) Events() ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, err := os.Open(s.segment)
	if os.IsNotExist(err) {
		return []Event{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open event segment: %w", err)
	}
	defer file.Close()
	var events []Event
	scanner := bufio.NewScanner(file)
	buffer := make([]byte, 64*1024)
	scanner.Buffer(buffer, 4*1024*1024)
	for scanner.Scan() {
		var event Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return nil, fmt.Errorf("decode event: %w", err)
		}
		if err := event.EventIdentity.Validate(); err != nil {
			return nil, fmt.Errorf("validate event: %w", err)
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan events: %w", err)
	}
	return events, nil
}
