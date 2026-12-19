package handlers

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"snow/backend/internal/services"
	"snow/backend/internal/sse"
)

type CSVHandler struct {
	service   *services.CSVService
	publisher sse.Publisher
	logger    *slog.Logger
}

type createCSVTemplateRequest struct {
	Name             string          `json:"name"`
	DefaultAccountID *uuid.UUID      `json:"default_account_id,omitempty"`
	DateFormat       string          `json:"date_format"`
	Delimiter        string          `json:"delimiter"`
	ColumnMapping    json.RawMessage `json:"column_mapping"`
}

type importCSVRequest struct {
	AccountID  uuid.UUID               `json:"account_id"`
	DateFormat string                  `json:"date_format"`
	Rows       []services.CSVImportRow `json:"rows"`
}

func NewCSVHandler(service *services.CSVService, publisher sse.Publisher, logger *slog.Logger) *CSVHandler {
	return &CSVHandler{
		service:   service,
		publisher: publisher,
		logger:    logger,
	}
}

func (h *CSVHandler) CreateTemplate(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createCSVTemplateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	tpl, err := h.service.CreateTemplate(r.Context(), services.CreateCSVTemplateInput{
		UserID:           userID,
		Name:             req.Name,
		DefaultAccountID: toNullUUID(req.DefaultAccountID),
		DateFormat:       req.DateFormat,
		Delimiter:        req.Delimiter,
		ColumnMapping:    req.ColumnMapping,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, tpl)
}

func (h *CSVHandler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	items, err := h.service.ListTemplates(r.Context(), userID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, items)
}

func (h *CSVHandler) DeleteTemplate(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	tplID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.DeleteTemplate(r.Context(), userID, tplID); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *CSVHandler) ImportCSV(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req importCSVRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	res, err := h.service.ImportRows(r.Context(), services.ImportCSVInput{
		UserID:     userID,
		AccountID:  req.AccountID,
		DateFormat: req.DateFormat,
		Rows:       req.Rows,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	if h.publisher != nil && res.Imported > 0 {
		if pubErr := h.publisher.PublishUserEvent(r.Context(), userID, "transactions_imported", res); pubErr != nil && h.logger != nil {
			h.logger.Warn("failed to publish csv import sse event", "error", pubErr)
		}
	}

	writeJSON(w, h.logger, http.StatusCreated, res)
}
