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
	"github.com/redis/go-redis/v9"

	"snow/backend/db/sqlc"
	"snow/backend/internal/config"
	"snow/backend/internal/services"
	"snow/backend/internal/sse"
	"snow/backend/internal/telegram"
	"snow/backend/internal/workers"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	initCtx, initCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer initCancel()

	dbPool, err := pgxpool.New(initCtx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to create postgres connection pool", "error", err)
		os.Exit(1)
	}
	defer dbPool.Close()

	if err := dbPool.Ping(initCtx); err != nil {
		logger.Warn("postgres not reachable on worker startup", "error", err)
	}

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	defer func() {
		if closeErr := redisClient.Close(); closeErr != nil {
			logger.Error("failed to close redis client", "error", closeErr)
		}
	}()

	redisOpt := asynq.RedisClientOpt{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	}

	queries := sqlc.New(dbPool)
	txRunner := services.NewPGXTxRunner(dbPool)
	stateStore := telegram.NewRedisStateStore(redisClient)

	subscriptionService := services.NewSubscriptionService(queries, txRunner)
	exchangeRateService := services.NewExchangeRateService(queries)
	transactionService := services.NewTransactionService(queries, txRunner)
	accountService := services.NewAccountService(queries)
	categoryService := services.NewCategoryService(queries)
	budgetService := services.NewBudgetService(queries)
	investmentService := services.NewInvestmentService(queries, txRunner)

	var (
		botClient  *telegram.HTTPBotClient
		botHandler *telegram.BotHandler
		notifier   workers.PendingSubscriptionNotifier
		botSender  telegram.BotSender
	)

	if cfg.TelegramBotToken != "" {
		botClient = telegram.NewHTTPBotClient(cfg.TelegramBotToken)
		botSender = botClient
		botHandler = telegram.NewBotHandler(
			botClient,
			stateStore,
			queries,
			transactionService,
			exchangeRateService,
			accountService,
			categoryService,
			logger,
		)
		botHandler.SetAlertHooks(budgetService, sse.NewRedisPublisher(redisClient))
		botHandler.SetInvestmentService(investmentService)
		notifier = botHandler
	} else {
		logger.Info("TELEGRAM_BOT_TOKEN not set; running worker without Telegram bot polling")
	}

	subscriptionsWorker := workers.NewSubscriptionsWorker(subscriptionService, notifier, logger)
	ratesWorker := workers.NewExchangeRatesWorker(
		exchangeRateService,
		stateStore,
		cfg.BinanceP2PURL,
		cfg.BCVRateURL,
		logger,
	)
	phase7Worker := workers.NewPhase7Worker(queries, budgetService, botSender, logger)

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
	workers.RegisterHandlers(mux, subscriptionsWorker, ratesWorker, phase7Worker)

	scheduler := asynq.NewScheduler(
		redisOpt,
		&asynq.SchedulerOpts{
			Location: time.UTC,
		},
	)

	subEntryID, err := scheduler.Register(cfg.SubscriptionsCron, workers.NewProcessDueSubscriptionsTask())
	if err != nil {
		logger.Error("failed to register daily subscriptions cron task", "cron", cfg.SubscriptionsCron, "error", err)
		os.Exit(1)
	}
	logger.Info("registered daily subscriptions cron task", "entry_id", subEntryID, "cron", cfg.SubscriptionsCron)

	ratesEntryID, err := scheduler.Register(cfg.ExchangeRatesCron, workers.NewFetchExchangeRatesTask())
	if err != nil {
		logger.Error("failed to register exchange rates cron task", "cron", cfg.ExchangeRatesCron, "error", err)
		os.Exit(1)
	}
	logger.Info("registered exchange rates cron task", "entry_id", ratesEntryID, "cron", cfg.ExchangeRatesCron)

	cardEntryID, err := scheduler.Register("0 9 * * *", workers.NewCardPaymentRemindersTask())
	if err != nil {
		logger.Error("failed to register card payment reminders cron task", "error", err)
		os.Exit(1)
	}
	logger.Info("registered card payment reminders cron task", "entry_id", cardEntryID, "cron", "0 9 * * *")

	antEntryID, err := scheduler.Register("0 20 * * 0", workers.NewWeeklyAntExpensesTask())
	if err != nil {
		logger.Error("failed to register weekly ant expenses cron task", "error", err)
		os.Exit(1)
	}
	logger.Info("registered weekly ant expenses cron task", "entry_id", antEntryID, "cron", "0 20 * * 0")

	pollCtx, pollCancel := context.WithCancel(context.Background())
	defer pollCancel()

	if botClient != nil && botHandler != nil {
		go runTelegramPolling(pollCtx, botClient, botHandler, logger)
	}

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
		pollCancel()
		scheduler.Shutdown()
		srv.Shutdown()
		os.Exit(1)
	case sig := <-quit:
		logger.Info("shutting down worker", "signal", sig.String())
		pollCancel()
		scheduler.Shutdown()
		srv.Shutdown()
		logger.Info("worker stopped cleanly")
	}
}

func runTelegramPolling(ctx context.Context, client *telegram.HTTPBotClient, handler *telegram.BotHandler, logger *slog.Logger) {
	logger.Info("starting Telegram bot long-polling loop")
	var offset int64

	for {
		select {
		case <-ctx.Done():
			logger.Info("stopping Telegram bot polling loop")
			return
		default:
		}

		updates, err := client.GetUpdates(ctx, offset, 25)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logger.Warn("telegram getUpdates failed; retrying", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}

		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
			}
			if handleErr := handler.HandleUpdate(ctx, upd); handleErr != nil {
				logger.Error("failed to handle telegram update", "update_id", upd.UpdateID, "error", handleErr)
			}
		}
	}
}
