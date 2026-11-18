package business

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"barbershop/internal/auth"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) CreateInvitation() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, err := strconv.ParseInt(r.PathValue("businessID"), 10, 64)
		if err != nil || businessID < 1 {
			writeError(w, http.StatusBadRequest, "invalid business id")
			return
		}
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		id, token, expiresAt, err := h.invitations.create(r.Context(), businessID, userID)
		if errors.Is(err, errNotBusinessOwner) {
			writeError(w, http.StatusForbidden, "business owner access required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "business invitation creation failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not create invitation")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"invitation_id": id,
			"token":         token,
			"expires_at":    expiresAt,
		})
	})
}

func (h *Handler) ListInvitations() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, err := strconv.ParseInt(r.PathValue("businessID"), 10, 64)
		if err != nil || businessID < 1 {
			writeError(w, http.StatusBadRequest, "invalid business id")
			return
		}
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		invitations, err := h.invitations.list(r.Context(), businessID, userID)
		if errors.Is(err, errNotBusinessOwner) {
			writeError(w, http.StatusForbidden, "business owner access required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "business invitation listing failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not list invitations")
			return
		}
		writeJSON(w, http.StatusOK, invitations)
	})
}

func (h *Handler) AcceptInvitation() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		var input struct {
			Token string `json:"token"`
		}
		if !decodeJSON(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		businessID, err := h.invitations.accept(r.Context(), userID, input.Token)
		switch {
		case errors.Is(err, errInvalidInvitation):
			writeError(w, http.StatusGone, "invitation is invalid, expired, or already used")
			return
		case errors.Is(err, errAlreadyBusinessMember):
			writeError(w, http.StatusConflict, "already a member of this business")
			return
		case err != nil:
			slog.ErrorContext(r.Context(), "business invitation acceptance failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not accept invitation")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"business_id": businessID,
			"role":        "employee",
		})
	})
}

func (h *Handler) RevokeInvitation() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, err := strconv.ParseInt(r.PathValue("businessID"), 10, 64)
		if err != nil || businessID < 1 {
			writeError(w, http.StatusBadRequest, "invalid business id")
			return
		}
		invitationID, err := strconv.ParseInt(r.PathValue("invitationID"), 10, 64)
		if err != nil || invitationID < 1 {
			writeError(w, http.StatusBadRequest, "invalid invitation id")
			return
		}
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		err = h.invitations.revoke(r.Context(), businessID, invitationID, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "active invitation not found")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "business invitation revocation failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not revoke invitation")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
