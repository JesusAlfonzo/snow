package handlers

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"snow/backend/internal/services"
)

type BudgetHandler struct {
	service *services.BudgetService
	logger  *slog.Logger
}

type createBudgetRequest struct {
	CategoryID        uuid.UUID       `json:"category_id"`
	CurrencyCode      string          `json:"currency_code"`
	MonthlyLimit      decimal.Decimal `json:"monthly_limit"`
	AlertThresholdPct int16           `json:"alert_threshold_pct"`
}

type updateBudgetRequest struct {
	MonthlyLimit      decimal.Decimal `json:"monthly_limit"`
	AlertThresholdPct int16           `json:"alert_threshold_pct"`
	IsActive          bool            `json:"is_active"`
}

func NewBudgetHandler(service *services.BudgetService, logger *slog.Logger) *BudgetHandler {
	return &BudgetHandler{
		service: service,
		logger:  logger,
	}
}

func (h *BudgetHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createBudgetRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	created, err := h.service.Create(r.Context(), services.CreateBudgetInput{
		UserID:            userID,
		CategoryID:        req.CategoryID,
		CurrencyCode:      req.CurrencyCode,
		MonthlyLimit:      req.MonthlyLimit,
		AlertThresholdPct: req.AlertThresholdPct,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, created)
}

func (h *BudgetHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	items, err := h.service.List(r.Context(), userID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, items)
}

func (h *BudgetHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	budgetID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req updateBudgetRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	updated, err := h.service.Update(r.Context(), services.UpdateBudgetInput{
		ID:                budgetID,
		UserID:            userID,
		MonthlyLimit:      req.MonthlyLimit,
		AlertThresholdPct: req.AlertThresholdPct,
		IsActive:          req.IsActive,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, updated)
}

func (h *BudgetHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	budgetID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), userID, budgetID); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *BudgetHandler) Summary(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	summary, err := h.service.GetMonthlySummary(r.Context(), userID, r.URL.Query().Get("month"))
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, summary)
}

func (h *BudgetHandler) AntExpenses(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	q := r.URL.Query()
	threshold := decimal.NewFromInt(5)
	if raw := strings.TrimSpace(q.Get("threshold")); raw != "" {
		parsed, err := decimal.NewFromString(strings.ReplaceAll(raw, ",", "."))
		if err != nil || !parsed.IsPositive() {
			writeError(w, h.logger, http.StatusBadRequest, "invalid threshold parameter (must be positive decimal)")
			return
		}
		threshold = parsed
	}

	report, err := h.service.GetAntExpenses(r.Context(), userID, q.Get("month"), threshold)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, report)
}
