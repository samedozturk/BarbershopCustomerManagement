package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

var errActiveEmployees = errors.New("owned business has active employees")

func (h *Handler) DeleteAccount() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Password string `json:"password"`
		}
		if !decode(w, r, &input) || input.Password == "" {
			writeError(w, http.StatusBadRequest, "password is required")
			return
		}
		userID, _ := UserID(r.Context())
		if err := h.service.repo.deleteAccount(r.Context(), userID, input.Password); err != nil {
			accountError(w, r, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func accountError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows), errors.Is(err, errInvalidCredentials):
		writeError(w, http.StatusUnauthorized, "invalid credentials")
	case errors.Is(err, errActiveEmployees):
		writeError(w, http.StatusConflict, "remove active employees from all owned businesses before deleting the account")
	default:
		slog.ErrorContext(r.Context(), "account operation failed", "path", r.URL.Path)
		writeError(w, http.StatusInternalServerError, "account operation failed")
	}
}

func (r repository) deleteAccount(ctx context.Context, userID int64, password string) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var hash string
	if err := tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1 AND deleted_at IS NULL FOR UPDATE`,
		userID).Scan(&hash); err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return errInvalidCredentials
	}
	// Invitation acceptance takes a shared lock on the same owner membership.
	if _, err := tx.Exec(ctx, `SELECT id FROM business_memberships
		WHERE user_id = $1 AND role = 'owner' AND removed_at IS NULL ORDER BY id FOR UPDATE`, userID); err != nil {
		return err
	}
	var hasEmployees bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM business_memberships owner
		JOIN business_memberships employee ON employee.business_id = owner.business_id
		WHERE owner.user_id = $1 AND owner.role = 'owner' AND owner.removed_at IS NULL
			AND employee.role = 'employee' AND employee.removed_at IS NULL
	)`, userID).Scan(&hasEmployees); err != nil {
		return err
	}
	if hasEmployees {
		return errActiveEmployees
	}
	if _, err := tx.Exec(ctx, `UPDATE business_invitations i SET revoked_at = now()
		FROM business_memberships m
		WHERE m.user_id = $1 AND m.role = 'owner' AND m.removed_at IS NULL
			AND i.business_id = m.business_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE business_memberships SET removed_at = now()
		WHERE user_id = $1 AND removed_at IS NULL`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM join_requests WHERE user_id = $1 AND status = 'pending'`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM push_tokens WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM platform_admins WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE users SET deleted_at = now(), email = NULL,
		password_hash = NULL, recovery_code_hash = NULL, reset_code_expires_at = NULL,
		reset_last_requested_at = NULL, reset_hour_started_at = NULL, reset_hour_count = 0 WHERE id = $1`, userID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
