package customers

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) ChangeCustomer() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessID, userID, ok := requestIDs(w, r)
		if !ok {
			return
		}
		customerID, ok := readCustomerID(w, r)
		if !ok {
			return
		}
		var err error

		var id int64
		if r.Method == http.MethodDelete {
			err = h.deleteCustomer(r.Context(), businessID, userID, customerID)
		} else {
			input, ok := readCustomerInput(w, r)
			if !ok {
				return
			}
			err = h.db.QueryRow(r.Context(), `
				WITH member AS (
					SELECT id, role FROM business_memberships WHERE business_id = $1 AND user_id = $2
						AND removed_at IS NULL FOR SHARE
				)
				UPDATE customers c SET name = CASE WHEN c.is_guest AND $4=c.name AND NULLIF($5::text, '') IS NOT NULL THEN 'Müşteri #' || c.id ELSE $4 END,
                phone = NULLIF($5::text, ''), is_guest = c.is_guest AND $4=c.name AND NULLIF($5::text, '') IS NULL
				WHERE c.business_id = $1 AND c.id = $3 AND c.deleted_at IS NULL
				AND EXISTS (SELECT 1 FROM member m WHERE `+VisibleCustomerSQL+`)
				RETURNING c.id`, businessID, userID, customerID, input.Name, input.Phone).Scan(&id)
		}
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			writeError(w, http.StatusNotFound, "customer not found or access required")
		case IsDuplicatePhone(err):
			writeError(w, http.StatusConflict, DuplicatePhoneMessage)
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
		), removed_candidates AS (
            DELETE FROM service_session_candidates WHERE business_id=$1 AND customer_id IN (SELECT id FROM removed)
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
