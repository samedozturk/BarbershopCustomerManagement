package customers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) ChangeCustomer() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		customerID, err := strconv.ParseInt(r.PathValue("customerID"), 10, 64)
		if err != nil || customerID < 1 {
			writeError(w, http.StatusBadRequest, "invalid customer id")
			return
		}

		var id int64
		if r.Method == http.MethodDelete {
			err = h.deleteCustomer(r.Context(), businessID, userID, customerID)
		} else {
			var input struct {
				Name  string  `json:"name"`
				Phone *string `json:"phone"`
			}
			if !decodeJSON(w, r, &input) || strings.TrimSpace(input.Name) == "" {
				writeError(w, http.StatusBadRequest, "customer name is required")
				return
			}
			if input.Phone != nil {
				phone := strings.TrimSpace(*input.Phone)
				input.Phone = &phone
			}
			err = h.db.QueryRow(r.Context(), `
				WITH member AS (
					SELECT id, role FROM business_memberships WHERE business_id = $1 AND user_id = $2
						AND removed_at IS NULL FOR SHARE
				)
				UPDATE customers SET name = $4, phone = NULLIF($5::text, '')
				WHERE business_id = $1 AND id = $3 AND deleted_at IS NULL AND EXISTS (SELECT 1 FROM member m WHERE m.role = 'owner' OR EXISTS (
					SELECT 1 FROM visits v WHERE v.business_id = customers.business_id AND v.customer_id = customers.id
					AND v.employee_membership_id = m.id AND v.cancelled_at IS NULL))
				RETURNING id`, businessID, userID, customerID, strings.TrimSpace(input.Name), input.Phone).Scan(&id)
		}
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "customer not found or access required")
		case err != nil:
			slog.ErrorContext(r.Context(), "customer change failed", "business_id", businessID)
			writeError(w, http.StatusInternalServerError, "could not change customer")
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	})
}

func (h *Handler) deleteCustomer(ctx context.Context, businessID, userID, customerID int64) error {
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	err = tx.QueryRow(ctx, `
		WITH owner AS (
			SELECT id FROM business_memberships WHERE business_id = $1 AND user_id = $2
				AND role = 'owner' AND removed_at IS NULL FOR SHARE
		), removed AS (
			UPDATE customers SET name = 'Silinmiş müşteri', phone = NULL, deleted_at = now()
			WHERE business_id = $1 AND id = $3 AND deleted_at IS NULL AND EXISTS (SELECT 1 FROM owner)
			RETURNING id
		), erased AS (
			DELETE FROM face_embeddings WHERE business_id = $1 AND customer_id IN (SELECT id FROM removed)
		)
		SELECT id FROM removed`, businessID, userID, customerID).Scan(&customerID)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM visit_return_ratings WHERE business_id = $1 AND customer_id = $2`,
		businessID, customerID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
