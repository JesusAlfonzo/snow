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

type InvestmentHandler struct {
	service   *services.InvestmentService
	publisher sse.Publisher
	logger    *slog.Logger
}

type createInvestmentRequest struct {
	Name         string          `json:"name"`
	AssetType    string          `json:"asset_type"`
	Symbol       string          `json:"symbol"`
	CurrencyCode string          `json:"currency_code"`
	Quantity     decimal.Decimal `json:"quantity"`
	CostBasis    decimal.Decimal `json:"cost_basis"`
	CurrentValue decimal.Decimal `json:"current_value"`
}

type recordInvestmentMovementRequest struct {
	AccountID           *uuid.UUID       `json:"account_id,omitempty"`
	MovementType        string           `json:"movement_type"`
	QuantityDelta       decimal.Decimal  `json:"quantity_delta"`
	Amount              decimal.Decimal  `json:"amount"`
	CurrencyCode        string           `json:"currency_code"`
	ExchangeRateApplied *decimal.Decimal `json:"exchange_rate_applied,omitempty"`
	MovementDate        *time.Time       `json:"movement_date,omitempty"`
	Notes               string           `json:"notes,omitempty"`
}

func NewInvestmentHandler(service *services.InvestmentService, publisher sse.Publisher, logger *slog.Logger) *InvestmentHandler {
	return &InvestmentHandler{
		service:   service,
		publisher: publisher,
		logger:    logger,
	}
}

func (h *InvestmentHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createInvestmentRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	created, err := h.service.Create(r.Context(), services.CreateInvestmentInput{
		UserID:       userID,
		Name:         req.Name,
		AssetType:    req.AssetType,
		Symbol:       req.Symbol,
		CurrencyCode: req.CurrencyCode,
		Quantity:     req.Quantity,
		CostBasis:    req.CostBasis,
		CurrentValue: req.CurrentValue,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, created)
}

func (h *InvestmentHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	summary, err := h.service.ListPortfolio(r.Context(), userID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, summary)
}

func (h *InvestmentHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	id, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), userID, id); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *InvestmentHandler) RecordMovement(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	invID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req recordInvestmentMovementRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	res, err := h.service.RecordMovement(r.Context(), services.RecordInvestmentMovementInput{
		UserID:              userID,
		InvestmentID:        invID,
		AccountID:           toNullUUID(req.AccountID),
		MovementType:        req.MovementType,
		QuantityDelta:       req.QuantityDelta,
		Amount:              req.Amount,
		CurrencyCode:        req.CurrencyCode,
		ExchangeRateApplied: toNullDecimal(req.ExchangeRateApplied),
		MovementDate:        req.MovementDate,
		Notes:               req.Notes,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	if h.publisher != nil {
		if pubErr := h.publisher.PublishUserEvent(r.Context(), userID, "investment_updated", res); pubErr != nil && h.logger != nil {
			h.logger.Warn("failed to publish investment_updated sse event", "error", pubErr)
		}
	}

	writeJSON(w, h.logger, http.StatusCreated, res)
}
