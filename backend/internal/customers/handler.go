package customers

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"barbershop/internal/auth"

	"github.com/jackc/pgx/v5"
)

type Handler struct{ db store }

func NewHandler(db store) *Handler { return &Handler{db: db} }

type customer struct {
	IsGuest            bool       `json:"is_guest"`
	ID                 int64      `json:"customer_id"`
	Name               string     `json:"name"`
	Phone              *string    `json:"phone"`
	CreatedAt          string     `json:"created_at"`
	Segment            string     `json:"segment"`
	LastVisitAt        *time.Time `json:"last_visit_at"`
	DaysSinceLastVisit *int       `json:"days_since_last_visit"`
}

type customerInput struct {
	CreateGuest bool    `json:"create_guest"`
	Name        string  `json:"name"`
	Phone       *string `json:"phone"`
}

func (h *Handler) Create() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		input, ok := readCustomerInput(w, r)
		if !ok {
			return
		}
		item, err := h.create(r.Context(), businessID, userID, input)
		writeCustomer(w, r, businessID, http.StatusCreated, item, err)
	})
}

func (h *Handler) Get() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		customerID, ok := readCustomerID(w, r)
		if !ok {
			return
		}
		item, err := h.get(r.Context(), businessID, userID, customerID)
		writeCustomer(w, r, businessID, http.StatusOK, item, err)
	})
}

func writeCustomer(w http.ResponseWriter, r *http.Request, businessID int64, status int, item customer, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "customer not found or access required")
	case IsDuplicatePhone(err):
		writeError(w, http.StatusConflict, DuplicatePhoneMessage)
	case err != nil:
		slog.ErrorContext(r.Context(), "customer request failed", "method", r.Method, "business_id", businessID)
		writeError(w, http.StatusInternalServerError, "could not complete customer request")
	default:
		writeJSON(w, status, item)
	}
}

func readCustomerID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("customerID"), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusBadRequest, "invalid customer id")
		return 0, false
	}
	return id, true
}

func readCustomerInput(w http.ResponseWriter, r *http.Request) (customerInput, bool) {
	var input customerInput
	if !decodeJSON(w, r, &input) {
		writeError(w, http.StatusBadRequest, "customer name is required")
		return input, false
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.CreateGuest {
		if r.Method != http.MethodPost || input.Name != "" || input.Phone != nil {
			writeError(w, http.StatusBadRequest, "guest creation requires a separate request without name or phone")
			return input, false
		}
		return input, true
	}
	if input.Name == "" {
		writeError(w, http.StatusBadRequest, "customer name is required")
		return input, false
	}
	if input.Phone != nil {
		phone := strings.TrimSpace(*input.Phone)
		input.Phone = &phone
	}
	return input, true
}

type customerPage struct {
	Items    []customer `json:"items"`
	Page     int64      `json:"page"`
	PageSize int64      `json:"page_size"`
	Total    int64      `json:"total"`
}

func (h *Handler) Search() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(query) > 100 {
			writeError(w, http.StatusBadRequest, "search query is too long")
			return
		}
		segment := r.URL.Query().Get("segment")
		switch segment {
		case "", "insufficient", "frequent", "regular", "at_risk", "lost":
		default:
			writeError(w, http.StatusBadRequest, "invalid customer segment")
			return
		}
		page, pageSize, err := parsePagination(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "page must be positive and page_size must be between 1 and 50")
			return
		}
		guest := r.URL.Query().Get("is_guest")
		if guest != "" && guest != "true" && guest != "false" {
			writeError(w, http.StatusBadRequest, "invalid is_guest")
			return
		}
		items, err := h.search(r.Context(), businessID, userID, query, segment, page, pageSize, guest)
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "customer search failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not search customers")
			return
		}
		writeJSON(w, http.StatusOK, items)
	})
}

func parsePagination(r *http.Request) (int64, int64, error) {
	page, pageSize := int64(1), int64(20)
	var err error
	if value := r.URL.Query().Get("page"); value != "" {
		page, err = strconv.ParseInt(value, 10, 64)
		if err != nil || page < 1 {
			return 0, 0, errInvalidPagination
		}
	}
	if value := r.URL.Query().Get("page_size"); value != "" {
		pageSize, err = strconv.ParseInt(value, 10, 64)
		if err != nil || pageSize < 1 || pageSize > 50 {
			return 0, 0, errInvalidPagination
		}
	}
	if page-1 > (1<<63-1)/pageSize {
		return 0, 0, errInvalidPagination
	}
	return page, pageSize, nil
}

func (h *Handler) MatchFace() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		var input struct {
			ModelVersion string    `json:"model_version"`
			Embedding    []float64 `json:"embedding"`
		}
		if !decodeJSON(w, r, &input) || strings.TrimSpace(input.ModelVersion) == "" || len(input.ModelVersion) > 128 || len(input.Embedding) == 0 || len(input.Embedding) > 4096 {
			writeError(w, http.StatusBadRequest, "model_version and a valid face embedding are required")
			return
		}
		nonZero := false
		for _, value := range input.Embedding {
			if math.IsNaN(value) || math.IsInf(value, 0) {
				writeError(w, http.StatusBadRequest, "embedding values must be finite")
				return
			}
			if math.Abs(value) > math.MaxFloat32 {
				writeError(w, http.StatusBadRequest, "embedding value is out of range")
				return
			}
			nonZero = nonZero || value != 0
		}
		if !nonZero {
			writeError(w, http.StatusBadRequest, "embedding must not be zero")
			return
		}
		items, err := h.matchFace(r.Context(), businessID, userID, strings.TrimSpace(input.ModelVersion), vectorText(input.Embedding))
		if errors.Is(err, errNotMember) {
			writeError(w, http.StatusNotFound, "business not found or membership required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "face candidate search failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not search face candidates")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"candidates": items})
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

func vectorText(values []float64) string {
	parts := make([]string, len(values))
	for i, value := range values {
		parts[i] = strconv.FormatFloat(value, 'g', -1, 64)
	}
	return "[" + strings.Join(parts, ",") + "]"
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
