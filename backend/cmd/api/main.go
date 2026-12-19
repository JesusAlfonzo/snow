package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"snow/backend/db"
	"snow/backend/db/sqlc"
	"snow/backend/internal/auth"
	"snow/backend/internal/config"
	"snow/backend/internal/handlers"
	"snow/backend/internal/migrate"
	"snow/backend/internal/services"
	"snow/backend/internal/sse"
	"snow/backend/internal/telegram"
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

	if err := migrate.WaitForDB(context.Background(), dbPool, 10, 2*time.Second, logger); err != nil {
		logger.Error("postgres connection failed during startup", "error", err)
		os.Exit(1)
	}

	applied, migErr := migrate.RunUp(context.Background(), dbPool, db.MigrationsFS, "migrations", logger)
	if migErr != nil && !errors.Is(migErr, migrate.ErrNoChange) {
		logger.Error("failed to apply database migrations", "error", migErr)
		os.Exit(1)
	}
	if errors.Is(migErr, migrate.ErrNoChange) {
		logger.Info("database schema is up to date")
	} else {
		logger.Info("database migrations applied successfully", "count", applied)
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

	if err := redisClient.Ping(ctx).Err(); err != nil {
		logger.Warn("redis not reachable on startup", "error", err)
	}

	tokenManager, err := auth.NewTokenManager(cfg.JWTSecret, time.Duration(cfg.JWTTTLHours)*time.Hour)
	if err != nil {
		logger.Error("failed to initialize token manager", "error", err)
		os.Exit(1)
	}

	queries := sqlc.New(dbPool)
	txRunner := services.NewPGXTxRunner(dbPool)
	ssePublisher := sse.NewRedisPublisher(redisClient)

	authService := services.NewAuthService(queries, tokenManager)
	exchangeRateService := services.NewExchangeRateService(queries)
	accountService := services.NewAccountService(queries)
	categoryService := services.NewCategoryService(queries)
	transactionService := services.NewTransactionService(queries, txRunner)
	debtService := services.NewDebtService(queries, txRunner)
	subscriptionService := services.NewSubscriptionService(queries, txRunner)
	dashboardService := services.NewDashboardService(queries)
	csvService := services.NewCSVService(queries, txRunner)
	cardService := services.NewCardService(queries, txRunner)
	budgetService := services.NewBudgetService(queries)
	investmentService := services.NewInvestmentService(queries, txRunner)
	analyticsService := services.NewAnalyticsService(queries)

	var botSender telegram.BotSender
	if cfg.TelegramBotToken != "" {
		botSender = telegram.NewHTTPBotClient(cfg.TelegramBotToken)
	}

	healthHandler := handlers.NewHealthHandler(dbPool, redisClient, logger)
	authHandler := handlers.NewAuthHandler(authService, logger)
	exchangeRateHandler := handlers.NewExchangeRateHandler(exchangeRateService, logger)
	accountHandler := handlers.NewAccountHandler(accountService, logger)
	categoryHandler := handlers.NewCategoryHandler(categoryService, logger)
	transactionHandler := handlers.NewTransactionHandler(transactionService, budgetService, ssePublisher, botSender, logger)
	debtHandler := handlers.NewDebtHandler(debtService, logger)
	subscriptionHandler := handlers.NewSubscriptionHandler(subscriptionService, logger)
	dashboardHandler := handlers.NewDashboardHandler(dashboardService, logger)
	csvHandler := handlers.NewCSVHandler(csvService, ssePublisher, logger)
	cardHandler := handlers.NewCardHandler(cardService, ssePublisher, logger)
	budgetHandler := handlers.NewBudgetHandler(budgetService, logger)
	investmentHandler := handlers.NewInvestmentHandler(investmentService, ssePublisher, logger)
	analyticsHandler := handlers.NewAnalyticsHandler(analyticsService, logger)
	sseHandler := handlers.NewSSEHandler(redisClient, tokenManager, logger)
	telegramStore := telegram.NewRedisStateStore(redisClient)
	telegramHandler := handlers.NewTelegramHandler(telegramStore, logger)

	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.RealIP)
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)
	router.Use(corsMiddleware(cfg.FrontendOrigin))

	router.Get("/health", healthHandler.ServeHTTP)

	// Long-lived SSE endpoint (no request timeout middleware)
	router.Get("/api/v1/events", sseHandler.Stream)

	router.Route("/api/v1", func(r chi.Router) {
		r.Use(middleware.Timeout(30 * time.Second))

		r.Post("/auth/register", authHandler.Register)
		r.Post("/auth/login", authHandler.Login)

		r.Group(func(protected chi.Router) {
			protected.Use(auth.Middleware(tokenManager, logger))

			protected.Get("/auth/me", authHandler.Me)
			protected.Get("/dashboard/summary", dashboardHandler.Summary)

			protected.Route("/exchange-rates", func(er chi.Router) {
				er.Post("/", exchangeRateHandler.Create)
				er.Get("/", exchangeRateHandler.List)
				er.Get("/latest", exchangeRateHandler.GetLatest)
			})

			protected.Route("/accounts", func(a chi.Router) {
				a.Post("/", accountHandler.Create)
				a.Get("/", accountHandler.List)
				a.Get("/{id}", accountHandler.GetByID)
				a.Put("/{id}", accountHandler.Update)
				a.Delete("/{id}", accountHandler.Delete)
			})

			protected.Route("/categories", func(c chi.Router) {
				c.Post("/", categoryHandler.Create)
				c.Get("/", categoryHandler.List)
				c.Get("/{id}", categoryHandler.GetByID)
				c.Put("/{id}", categoryHandler.Update)
				c.Delete("/{id}", categoryHandler.Delete)
			})

			protected.Route("/transactions", func(t chi.Router) {
				t.Post("/", transactionHandler.Create)
				t.Get("/", transactionHandler.List)
				t.Get("/{id}", transactionHandler.GetByID)
				t.Patch("/{id}/status", transactionHandler.UpdateStatus)
				t.Delete("/{id}", transactionHandler.Delete)
				t.Post("/import-csv", csvHandler.ImportCSV)
			})

			protected.Route("/csv-templates", func(ct chi.Router) {
				ct.Post("/", csvHandler.CreateTemplate)
				ct.Get("/", csvHandler.ListTemplates)
				ct.Delete("/{id}", csvHandler.DeleteTemplate)
			})

			protected.Route("/debts", func(d chi.Router) {
				d.Post("/", debtHandler.Create)
				d.Get("/", debtHandler.List)
				d.Get("/{id}", debtHandler.GetByID)
				d.Put("/{id}", debtHandler.Update)
				d.Delete("/{id}", debtHandler.Delete)
				d.Post("/{id}/payments", debtHandler.RegisterPayment)
				d.Get("/{id}/payments", debtHandler.ListPayments)
			})

			protected.Route("/subscriptions", func(s chi.Router) {
				s.Post("/", subscriptionHandler.Create)
				s.Get("/", subscriptionHandler.List)
				s.Get("/{id}", subscriptionHandler.GetByID)
				s.Put("/{id}", subscriptionHandler.Update)
				s.Delete("/{id}", subscriptionHandler.Delete)
			})

			protected.Route("/cards", func(c chi.Router) {
				c.Post("/", cardHandler.Create)
				c.Get("/", cardHandler.List)
				c.Put("/{id}", cardHandler.Update)
				c.Delete("/{id}", cardHandler.Delete)
				c.Post("/{id}/pay", cardHandler.PayCard)
				c.Post("/installments", cardHandler.CreateInstallment)
				c.Get("/installments", cardHandler.ListInstallments)
				c.Delete("/installments/{id}", cardHandler.DeleteInstallment)
			})

			protected.Route("/budgets", func(b chi.Router) {
				b.Post("/", budgetHandler.Create)
				b.Get("/", budgetHandler.List)
				b.Put("/{id}", budgetHandler.Update)
				b.Delete("/{id}", budgetHandler.Delete)
				b.Get("/summary", budgetHandler.Summary)
			})

			protected.Route("/investments", func(inv chi.Router) {
				inv.Post("/", investmentHandler.Create)
				inv.Get("/", investmentHandler.List)
				inv.Delete("/{id}", investmentHandler.Delete)
				inv.Post("/{id}/movements", investmentHandler.RecordMovement)
			})

			protected.Get("/analytics/ant-expenses", budgetHandler.AntExpenses)
			protected.Get("/analytics/pnl", analyticsHandler.PnL)
			protected.Get("/analytics/fx-gap", analyticsHandler.FXGap)

			protected.Post("/telegram/link-code", telegramHandler.CreateLinkCode)
		})
	})

	srv := &http.Server{
		Addr:         ":" + cfg.APIPort,
		Handler:      router,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 0, // Required for long-lived SSE connections
		IdleTimeout:  60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", "port", cfg.APIPort, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		logger.Error("HTTP server error", "error", err)
		os.Exit(1)
	case sig := <-quit:
		logger.Info("shutting down HTTP server", "signal", sig.String())
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}
		logger.Info("HTTP server stopped cleanly")
	}
}

func corsMiddleware(allowedOrigin string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", allowedOrigin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Accept, Authorization, Content-Type, Cache-Control")
			w.Header().Set("Access-Control-Allow-Credentials", "true")

			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
