package business

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"barbershop/internal/auth"
)

type Handler struct {
	service     service
	invitations invitationService
}

func NewHandler(db store) *Handler {
	return &Handler{
		service:     service{repo: repository{db: db}},
		invitations: invitationService{repo: invitationRepository{db: db}},
	}
}

func (h *Handler) List() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		businesses, err := h.service.list(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "business listing failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not list businesses")
			return
		}
		writeJSON(w, http.StatusOK, businesses)
	})
}

func (h *Handler) Create() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Name string `json:"name"`
		}
		if !decodeJSON(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		userID, ok := auth.UserID(r.Context())
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		id, name, err := h.service.create(r.Context(), userID, input.Name)
		if errors.Is(err, errInvalidInput) {
			writeError(w, http.StatusBadRequest, "business name is required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "business creation failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not create business")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"business_id": id,
			"name":        name,
			"role":        "owner",
		})
	})
}

func (h *Handler) Delete() http.Handler {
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
		if err := h.service.delete(r.Context(), userID, businessID); errors.Is(err, errNotBusinessOwner) {
			writeError(w, http.StatusNotFound, "business not found or owner access required")
			return
		} else if err != nil {
			slog.ErrorContext(r.Context(), "business deletion failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not delete business")
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(dst) != nil {
		return false
	}
	return errors.Is(decoder.Decode(&struct{}{}), io.EOF)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
