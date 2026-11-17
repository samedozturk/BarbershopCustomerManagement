package auth

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

type Handler struct{ service service }

func NewHandler(db queryRower, secret string) *Handler {
	return &Handler{service: service{repo: repository{db: db}, secret: []byte(secret)}}
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type tokenResponse struct {
	UserID int64  `json:"user_id"`
	Token  string `json:"token"`
	Type   string `json:"token_type"`
}

func (h *Handler) Me() http.Handler {
	return h.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := UserID(r.Context())
		writeJSON(w, http.StatusOK, map[string]int64{"user_id": id})
	}))
}

func (h *Handler) Register() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input credentials
		if !decode(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		token, id, err := h.service.register(r.Context(), input.Email, input.Password)
		if err != nil {
			switch {
			case errors.Is(err, errInvalidInput):
				writeError(w, http.StatusBadRequest, "email or password is invalid")
			case errors.Is(err, errEmailExists):
				writeError(w, http.StatusConflict, "account already exists")
			default:
				slog.ErrorContext(r.Context(), "auth register failed", "error", err)
				writeError(w, http.StatusInternalServerError, "could not create account")
			}
			return
		}
		writeJSON(w, http.StatusCreated, tokenResponse{UserID: id, Token: token, Type: "Bearer"})
	})
}

func (h *Handler) Login() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input credentials
		if !decode(w, r, &input) {
			writeError(w, http.StatusBadRequest, "invalid request")
			return
		}
		token, id, err := h.service.login(r.Context(), input.Email, input.Password)
		if errors.Is(err, errInvalidCredentials) {
			writeError(w, http.StatusUnauthorized, "email or password is incorrect")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "auth login failed", "error", err)
			writeError(w, http.StatusInternalServerError, "could not log in")
			return
		}
		writeJSON(w, http.StatusOK, tokenResponse{UserID: id, Token: token, Type: "Bearer"})
	})
}

func decode(w http.ResponseWriter, r *http.Request, dst *credentials) bool {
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
	json.NewEncoder(w).Encode(value)
}
