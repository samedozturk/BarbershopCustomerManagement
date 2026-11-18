package services

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"barbershop/internal/auth"
)

type Handler struct{ service service }

func NewHandler(db store) *Handler { return &Handler{service: service{repo: repository{db: db}}} }

func (h *Handler) List() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		items, err := h.service.list(r.Context(), businessID, userID)
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "service listing failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not list services")
			return
		}
		writeJSON(w, http.StatusOK, items)
	})
}

func (h *Handler) Create() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		var input struct {
			Name  string      `json:"name"`
			Price json.Number `json:"current_price"`
		}
		if !decodeJSON(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		item, err := h.service.create(r.Context(), businessID, userID, input.Name, input.Price)
		if errors.Is(err, errInvalidInput) {
			writeError(w, http.StatusBadRequest, "name and a valid current_price are required")
			return
		}
		if errors.Is(err, errNotOwner) {
			writeError(w, http.StatusForbidden, "business owner access required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "service creation failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not create service")
			return
		}
		writeJSON(w, http.StatusCreated, item)
	})
}

func (h *Handler) Update() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		serviceID, err := strconv.ParseInt(r.PathValue("serviceID"), 10, 64)
		if err != nil || serviceID < 1 {
			writeError(w, http.StatusBadRequest, "invalid service id")
			return
		}
		var input struct {
			Name   *string      `json:"name"`
			Price  *json.Number `json:"current_price"`
			Active *bool        `json:"active"`
		}
		if !decodeJSON(w, r, &input) || input.Name == nil || input.Price == nil || input.Active == nil {
			writeError(w, http.StatusBadRequest, "name, current_price and active are required")
			return
		}
		item, err := h.service.update(r.Context(), businessID, serviceID, userID, *input.Name, *input.Price, *input.Active)
		if errors.Is(err, errInvalidInput) {
			writeError(w, http.StatusBadRequest, "name and a valid current_price are required")
			return
		}
		if errors.Is(err, errNotOwner) {
			writeError(w, http.StatusForbidden, "business owner access required")
			return
		}
		if errors.Is(err, errNotFound) {
			writeError(w, http.StatusNotFound, "service not found")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "service update failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not update service")
			return
		}
		writeJSON(w, http.StatusOK, item)
	})
}

func requestIDs(w http.ResponseWriter, r *http.Request) (int64, int64, bool) {
	businessID, err := strconv.ParseInt(r.PathValue("businessID"), 10, 64)
	if err != nil || businessID < 1 {
		writeError(w, http.StatusBadRequest, "invalid business id")
		return 0, 0, false
	}
	userID, ok := auth.UserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return 0, 0, false
	}
	return businessID, userID, true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil {
		return false
	}
	return errors.Is(d.Decode(&struct{}{}), io.EOF)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
