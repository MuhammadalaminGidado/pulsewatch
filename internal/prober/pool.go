package prober

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Job is a single probe to execute.
type Job struct {
	Target Target
	// Manual marks a probe requested through the Check now endpoint.
	Manual bool
}

// Pool is a bounded worker pool that executes probe jobs. It guarantees at
// most Workers checks run concurrently.
type Pool struct {
	workers int
	jobs    chan Job
	checker *Checker
	store   *Store
	logger  *slog.Logger
	onDone  func(uuid.UUID)
	wg      sync.WaitGroup
	// ctx is the lifecycle context passed to Start; in-flight probes and
	// result writes are cancelled with it so shutdown does not wait for slow
	// endpoints to hit their per-check timeout.
	ctx context.Context
}

// NewPool creates a Pool. onDone, if non-nil, is called once per job after its
// result has been recorded (or recording failed).
func NewPool(workers int, checker *Checker, store *Store, logger *slog.Logger, onDone func(uuid.UUID)) *Pool {
	if workers < 1 {
		workers = 1
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Pool{
		workers: workers,
		jobs:    make(chan Job, workers),
		checker: checker,
		store:   store,
		logger:  logger,
		onDone:  onDone,
		ctx:     context.Background(),
	}
}

// Capacity returns the maximum number of concurrent checks.
func (p *Pool) Capacity() int { return p.workers }

// Start launches the worker goroutines. They exit when ctx is cancelled and
// in-flight work completes.
func (p *Pool) Start(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	p.ctx = ctx
	for i := 0; i < p.workers; i++ {
		p.wg.Add(1)
		go func(worker int) {
			defer p.wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case job := <-p.jobs:
					p.execute(job)
				}
			}
		}(i)
	}
}

// Enqueue submits a job without blocking. It returns false if the queue is
// full or the pool is not running.
func (p *Pool) Enqueue(job Job) bool {
	select {
	case p.jobs <- job:
		return true
	default:
		return false
	}
}

// Wait blocks until all workers have exited. Call after cancelling the context
// passed to Start.
func (p *Pool) Wait() { p.wg.Wait() }

func (p *Pool) execute(job Job) {
	if p.onDone != nil {
		defer p.onDone(job.Target.ID)
	}

	timeout := time.Duration(job.Target.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	checkCtx, cancel := context.WithTimeout(p.ctx, timeout)
	res := p.checker.Check(checkCtx, job.Target)
	cancel()
	res.Manual = job.Manual

	recordCtx, cancelRecord := context.WithTimeout(p.ctx, 10*time.Second)
	defer cancelRecord()
	if err := p.store.RecordResult(recordCtx, res); err != nil {
		p.logger.Error("record check result failed", "monitor_id", job.Target.ID, "err", err)
	}
}
