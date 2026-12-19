package handlers

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	"snow/backend/internal/services"
)

type CategoryHandler struct {
	service *services.CategoryService
	logger  *slog.Logger
}

type createCategoryRequest struct {
	Name         string     `json:"name"`
	Type         string     `json:"type"`
	ParentID     *uuid.UUID `json:"parent_id,omitempty"`
	IsAntExpense bool       `json:"is_ant_expense"`
}

type updateCategoryRequest struct {
	Name         string     `json:"name"`
	Type         string     `json:"type"`
	ParentID     *uuid.UUID `json:"parent_id,omitempty"`
	IsAntExpense bool       `json:"is_ant_expense"`
}

func NewCategoryHandler(service *services.CategoryService, logger *slog.Logger) *CategoryHandler {
	return &CategoryHandler{
		service: service,
		logger:  logger,
	}
}

func (h *CategoryHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	var req createCategoryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	cat, err := h.service.Create(r.Context(), services.CreateCategoryInput{
		UserID:       userID,
		Name:         req.Name,
		Type:         req.Type,
		ParentID:     toNullUUID(req.ParentID),
		IsAntExpense: req.IsAntExpense,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, cat)
}

func (h *CategoryHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	categories, err := h.service.List(r.Context(), userID, r.URL.Query().Get("type"))
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, categories)
}

func (h *CategoryHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	categoryID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	cat, err := h.service.GetByID(r.Context(), userID, categoryID)
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, cat)
}

func (h *CategoryHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	categoryID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	var req updateCategoryRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, h.logger, http.StatusBadRequest, "invalid request body")
		return
	}

	cat, err := h.service.Update(r.Context(), services.UpdateCategoryInput{
		ID:           categoryID,
		UserID:       userID,
		Name:         req.Name,
		Type:         req.Type,
		ParentID:     toNullUUID(req.ParentID),
		IsAntExpense: req.IsAntExpense,
	})
	if err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	writeJSON(w, h.logger, http.StatusOK, cat)
}

func (h *CategoryHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	categoryID, ok := parseUUIDParam(w, r, h.logger, "id")
	if !ok {
		return
	}

	if err := h.service.Delete(r.Context(), userID, categoryID); err != nil {
		handleServiceError(w, h.logger, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func toNullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil || *id == uuid.Nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}
