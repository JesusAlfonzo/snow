package handlers

import (
	"log/slog"
	"net/http"

	"snow/backend/internal/telegram"
)

type TelegramHandler struct {
	store  telegram.StateStore
	logger *slog.Logger
}

type linkCodeResponse struct {
	Code             string `json:"code"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
	Command          string `json:"command"`
}

func NewTelegramHandler(store telegram.StateStore, logger *slog.Logger) *TelegramHandler {
	return &TelegramHandler{
		store:  store,
		logger: logger,
	}
}

func (h *TelegramHandler) CreateLinkCode(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r, h.logger)
	if !ok {
		return
	}

	code, err := h.store.GenerateAndSaveLinkCode(r.Context(), userID)
	if err != nil {
		if h.logger != nil {
			h.logger.Error("failed to generate telegram link code", "user_id", userID, "error", err)
		}
		writeError(w, h.logger, http.StatusInternalServerError, "failed to generate telegram link code")
		return
	}

	writeJSON(w, h.logger, http.StatusCreated, linkCodeResponse{
		Code:             code,
		ExpiresInSeconds: int(telegram.LinkCodeTTL.Seconds()),
		Command:          "/vincular " + code,
	})
}
