package handlers

import (
	"log/slog"
	"net/http"
	"strconv"

	"snow/backend/internal/services"
)

type AnalyticsHandler struct {
	service *services.AnalyticsService
	logger  *slog.Logger
}

func NewAnalyticsHandler(service *services.AnalyticsService, logger *slog.Logger) *AnalyticsHandler {
	return &AnalyticsHandler{
		service: service,
		logger:  logger,
	}
}

func (h *AnalyticsHandler) PnL(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	q := r.URL.Query()
	period := q.Get("period")

	var year, month int
	if rawYear := q.Get("year"); rawYear != "" {
		parsed, err := strconv.Atoi(rawYear)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid year parameter")
			return
		}
		year = parsed
	}
	if rawMonth := q.Get("month"); rawMonth != "" {
		parsed, err := strconv.Atoi(rawMonth)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid month parameter")
			return
		}
		month = parsed
	}

	report, err := h.service.GetPnL(r.Context(), userID, period, year, month)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, report)
}

func (h *AnalyticsHandler) FXGap(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	days := 30
	if rawDays := r.URL.Query().Get("days"); rawDays != "" {
		parsed, err := strconv.Atoi(rawDays)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid days parameter")
			return
		}
		days = parsed
	}

	report, err := h.service.GetFXGap(r.Context(), userID, days)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, report)
}
