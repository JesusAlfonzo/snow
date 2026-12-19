package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"

	"snow/backend/db/sqlc"
	"snow/backend/internal/config"
	"snow/backend/internal/services"
	"snow/backend/internal/workers"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbPool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to create postgres connection pool", "error", err)
		os.Exit(1)
	}
	defer dbPool.Close()

	if err := dbPool.Ping(ctx); err != nil {
		logger.Warn("postgres not reachable on worker startup", "error", err)
	}

	redisOpt := asynq.RedisClientOpt{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	}

	queries := sqlc.New(dbPool)
	txRunner := services.NewPGXTxRunner(dbPool)
	subscriptionService := services.NewSubscriptionService(queries, txRunner)
	subscriptionsWorker := workers.NewSubscriptionsWorker(subscriptionService, logger)

	srv := asynq.NewServer(
		redisOpt,
		asynq.Config{
			Concurrency: 5,
			Queues: map[string]int{
				"critical": 6,
				"default":  3,
				"low":      1,
			},
		},
	)

	mux := asynq.NewServeMux()
	workers.RegisterHandlers(mux, subscriptionsWorker)

	scheduler := asynq.NewScheduler(
		redisOpt,
		&asynq.SchedulerOpts{
			Location: time.UTC,
		},
	)

	entryID, err := scheduler.Register(cfg.SubscriptionsCron, workers.NewProcessDueSubscriptionsTask())
	if err != nil {
		logger.Error("failed to register daily subscriptions cron task", "cron", cfg.SubscriptionsCron, "error", err)
		os.Exit(1)
	}
	logger.Info("registered daily subscriptions cron task", "entry_id", entryID, "cron", cfg.SubscriptionsCron)

	errCh := make(chan error, 2)
	go func() {
		logger.Info("starting asynq worker server", "redis_addr", cfg.RedisAddr)
		if runErr := srv.Run(mux); runErr != nil {
			errCh <- runErr
		}
	}()

	go func() {
		logger.Info("starting asynq scheduler", "redis_addr", cfg.RedisAddr)
		if runErr := scheduler.Run(); runErr != nil {
			errCh <- runErr
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case runErr := <-errCh:
		logger.Error("asynq worker runtime error", "error", runErr)
		scheduler.Shutdown()
		srv.Shutdown()
		os.Exit(1)
	case sig := <-quit:
		logger.Info("shutting down asynq worker", "signal", sig.String())
		scheduler.Shutdown()
		srv.Shutdown()
		logger.Info("asynq worker stopped cleanly")
	}
}
