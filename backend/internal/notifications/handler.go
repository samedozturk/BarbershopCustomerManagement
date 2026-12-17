package notifications

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"

	"barbershop/internal/auth"
	"barbershop/internal/platform/database"
	"github.com/jackc/pgx/v5"
)

var expoToken = regexp.MustCompile(`^(ExponentPushToken|ExpoPushToken)\[[A-Za-z0-9_-]{1,200}\]$`)

func Tokens(db *database.DB) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userID, ok := auth.UserID(r.Context())
		if !ok {
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		var input struct {
			Token    string `json:"token"`
			Platform string `json:"platform"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
		if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || !expoToken.MatchString(input.Token) ||
			(r.Method == http.MethodPost && input.Platform != "ios" && input.Platform != "android") {
			http.Error(w, "invalid push token or platform", http.StatusBadRequest)
			return
		}
		ctx := r.Context()
		tx, err := db.Begin(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "push token transaction failed")
			http.Error(w, "could not update push token", http.StatusInternalServerError)
			return
		}
		defer tx.Rollback(ctx)

		if r.Method == http.MethodDelete {
			_, err = tx.Exec(ctx, `DELETE FROM push_tokens WHERE user_id = $1 AND token = $2`, userID, input.Token)
		} else {
			var activeUser int64
			err = tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, userID).Scan(&activeUser)
			if errors.Is(err, pgx.ErrNoRows) {
				http.Error(w, "authentication required", http.StatusUnauthorized)
				return
			}
			if err == nil {
				_, err = tx.Exec(ctx, `INSERT INTO push_tokens (user_id, token, platform)
					VALUES ($1, $2, $3) ON CONFLICT (token) DO UPDATE
					SET user_id = EXCLUDED.user_id, platform = EXCLUDED.platform, updated_at = now()`, userID, input.Token, input.Platform)
			}
			if err == nil {
				_, err = tx.Exec(ctx, `DELETE FROM push_outbox o USING business_memberships m
					WHERE o.token = $1 AND m.id = o.membership_id AND m.user_id <> $2`, input.Token, userID)
			}
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		if err != nil {
			slog.ErrorContext(ctx, "push token update failed")
			http.Error(w, "could not update push token", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
