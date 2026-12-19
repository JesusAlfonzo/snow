package handlers

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"snow/backend/internal/services"
)

type DebtHandler struct {
	service *services.DebtService
	logger  *slog.Logger
}

type createDebtRequest struct {
	Direction      string          `json:"direction"`
	Counterparty   string          `json:"counterparty"`
	OriginalAmount decimal.Decimal `json:"original_amount"`
	CurrencyCode   string          `json:"currency_code"`
	IssuedAt       string          `json:"issued_at,omitempty"`
	DueAt          string          `json:"due_at,omitempty"`
	Notes          string          `json:"notes,omitempty"`
}

type updateDebtRequest struct {
	Direction      string          `json:"direction"`
	Counterparty   string          `json:"counterparty"`
	OriginalAmount decimal.Decimal `json:"original_amount"`
	IssuedAt       string          `json:"issued_at"`
	DueAt          string          `json:"due_at,omitempty"`
	Status         string          `json:"status"`
	Notes          string          `json:"notes,omitempty"`
}

type registerDebtPaymentRequest struct {
	AccountID            uuid.UUID        `json:"account_id"`
	CategoryID           *uuid.UUID       `json:"category_id,omitempty"`
	PaymentAmount        decimal.Decimal  `json:"payment_amount"`
	AmountInDebtCurrency *decimal.Decimal `json:"amount_in_debt_currency,omitempty"`
	ExchangeRateApplied  *decimal.Decimal `json:"exchange_rate_applied,omitempty"`
	PaymentDate          *time.Time       `json:"payment_date,omitempty"`
	Notes                string           `json:"notes,omitempty"`
}

func NewDebtHandler(service *services.DebtService, logger *slog.Logger) *DebtHandler {
	return &DebtHandler{
		service: service,
		logger:  logger,
	}
}

func (h *DebtHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createDebtRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	var issuedAt *time.Time
	if req.IssuedAt != "" {
		t, err := parseFlexibleDate(req.IssuedAt, false)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid issued_at date (use YYYY-MM-DD or RFC3339)")
			return
		}
		issuedAt = &t
	}

	var dueAt *time.Time
	if req.DueAt != "" {
		t, err := parseFlexibleDate(req.DueAt, false)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid due_at date (use YYYY-MM-DD or RFC3339)")
			return
		}
		dueAt = &t
	}

	created, err := h.service.Create(r.Context(), services.CreateDebtInput{
		UserID:         userID,
		Direction:      req.Direction,
		Counterparty:   req.Counterparty,
		OriginalAmount: req.OriginalAmount,
		CurrencyCode:   req.CurrencyCode,
		IssuedAt:       issuedAt,
		DueAt:          dueAt,
		Notes:          req.Notes,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, created)
}

func (h *DebtHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	q := r.URL.Query()
	items, err := h.service.List(r.Context(), services.ListDebtsInput{
		UserID:    userID,
		Direction: q.Get("direction"),
		Status:    q.Get("status"),
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, items)
}

func (h *DebtHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	debtID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	debt, err := h.service.GetByID(r.Context(), userID, debtID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, debt)
}

func (h *DebtHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	debtID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req updateDebtRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	issuedAt, err := parseFlexibleDate(req.IssuedAt, false)
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid issued_at date (use YYYY-MM-DD or RFC3339)")
		return
	}

	var dueAt *time.Time
	if req.DueAt != "" {
		t, err := parseFlexibleDate(req.DueAt, false)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid due_at date (use YYYY-MM-DD or RFC3339)")
			return
		}
		dueAt = &t
	}

	updated, err := h.service.Update(r.Context(), services.UpdateDebtInput{
		ID:             debtID,
		UserID:         userID,
		Direction:      req.Direction,
		Counterparty:   req.Counterparty,
		OriginalAmount: req.OriginalAmount,
		IssuedAt:       issuedAt,
		DueAt:          dueAt,
		Status:         req.Status,
		Notes:          req.Notes,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, updated)
}

func (h *DebtHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	debtID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), userID, debtID); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *DebtHandler) RegisterPayment(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	debtID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req registerDebtPaymentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	res, err := h.service.RegisterPayment(r.Context(), services.RegisterDebtPaymentInput{
		UserID:               userID,
		DebtID:               debtID,
		AccountID:            req.AccountID,
		CategoryID:           toNullUUID(req.CategoryID),
		PaymentAmount:        req.PaymentAmount,
		AmountInDebtCurrency: toNullDecimal(req.AmountInDebtCurrency),
		ExchangeRateApplied:  toNullDecimal(req.ExchangeRateApplied),
		PaymentDate:          req.PaymentDate,
		Notes:                req.Notes,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, res)
}

func (h *DebtHandler) ListPayments(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	debtID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	payments, err := h.service.ListPayments(r.Context(), userID, debtID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, payments)
}
