package prober

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

var (
	// ErrCheckInFlight is returned when a manual check is requested while the
	// same monitor already has a probe queued or running.
	ErrCheckInFlight = errors.New("check already in progress")
	// ErrQueueFull is returned when the worker queue has no free slot.
	ErrQueueFull = errors.New("check queue is full")
)

// Scheduler periodically claims due monitors and dispatches bounded probe jobs
// to a Pool. It never has more checks in flight than the pool capacity and
// never schedules the same monitor twice concurrently.
type Scheduler struct {
	store *Store
	pool  *Pool
	log   *slog.Logger

	tick  time.Duration
	now   func() time.Time
	mu    sync.Mutex
	inFly map[uuid.UUID]struct{}
}

// NewScheduler builds a Scheduler with a one-second tick.
func NewScheduler(store *Store, pool *Pool, logger *slog.Logger) *Scheduler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Scheduler{
		store: store,
		pool:  pool,
		log:   logger,
		tick:  time.Second,
		now:   time.Now,
		inFly: make(map[uuid.UUID]struct{}),
	}
}

// Run ticks until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.tick)
	defer ticker.Stop()

	s.RunOnce(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.RunOnce(ctx)
		}
	}
}

// RunOnce claims as many due monitors as there are free worker slots and
// enqueues them.
func (s *Scheduler) RunOnce(ctx context.Context) {
	s.mu.Lock()
	slots := s.pool.Capacity() - len(s.inFly)
	s.mu.Unlock()
	if slots <= 0 {
		return
	}

	targets, err := s.store.ClaimDue(ctx, s.now(), slots)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("claim due monitors failed", "err", err)
		}
		return
	}
	if len(targets) == 0 {
		return
	}

	for _, t := range targets {
		s.mu.Lock()
		if _, busy := s.inFly[t.ID]; busy {
			s.mu.Unlock()
			continue
		}
		s.inFly[t.ID] = struct{}{}
		s.mu.Unlock()

		if !s.pool.Enqueue(Job{Target: t}) {
			s.Release(t.ID)
		}
	}
}

// Trigger enqueues an immediate manual probe for monitorID. It participates in
// the same in-flight dedupe and bounded worker pool as scheduled probes, so a
// monitor is never checked twice concurrently.
func (s *Scheduler) Trigger(ctx context.Context, monitorID uuid.UUID) error {
	target, err := s.store.TargetByID(ctx, monitorID)
	if err != nil {
		return err
	}

	s.mu.Lock()
	if _, busy := s.inFly[monitorID]; busy {
		s.mu.Unlock()
		return ErrCheckInFlight
	}
	s.inFly[monitorID] = struct{}{}
	s.mu.Unlock()

	if !s.pool.Enqueue(Job{Target: target, Manual: true}) {
		s.Release(monitorID)
		return ErrQueueFull
	}
	return nil
}

// Release marks a monitor as no longer in flight. It is wired as the Pool's
// onDone callback.
func (s *Scheduler) Release(id uuid.UUID) {
	s.mu.Lock()
	delete(s.inFly, id)
	s.mu.Unlock()
}

// InFlight returns the number of checks currently scheduled or running.
func (s *Scheduler) InFlight() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.inFly)
}
