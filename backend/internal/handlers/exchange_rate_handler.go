package handlers

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/shopspring/decimal"

	"snow/backend/internal/services"
)

type ExchangeRateHandler struct {
	service *services.ExchangeRateService
	logger  *slog.Logger
}

type createExchangeRateRequest struct {
	FromCurrency string          `json:"from_currency"`
	ToCurrency   string          `json:"to_currency"`
	Rate         decimal.Decimal `json:"rate"`
	Source       string          `json:"source"`
	RecordedAt   *time.Time      `json:"recorded_at,omitempty"`
}

func NewExchangeRateHandler(service *services.ExchangeRateService, logger *slog.Logger) *ExchangeRateHandler {
	return &ExchangeRateHandler{
		service: service,
		logger:  logger,
	}
}

func (h *ExchangeRateHandler) Create(w http.ResponseWriter, r *http.Request) {
	var req createExchangeRateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	rate, err := h.service.Create(r.Context(), services.CreateExchangeRateInput{
		FromCurrency: req.FromCurrency,
		ToCurrency:   req.ToCurrency,
		Rate:         req.Rate,
		Source:       req.Source,
		RecordedAt:   req.RecordedAt,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, rate)
}

func (h *ExchangeRateHandler) GetLatest(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rate, err := h.service.GetLatest(r.Context(), q.Get("from"), q.Get("to"), q.Get("source"))
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, rate)
}

func (h *ExchangeRateHandler) List(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	var limit int32 = 50
	if rawLimit := q.Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid limit parameter")
			return
		}
		limit = int32(parsed)
	}

	var offset int32
	if rawOffset := q.Get("offset"); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid offset parameter")
			return
		}
		offset = int32(parsed)
	}

	rates, err := h.service.List(r.Context(), services.ListExchangeRatesInput{
		FromCurrency: q.Get("from"),
		ToCurrency:   q.Get("to"),
		Source:       q.Get("source"),
		Limit:        limit,
		Offset:       offset,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, rates)
}
