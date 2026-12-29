package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MuhammadalaminGidado/pulsewatch/internal/config"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/db"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/httpapi"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/incidents"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/prober"
	"github.com/MuhammadalaminGidado/pulsewatch/internal/snapshots"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg := config.Load()

	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(signalCtx)
	defer cancel()

	startCtx, cancelStart := context.WithTimeout(ctx, 30*time.Second)
	defer cancelStart()

	pool, err := db.Connect(startCtx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	if err := db.Migrate(startCtx, pool); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	logger.Info("migrations applied")

	// Wire and start the prober: bounded worker pool + scheduler.
	proberStore := prober.NewStore(pool)
	incidentProcessor := incidents.NewProcessor(cfg.FailureThreshold, cfg.SuccessThreshold)
	snapshotStore := snapshots.NewStore(pool)
	proberStore.AfterCheck = func(ctx context.Context, tx pgx.Tx, res prober.CheckResult) error {
		if err := incidentProcessor.AfterCheck(ctx, tx, res); err != nil {
			return err
		}
		return snapshotStore.RefreshMonitor(ctx, tx, res.MonitorID, res.CheckedAt)
	}
	checker := prober.NewChecker()
	var scheduler *prober.Scheduler
	workerPool := prober.NewPool(cfg.WorkerCount, checker, proberStore, logger, func(id uuid.UUID) {
		scheduler.Release(id)
	})
	scheduler = prober.NewScheduler(proberStore, workerPool, logger)

	workerPool.Start(ctx)
	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		scheduler.Run(ctx)
	}()
	logger.Info("prober started", "workers", cfg.WorkerCount)

	apiServer := httpapi.New(pool, cfg, httpapi.WithCheckTrigger(scheduler.Trigger))
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	var serveErr error
	select {
	case serveErr = <-errCh:
		if serveErr != nil {
			serveErr = fmt.Errorf("http server: %w", serveErr)
		}
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	cancel() // stop scheduler + workers from accepting new jobs

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil && serveErr == nil {
		serveErr = fmt.Errorf("shutdown: %w", err)
	}

	<-schedulerDone
	workerPool.Wait()
	if serveErr != nil {
		return serveErr
	}
	return nil
}
