package handlers

import (
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"snow/backend/internal/auth"
	"snow/backend/internal/sse"
)

type SSEHandler struct {
	redisClient  *redis.Client
	tokenManager *auth.TokenManager
	logger       *slog.Logger
}

func NewSSEHandler(redisClient *redis.Client, tokenManager *auth.TokenManager, logger *slog.Logger) *SSEHandler {
	return &SSEHandler{
		redisClient:  redisClient,
		tokenManager: tokenManager,
		logger:       logger,
	}
}

func (h *SSEHandler) Stream(w http.ResponseWriter, r *http.Request) {
	tokenStr := strings.TrimSpace(r.URL.Query().Get("token"))
	if tokenStr == "" {
		authHeader := r.Header.Get("Authorization")
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			tokenStr = strings.TrimSpace(parts[1])
		}
	}

	claims, err := h.tokenManager.Parse(tokenStr)
	if err != nil {
		writeError(w, h.logger, http.StatusUnauthorized, "invalid or expired token")
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, h.logger, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ctx := r.Context()
	pubsub := h.redisClient.Subscribe(ctx, sse.UserChannel(claims.UserID), sse.GlobalRatesChannel)
	defer func() {
		if closeErr := pubsub.Close(); closeErr != nil && h.logger != nil {
			h.logger.Warn("failed to close redis pubsub", "error", closeErr)
		}
	}()

	if _, err := fmt.Fprintf(w, "event: connected\ndata: {\"status\":\"ok\"}\n\n"); err != nil {
		return
	}
	flusher.Flush()

	msgCh := pubsub.Channel()
	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := fmt.Fprintf(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case msg, ok := <-msgCh:
			if !ok {
				return
			}
			if _, err := fmt.Fprintf(w, "event: update\ndata: %s\n\n", msg.Payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
