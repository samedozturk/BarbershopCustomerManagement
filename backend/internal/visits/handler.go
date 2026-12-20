package visits

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"barbershop/internal/auth"
	"barbershop/internal/customers"
)

type Handler struct{ service service }

func NewHandler(db store) *Handler { return &Handler{service: service{repo: repository{db: db}}} }

func (h *Handler) CreateManualVisit() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		var input confirmInput
		if !decodeJSON(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		visitID, err := h.service.createManualVisit(r.Context(), businessID, userID, input)
		if errors.Is(err, errInvalidInput) {
			writeError(w, http.StatusBadRequest, "select an existing customer or provide a new customer, and at least one service")
			return
		}
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if errors.Is(err, errNotFound) {
			writeError(w, http.StatusNotFound, "customer or active service not found")
			return
		}
		if customers.IsDuplicatePhone(err) {
			writeError(w, http.StatusConflict, customers.DuplicatePhoneMessage)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "manual visit creation failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not create visit")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"visit_id": visitID})
	})
}

func (h *Handler) ListVisits() http.Handler {
	return h.listVisits(false)
}

func (h *Handler) ListCustomerVisits() http.Handler {
	return h.listVisits(true)
}

func (h *Handler) listVisits(customerSpecific bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		page, pageSize, err := parseVisitPagination(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "page must be positive and page_size must be between 1 and 50")
			return
		}
		var customerID *int64
		if customerSpecific {
			id, err := strconv.ParseInt(r.PathValue("customerID"), 10, 64)
			if err != nil || id < 1 {
				writeError(w, http.StatusBadRequest, "invalid customer id")
				return
			}
			customerID = &id
		}
		filterName, filterError := "date", "date must be YYYY-MM-DD"
		if customerSpecific {
			filterName, filterError = "period", "period must be YYYY or YYYY-MM"
		}
		var bounds visitDateBounds
		if values, present := r.URL.Query()[filterName]; present {
			if len(values) != 1 {
				writeError(w, http.StatusBadRequest, filterError)
				return
			}
			var valid bool
			bounds, valid = parseVisitDateBounds(values[0], customerSpecific)
			if !valid {
				writeError(w, http.StatusBadRequest, filterError)
				return
			}
		}
		items, err := h.service.listVisits(r.Context(), businessID, userID, customerID, page, pageSize, bounds)
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if errors.Is(err, errNotFound) {
			writeError(w, http.StatusNotFound, "customer not found")
			return
		}
		if errors.Is(err, errInvalidInput) {
			writeError(w, http.StatusBadRequest, "page must be positive and page_size must be between 1 and 50")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "visit history listing failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not list visit history")
			return
		}
		writeJSON(w, http.StatusOK, items)
	})
}

type visitDateBounds struct{ from, to string }

func parseVisitDateBounds(value string, customerSpecific bool) (visitDateBounds, bool) {
	layout := time.DateOnly
	years, months, days := 0, 0, 1
	if customerSpecific {
		if len(value) == len("2006") {
			layout, years, days = "2006", 1, 0
		} else {
			layout, months, days = "2006-01", 1, 0
		}
	}
	start, err := time.Parse(layout, value)
	if err != nil || start.Year() < 1 || start.Format(layout) != value {
		return visitDateBounds{}, false
	}
	return visitDateBounds{start.Format(time.DateOnly), start.AddDate(years, months, days).Format(time.DateOnly)}, true
}

func parseVisitPagination(r *http.Request) (int64, int64, error) {
	page, pageSize := int64(1), int64(20)
	var err error
	if value := r.URL.Query().Get("page"); value != "" {
		page, err = strconv.ParseInt(value, 10, 64)
		if err != nil || page < 1 {
			return 0, 0, errInvalidInput
		}
	}
	if value := r.URL.Query().Get("page_size"); value != "" {
		pageSize, err = strconv.ParseInt(value, 10, 64)
		if err != nil || pageSize < 1 || pageSize > 50 {
			return 0, 0, errInvalidInput
		}
	}
	if page-1 > (1<<63-1)/pageSize {
		return 0, 0, errInvalidInput
	}
	return page, pageSize, nil
}

func (h *Handler) CreateSession() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		var input createSessionInput
		if !decodeJSON(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		sessionID, err := h.service.createSession(r.Context(), businessID, userID, input)
		if errors.Is(err, errInvalidInput) {
			writeError(w, http.StatusBadRequest, "valid camera_key, started_at and ended_at are required")
			return
		}
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if errors.Is(err, errCameraNotAssigned) {
			writeError(w, http.StatusConflict, "camera has no active barber assignment")
			return
		}
		if errors.Is(err, errNotFound) {
			writeError(w, http.StatusNotFound, "suggested customer not found")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "service session creation failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not create service session")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"session_id": sessionID})
	})
}

func (h *Handler) ListSessions() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		archive := r.URL.Query().Get("archived")
		if archive != "" && archive != "true" && archive != "false" {
			writeError(w, 400, "invalid archive filter")
			return
		}
		items, err := h.service.listSessions(r.Context(), businessID, userID, archive == "true")
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "service session listing failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not list service sessions")
			return
		}
		writeJSON(w, http.StatusOK, items)
	})
}

func (h *Handler) ConfirmSession() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		sessionID, err := strconv.ParseInt(r.PathValue("sessionID"), 10, 64)
		if err != nil || sessionID < 1 {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		var input confirmInput
		if !decodeJSON(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		visitID, faceSaved, err := h.service.confirmSession(r.Context(), businessID, userID, sessionID, input)
		if errors.Is(err, errInvalidInput) {
			writeError(w, http.StatusBadRequest, "select an existing customer or provide a new customer, and at least one service")
			return
		}
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if errors.Is(err, errNotFound) {
			writeError(w, http.StatusNotFound, "session, customer or active service not found")
			return
		}
		if errors.Is(err, errNotPending) {
			writeError(w, http.StatusConflict, "service session is no longer pending")
			return
		}
		if customers.IsDuplicatePhone(err) {
			writeError(w, http.StatusConflict, customers.DuplicatePhoneMessage)
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "service session confirmation failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not confirm service session")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"visit_id": visitID, "face_saved": faceSaved})
	})
}

func (h *Handler) DismissSession() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		sessionID, err := strconv.ParseInt(r.PathValue("sessionID"), 10, 64)
		if err != nil || sessionID < 1 {
			writeError(w, http.StatusBadRequest, "invalid session id")
			return
		}
		revision := 0
		if raw := r.URL.Query().Get("session_revision"); raw != "" {
			revision, err = strconv.Atoi(raw)
			if err != nil || revision < 0 {
				writeError(w, http.StatusBadRequest, "invalid session revision")
				return
			}
		}
		reason := r.URL.Query().Get("reason")
		if reason != "" && reason != "no_service" {
			writeError(w, http.StatusBadRequest, "invalid dismissal reason")
			return
		}
		err = h.service.dismissSession(r.Context(), businessID, userID, sessionID, revision, reason == "no_service")
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if errors.Is(err, errNotFound) {
			writeError(w, http.StatusNotFound, "service session not found")
			return
		}
		if errors.Is(err, errNotPending) {
			writeError(w, http.StatusConflict, "service session is no longer pending")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "service session dismissal failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not dismiss service session")
			return
		}
		w.WriteHeader(http.StatusNoContent)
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
