package handlers

import (
	"log/slog"
	"net/http"

	"github.com/shopspring/decimal"

	"snow/backend/internal/services"
)

type AccountHandler struct {
	service *services.AccountService
	logger  *slog.Logger
}

type createAccountRequest struct {
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	CurrencyCode   string          `json:"currency_code"`
	InitialBalance decimal.Decimal `json:"initial_balance"`
}

type updateAccountRequest struct {
	Name           string          `json:"name"`
	Type           string          `json:"type"`
	InitialBalance decimal.Decimal `json:"initial_balance"`
	IsActive       bool            `json:"is_active"`
}

func NewAccountHandler(service *services.AccountService, logger *slog.Logger) *AccountHandler {
	return &AccountHandler{
		service: service,
		logger:  logger,
	}
}

func (h *AccountHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createAccountRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	acc, err := h.service.Create(r.Context(), services.CreateAccountInput{
		UserID:         userID,
		Name:           req.Name,
		Type:           req.Type,
		CurrencyCode:   req.CurrencyCode,
		InitialBalance: req.InitialBalance,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, acc)
}

func (h *AccountHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	accounts, err := h.service.List(r.Context(), userID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, accounts)
}

func (h *AccountHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	acc, err := h.service.GetByID(r.Context(), userID, accountID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, acc)
}

func (h *AccountHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req updateAccountRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	acc, err := h.service.Update(r.Context(), services.UpdateAccountInput{
		ID:             accountID,
		UserID:         userID,
		Name:           req.Name,
		Type:           req.Type,
		InitialBalance: req.InitialBalance,
		IsActive:       req.IsActive,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, acc)
}

func (h *AccountHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	accountID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), userID, accountID); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
