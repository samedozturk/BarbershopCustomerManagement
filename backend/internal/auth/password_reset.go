package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

const (
	resetCodeBytes  = 16
	resetDailyLimit = 30
)

func (h *Handler) RequestPasswordReset(ctx context.Context, send func(context.Context, string, string) error) http.Handler {
	// shortcut: pending requests are lost on restart; use a durable queue if delivery guarantees are needed.
	var queue chan string
	if send != nil {
		queue = make(chan string, 16)
		go h.sendResetEmails(ctx, queue, send)
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var input struct {
			Email string `json:"email"`
		}
		if !decode(w, r, &input) || len(input.Email) > 254 {
			writeError(w, http.StatusBadRequest, "valid email is required")
			return
		}
		email, err := normalizeEmail(input.Email)
		if err != nil {
			writeError(w, http.StatusBadRequest, "valid email is required")
			return
		}

		// Account lookup and delivery happen after the response path, for registered and unknown addresses alike.
		select {
		case queue <- email:
			w.WriteHeader(http.StatusAccepted)
		default:
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusServiceUnavailable, "password reset is unavailable")
		}
	})
}

func (h *Handler) sendResetEmails(ctx context.Context, queue <-chan string, send func(context.Context, string, string) error) {
	for {
		var email string
		select {
		case <-ctx.Done():
			return
		case email = <-queue:
		}
		job, cancel := context.WithTimeout(ctx, 10*time.Second)
		secret := make([]byte, resetCodeBytes)
		_, err := rand.Read(secret)
		if err == nil {
			digest := sha256.Sum256(secret)
			err = h.service.repo.reserveResetEmail(job, email, digest[:])
		}
		if err != nil {
			cancel()
			if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
				slog.ErrorContext(ctx, "password reset reservation failed")
			}
			continue
		}
		if err := send(job, email, base64.RawURLEncoding.EncodeToString(secret)); err != nil && ctx.Err() == nil {
			var status resendStatusError
			if errors.As(err, &status) {
				slog.WarnContext(ctx, "password reset email rejected", "provider_status", int(status))
			} else {
				slog.WarnContext(ctx, "password reset email delivery request failed")
			}
		}
		cancel()
		// Space out calls to the provider even when it responds immediately.
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (r repository) reserveResetEmail(ctx context.Context, email string, digest []byte) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var userID int64
	err = tx.QueryRow(ctx, `
		UPDATE users SET recovery_code_hash = $2, reset_code_expires_at = now() + interval '15 minutes',
			reset_last_requested_at = now(),
			reset_hour_count = CASE WHEN reset_hour_started_at > now() - interval '1 hour'
				THEN reset_hour_count + 1 ELSE 1 END,
			reset_hour_started_at = CASE WHEN reset_hour_started_at > now() - interval '1 hour'
				THEN reset_hour_started_at ELSE now() END
		WHERE email = $1 AND deleted_at IS NULL
			AND (reset_last_requested_at IS NULL OR reset_last_requested_at <= now() - interval '2 minutes')
			AND (reset_hour_count < 3 OR reset_hour_started_at <= now() - interval '1 hour')
		RETURNING id`, email, digest).Scan(&userID)
	if err != nil {
		return err
	}

	var count int
	err = tx.QueryRow(ctx, `
		UPDATE password_reset_mail_quota
		SET quota_day = (now() AT TIME ZONE 'UTC')::date,
			send_count = CASE WHEN quota_day = (now() AT TIME ZONE 'UTC')::date THEN send_count + 1 ELSE 1 END
		WHERE singleton AND (quota_day < (now() AT TIME ZONE 'UTC')::date OR
			(quota_day = (now() AT TIME ZONE 'UTC')::date AND send_count < $1))
		RETURNING send_count`, resetDailyLimit).Scan(&count)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (h *Handler) ResetPassword() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var input struct {
			Email       string `json:"email"`
			Code        string `json:"code"`
			NewPassword string `json:"new_password"`
		}
		if !decode(w, r, &input) || len(input.NewPassword) < 12 || len(input.NewPassword) > 72 {
			writeError(w, http.StatusBadRequest, "email, reset code and a valid new password are required")
			return
		}
		email, emailErr := normalizeEmail(input.Email)
		secret, codeErr := base64.RawURLEncoding.Strict().DecodeString(input.Code)
		if emailErr != nil || codeErr != nil || len(secret) != resetCodeBytes {
			accountError(w, r, errInvalidCredentials)
			return
		}
		db := h.service.repo.db
		digest := sha256.Sum256(secret)
		var userID int64
		err := db.QueryRow(r.Context(), `SELECT id FROM users WHERE email = $1
			AND deleted_at IS NULL AND recovery_code_hash = $2 AND reset_code_expires_at > clock_timestamp()`, email, digest[:]).Scan(&userID)
		if err != nil {
			accountError(w, r, err)
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(input.NewPassword), bcrypt.DefaultCost)
		if err == nil {
			err = db.QueryRow(r.Context(), `UPDATE users SET password_hash = $3,
				recovery_code_hash = NULL, reset_code_expires_at = NULL, token_version = token_version + 1
				WHERE id = $1 AND deleted_at IS NULL AND recovery_code_hash = $2 AND reset_code_expires_at > clock_timestamp() RETURNING id`,
				userID, digest[:], string(hash)).Scan(&userID)
		}
		if err != nil {
			accountError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
