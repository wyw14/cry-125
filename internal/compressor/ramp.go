package compressor

import (
	"context"
	"fmt"
	"sync"
	"time"
)

type StageCommand struct {
	OperationID string    `json:"operation_id"`
	Generation  uint64    `json:"generation"`
	Stage       int       `json:"stage"`
	SpeedRPM    int       `json:"speed_rpm"`
	IssuedAt    time.Time `json:"issued_at"`
}

type StageSink interface {
	ApplyStage(StageCommand) error
}

type RampSnapshot struct {
	OperationID string `json:"operation_id"`
	Generation  uint64 `json:"generation"`
	Stage       int    `json:"stage"`
	Running     bool   `json:"running"`
	Cancelled   bool   `json:"cancelled"`
}

type runningRamp struct {
	snapshot RampSnapshot
	cancel   context.CancelFunc
	done     chan struct{}
}

type RampController struct {
	mu      sync.Mutex
	sink    StageSink
	running map[string]*runningRamp
}

func NewRampController(sink StageSink) (*RampController, error) {
	if sink == nil {
		return nil, fmt.Errorf("ramp stage sink is required")
	}
	return &RampController{sink: sink, running: map[string]*runningRamp{}}, nil
}

func (r *RampController) Start(parent context.Context, operationID string, generation uint64, speeds []int, interval time.Duration) error {
	if operationID == "" || generation == 0 || len(speeds) == 0 || interval <= 0 {
		return fmt.Errorf("ramp inputs are incomplete")
	}
	for _, speed := range speeds {
		if speed <= 0 {
			return fmt.Errorf("ramp speed must be positive")
		}
	}
	r.mu.Lock()
	if _, exists := r.running[operationID]; exists {
		r.mu.Unlock()
		return fmt.Errorf("operation already has a ramp")
	}
	ctx, cancel := context.WithCancel(parent)
	active := &runningRamp{
		snapshot: RampSnapshot{OperationID: operationID, Generation: generation, Running: true},
		cancel:   cancel,
		done:     make(chan struct{}),
	}
	r.running[operationID] = active
	r.mu.Unlock()
	go r.run(ctx, active, append([]int(nil), speeds...), interval)
	return nil
}

func (r *RampController) run(ctx context.Context, active *runningRamp, speeds []int, interval time.Duration) {
	defer close(active.done)
	for index, speed := range speeds {
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			r.finish(active, true)
			return
		case now := <-timer.C:
			command := StageCommand{OperationID: active.snapshot.OperationID, Generation: active.snapshot.Generation, Stage: index + 1, SpeedRPM: speed, IssuedAt: now.UTC()}
			if err := r.sink.ApplyStage(command); err != nil {
				r.finish(active, true)
				return
			}
			r.mu.Lock()
			active.snapshot.Stage = index + 1
			r.mu.Unlock()
		}
	}
	r.finish(active, false)
}

func (r *RampController) finish(active *runningRamp, cancelled bool) {
	r.mu.Lock()
	active.snapshot.Running = false
	active.snapshot.Cancelled = cancelled
	r.mu.Unlock()
}

func (r *RampController) Cancel(operationID string) (RampSnapshot, error) {
	r.mu.Lock()
	active, ok := r.running[operationID]
	if !ok {
		r.mu.Unlock()
		return RampSnapshot{}, fmt.Errorf("operation has no ramp")
	}
	active.cancel()
	done := active.done
	r.mu.Unlock()
	<-done
	r.mu.Lock()
	snapshot := active.snapshot
	delete(r.running, operationID)
	r.mu.Unlock()
	return snapshot, nil
}
