package handlers

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type HealthHandler struct {
	db     *pgxpool.Pool
	redis  *redis.Client
	logger *slog.Logger
}

type healthResponse struct {
	Status   string            `json:"status"`
	Services map[string]string `json:"services"`
}

func NewHealthHandler(db *pgxpool.Pool, redisClient *redis.Client, logger *slog.Logger) *HealthHandler {
	return &HealthHandler{
		db:     db,
		redis:  redisClient,
		logger: logger,
	}
}

func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	services := map[string]string{
		"postgres": "ok",
		"redis":    "ok",
	}
	statusCode := http.StatusOK
	overallStatus := "ok"

	if err := h.db.Ping(ctx); err != nil {
		h.logger.Error("postgres health check failed", "error", err)
		services["postgres"] = "error"
		overallStatus = "degraded"
		statusCode = http.StatusServiceUnavailable
	}

	if err := h.redis.Ping(ctx).Err(); err != nil {
		h.logger.Error("redis health check failed", "error", err)
		services["redis"] = "error"
		overallStatus = "degraded"
		statusCode = http.StatusServiceUnavailable
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)

	resp := healthResponse{
		Status:   overallStatus,
		Services: services,
	}
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		h.logger.Error("failed to encode health response", "error", err)
	}
}
