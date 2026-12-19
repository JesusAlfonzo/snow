package handlers

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"snow/backend/internal/services"
	"snow/backend/internal/sse"
)

type CardHandler struct {
	service   *services.CardService
	publisher sse.Publisher
	logger    *slog.Logger
}

type createCardRequest struct {
	AccountID     uuid.UUID       `json:"account_id"`
	Name          string          `json:"name"`
	Brand         string          `json:"brand"`
	Last4         string          `json:"last4"`
	CardType      string          `json:"card_type"`
	CurrencyCode  string          `json:"currency_code"`
	CreditLimit   decimal.Decimal `json:"credit_limit"`
	CutoffDay     int16           `json:"cutoff_day"`
	PaymentDueDay int16           `json:"payment_due_day"`
}

type updateCardRequest struct {
	Name          string          `json:"name"`
	Brand         string          `json:"brand"`
	Last4         string          `json:"last4"`
	CardType      string          `json:"card_type"`
	CreditLimit   decimal.Decimal `json:"credit_limit"`
	CutoffDay     int16           `json:"cutoff_day"`
	PaymentDueDay int16           `json:"payment_due_day"`
	IsActive      bool            `json:"is_active"`
}

type payCardRequest struct {
	FromAccountID       uuid.UUID        `json:"from_account_id"`
	Amount              decimal.Decimal  `json:"amount"`
	ExchangeRateApplied *decimal.Decimal `json:"exchange_rate_applied,omitempty"`
	DestinationAmount   *decimal.Decimal `json:"destination_amount,omitempty"`
	PaymentDate         *time.Time       `json:"payment_date,omitempty"`
	Notes               string           `json:"notes,omitempty"`
}

type createInstallmentRequest struct {
	CardID            uuid.UUID       `json:"card_id"`
	Description       string          `json:"description"`
	TotalAmount       decimal.Decimal `json:"total_amount"`
	InstallmentsTotal int16           `json:"installments_total"`
	NextDueDate       string          `json:"next_due_date"`
	CreateExpenseTx   bool            `json:"create_expense_tx"`
	CategoryID        *uuid.UUID      `json:"category_id,omitempty"`
}

func NewCardHandler(service *services.CardService, publisher sse.Publisher, logger *slog.Logger) *CardHandler {
	return &CardHandler{
		service:   service,
		publisher: publisher,
		logger:    logger,
	}
}

func (h *CardHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createCardRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	card, err := h.service.Create(r.Context(), services.CreateCardInput{
		UserID:        userID,
		AccountID:     req.AccountID,
		Name:          req.Name,
		Brand:         req.Brand,
		Last4:         req.Last4,
		CardType:      req.CardType,
		CurrencyCode:  req.CurrencyCode,
		CreditLimit:   req.CreditLimit,
		CutoffDay:     req.CutoffDay,
		PaymentDueDay: req.PaymentDueDay,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, card)
}

func (h *CardHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	cards, err := h.service.List(r.Context(), userID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, cards)
}

func (h *CardHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	cardID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req updateCardRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	updated, err := h.service.Update(r.Context(), services.UpdateCardInput{
		ID:            cardID,
		UserID:        userID,
		Name:          req.Name,
		Brand:         req.Brand,
		Last4:         req.Last4,
		CardType:      req.CardType,
		CreditLimit:   req.CreditLimit,
		CutoffDay:     req.CutoffDay,
		PaymentDueDay: req.PaymentDueDay,
		IsActive:      req.IsActive,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, updated)
}

func (h *CardHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	cardID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), userID, cardID); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *CardHandler) PayCard(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	cardID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req payCardRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	tx, err := h.service.PayCard(r.Context(), services.PayCardInput{
		UserID:              userID,
		CardID:              cardID,
		FromAccountID:       req.FromAccountID,
		Amount:              req.Amount,
		ExchangeRateApplied: toNullDecimal(req.ExchangeRateApplied),
		DestinationAmount:   toNullDecimal(req.DestinationAmount),
		PaymentDate:         req.PaymentDate,
		Notes:               req.Notes,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	if h.publisher != nil {
		if pubErr := h.publisher.PublishUserEvent(r.Context(), userID, "card_paid", tx); pubErr != nil && h.logger != nil {
			h.logger.Warn("failed to publish card_paid sse event", "error", pubErr)
		}
	}

	writeJSON(w, h.logger, http.StatusCreated, tx)
}

func (h *CardHandler) CreateInstallment(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createInstallmentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	nextDue, err := parseFlexibleDate(req.NextDueDate, false)
	if err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid next_due_date (use YYYY-MM-DD)")
		return
	}

	created, err := h.service.CreateInstallment(r.Context(), services.CreateInstallmentInput{
		UserID:            userID,
		CardID:            req.CardID,
		Description:       req.Description,
		TotalAmount:       req.TotalAmount,
		InstallmentsTotal: req.InstallmentsTotal,
		NextDueDate:       nextDue,
		CreateExpenseTx:   req.CreateExpenseTx,
		CategoryID:        toNullUUID(req.CategoryID),
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, created)
}

func (h *CardHandler) ListInstallments(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	items, err := h.service.ListInstallments(r.Context(), userID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, items)
}

func (h *CardHandler) DeleteInstallment(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	id, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.DeleteInstallment(r.Context(), userID, id); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
