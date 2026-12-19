package handlers

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"snow/backend/internal/services"
	"snow/backend/internal/sse"
	"snow/backend/internal/telegram"
)

type TransactionHandler struct {
	service       *services.TransactionService
	budgetService *services.BudgetService
	publisher     sse.Publisher
	botSender     telegram.BotSender
	logger        *slog.Logger
}

type createTransactionRequest struct {
	Type                 string           `json:"type"`
	AccountID            uuid.UUID        `json:"account_id"`
	DestinationAccountID *uuid.UUID       `json:"destination_account_id,omitempty"`
	CategoryID           *uuid.UUID       `json:"category_id,omitempty"`
	Amount               decimal.Decimal  `json:"amount"`
	DestinationAmount    *decimal.Decimal `json:"destination_amount,omitempty"`
	ExchangeRateApplied  *decimal.Decimal `json:"exchange_rate_applied,omitempty"`
	Status               string           `json:"status,omitempty"`
	Origin               string           `json:"origin,omitempty"`
	TransactionDate      *time.Time       `json:"transaction_date,omitempty"`
	Notes                string           `json:"notes,omitempty"`
}

type updateTransactionStatusRequest struct {
	Status string `json:"status"`
}

func NewTransactionHandler(
	service *services.TransactionService,
	budgetService *services.BudgetService,
	publisher sse.Publisher,
	botSender telegram.BotSender,
	logger *slog.Logger,
) *TransactionHandler {
	return &TransactionHandler{
		service:       service,
		budgetService: budgetService,
		publisher:     publisher,
		botSender:     botSender,
		logger:        logger,
	}
}

func (h *TransactionHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createTransactionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	created, err := h.service.Create(r.Context(), services.CreateTransactionInput{
		UserID:               userID,
		Type:                 req.Type,
		AccountID:            req.AccountID,
		DestinationAccountID: toNullUUID(req.DestinationAccountID),
		CategoryID:           toNullUUID(req.CategoryID),
		Amount:               req.Amount,
		DestinationAmount:    toNullDecimal(req.DestinationAmount),
		ExchangeRateApplied:  toNullDecimal(req.ExchangeRateApplied),
		Status:               req.Status,
		Origin:               req.Origin,
		TransactionDate:      req.TransactionDate,
		Notes:                req.Notes,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	if h.publisher != nil {
		if pubErr := h.publisher.PublishUserEvent(r.Context(), userID, "transaction_created", created); pubErr != nil && h.logger != nil {
			h.logger.Warn("failed to publish transaction_created sse event", "error", pubErr)
		}
	}

	if created.Type == "gasto" && created.Status == "confirmado" && created.CategoryID.Valid && h.budgetService != nil {
		alert, alertErr := h.budgetService.CheckBudgetAlert(r.Context(), userID, created.CategoryID.UUID, created.TransactionDate.Time)
		if alertErr != nil && h.logger != nil {
			h.logger.Warn("failed to check budget alert", "error", alertErr)
		} else if alert != nil {
			if h.publisher != nil {
				if pubErr := h.publisher.PublishUserEvent(r.Context(), userID, "budget_alert", alert); pubErr != nil && h.logger != nil {
					h.logger.Warn("failed to publish budget_alert sse event", "error", pubErr)
				}
			}
			if h.botSender != nil && alert.TelegramChatID.Valid {
				prefix := "⚠️ Alerta de presupuesto"
				if alert.Status == "excedido" {
					prefix = "🚨 Presupuesto excedido"
				}
				msg := prefix + "\n• Categoría: " + alert.CategoryName +
					"\n• Gastado: " + alert.SpentAmount.StringFixed(2) + " / " + alert.MonthlyLimit.StringFixed(2) + " " + alert.CurrencyCode +
					" (" + alert.ConsumedPct.StringFixed(1) + "%)"
				if sendErr := h.botSender.SendMessage(r.Context(), alert.TelegramChatID.Int64, msg, nil); sendErr != nil && h.logger != nil {
					h.logger.Warn("failed to send budget alert via telegram", "error", sendErr)
				}
			}
		}
	}

	writeJSON(w, h.logger, http.StatusCreated, created)
}

func (h *TransactionHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	q := r.URL.Query()
	input := services.ListTransactionsInput{
		UserID: userID,
		Type:   q.Get("type"),
		Status: q.Get("status"),
		Limit:  50,
	}

	if rawAccountID := q.Get("account_id"); rawAccountID != "" {
		id, err := uuid.Parse(rawAccountID)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid account_id parameter")
			return
		}
		input.AccountID = uuid.NullUUID{UUID: id, Valid: true}
	}

	if rawCategoryID := q.Get("category_id"); rawCategoryID != "" {
		id, err := uuid.Parse(rawCategoryID)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid category_id parameter")
			return
		}
		input.CategoryID = uuid.NullUUID{UUID: id, Valid: true}
	}

	if rawFrom := q.Get("from"); rawFrom != "" {
		parsed, err := parseFlexibleDate(rawFrom, false)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid from date parameter (use RFC3339 or YYYY-MM-DD)")
			return
		}
		input.DateFrom = &parsed
	}

	if rawTo := q.Get("to"); rawTo != "" {
		parsed, err := parseFlexibleDate(rawTo, true)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid to date parameter (use RFC3339 or YYYY-MM-DD)")
			return
		}
		input.DateTo = &parsed
	}

	if rawLimit := q.Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid limit parameter")
			return
		}
		input.Limit = int32(parsed)
	}

	if rawOffset := q.Get("offset"); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil {
			writeError(w, h.logger, http.StatusBadRequest, "invalid offset parameter")
			return
		}
		input.Offset = int32(parsed)
	}

	items, err := h.service.List(r.Context(), input)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, items)
}

func (h *TransactionHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	txID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	item, err := h.service.GetByID(r.Context(), userID, txID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, item)
}

func (h *TransactionHandler) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	txID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req updateTransactionStatusRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	updated, err := h.service.UpdateStatus(r.Context(), userID, txID, req.Status)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, updated)
}

func (h *TransactionHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	txID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), userID, txID); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func toNullDecimal(d *decimal.Decimal) decimal.NullDecimal {
	if d == nil {
		return decimal.NullDecimal{}
	}
	return decimal.NullDecimal{Decimal: *d, Valid: true}
}

func parseFlexibleDate(raw string, endOfDay bool) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, nil
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		return t.Add(23*time.Hour + 59*time.Minute + 59*time.Second), nil
	}
	return t, nil
}
