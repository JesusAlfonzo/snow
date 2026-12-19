package handlers

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"snow/backend/internal/services"
)

type SubscriptionHandler struct {
	service *services.SubscriptionService
	logger  *slog.Logger
}

type createSubscriptionRequest struct {
	Name           string          `json:"name"`
	ExpectedAmount decimal.Decimal `json:"expected_amount"`
	CurrencyCode   string          `json:"currency_code"`
	AccountID      uuid.UUID       `json:"account_id"`
	CategoryID     *uuid.UUID      `json:"category_id,omitempty"`
	Frequency      string          `json:"frequency"`
	BillingDay     int16           `json:"billing_day"`
	NextRunAt      string          `json:"next_run_at"`
	Status         string          `json:"status,omitempty"`
}

type updateSubscriptionRequest struct {
	Name           string          `json:"name"`
	ExpectedAmount decimal.Decimal `json:"expected_amount"`
	CurrencyCode   string          `json:"currency_code"`
	AccountID      uuid.UUID       `json:"account_id"`
	CategoryID     *uuid.UUID      `json:"category_id,omitempty"`
	Frequency      string          `json:"frequency"`
	BillingDay     int16           `json:"billing_day"`
	NextRunAt      string          `json:"next_run_at"`
	Status         string          `json:"status"`
}

func NewSubscriptionHandler(service *services.SubscriptionService, logger *slog.Logger) *SubscriptionHandler {
	return &SubscriptionHandler{
		service: service,
		logger:  logger,
	}
}

func (h *SubscriptionHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createSubscriptionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	nextRunAt, err := parseFlexibleDate(req.NextRunAt, false)
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid next_run_at date (use YYYY-MM-DD or RFC3339)")
		return
	}

	created, err := h.service.Create(r.Context(), services.CreateSubscriptionInput{
		UserID:         userID,
		Name:           req.Name,
		ExpectedAmount: req.ExpectedAmount,
		CurrencyCode:   req.CurrencyCode,
		AccountID:      req.AccountID,
		CategoryID:     toNullUUID(req.CategoryID),
		Frequency:      req.Frequency,
		BillingDay:     req.BillingDay,
		NextRunAt:      nextRunAt,
		Status:         req.Status,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, created)
}

func (h *SubscriptionHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	items, err := h.service.List(r.Context(), userID, r.URL.Query().Get("status"))
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, items)
}

func (h *SubscriptionHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	subID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	item, err := h.service.GetByID(r.Context(), userID, subID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, item)
}

func (h *SubscriptionHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	subID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req updateSubscriptionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	nextRunAt, err := parseFlexibleDate(req.NextRunAt, false)
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid next_run_at date (use YYYY-MM-DD or RFC3339)")
		return
	}

	updated, err := h.service.Update(r.Context(), services.UpdateSubscriptionInput{
		ID:             subID,
		UserID:         userID,
		Name:           req.Name,
		ExpectedAmount: req.ExpectedAmount,
		CurrencyCode:   req.CurrencyCode,
		AccountID:      req.AccountID,
		CategoryID:     toNullUUID(req.CategoryID),
		Frequency:      req.Frequency,
		BillingDay:     req.BillingDay,
		NextRunAt:      nextRunAt,
		Status:         req.Status,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, updated)
}

func (h *SubscriptionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	subID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), userID, subID); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
