package business

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"barbershop/internal/auth"

	"github.com/jackc/pgx/v5"
)

func (h *Handler) Employees() http.Handler {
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
		db := h.service.repo.db
		if r.Method == http.MethodDelete {
			membershipID, err := strconv.ParseInt(r.PathValue("membershipID"), 10, 64)
			if err != nil || membershipID < 1 {
				writeError(w, http.StatusBadRequest, "invalid membership id")
				return
			}
			err = db.QueryRow(r.Context(), `
				WITH owner AS (
					SELECT id FROM business_memberships WHERE business_id = $1 AND user_id = $2
						AND role = 'owner' AND removed_at IS NULL FOR SHARE
				)
				UPDATE business_memberships SET removed_at = now()
				WHERE business_id = $1 AND id = $3 AND role = 'employee' AND removed_at IS NULL
					AND EXISTS (SELECT 1 FROM owner)
				RETURNING id`, businessID, userID, membershipID).Scan(&membershipID)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				writeError(w, http.StatusNotFound, "employee not found or owner access required")
			case err != nil:
				slog.ErrorContext(r.Context(), "employee removal failed", "business_id", businessID)
				writeError(w, http.StatusInternalServerError, "could not remove employee")
			default:
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}

		var ownerID int64
		err = db.QueryRow(r.Context(), `SELECT id FROM business_memberships WHERE business_id = $1
			AND user_id = $2 AND role = 'owner' AND removed_at IS NULL`, businessID, userID).Scan(&ownerID)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusNotFound, "business not found or owner access required")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "employee listing failed", "business_id", businessID)
			writeError(w, http.StatusInternalServerError, "could not list employees")
			return
		}
		employees, err := h.listEmployees(r, businessID, ownerID)
		if err != nil {
			slog.ErrorContext(r.Context(), "employee listing failed", "business_id", businessID)
			writeError(w, http.StatusInternalServerError, "could not list employees")
			return
		}
		writeJSON(w, http.StatusOK, employees)
	})
}

type employee struct {
	MembershipID int64  `json:"membership_id"`
	Email        string `json:"email"`
}

func (h *Handler) listEmployees(r *http.Request, businessID, ownerID int64) ([]employee, error) {
	rows, err := h.service.repo.db.Query(r.Context(), `
		SELECT m.id, u.email FROM business_memberships m JOIN users u ON u.id = m.user_id
		WHERE m.business_id = $1 AND m.role = 'employee' AND m.removed_at IS NULL AND u.deleted_at IS NULL
			AND EXISTS (SELECT 1 FROM business_memberships WHERE business_id = $1 AND id = $2 AND removed_at IS NULL)
		ORDER BY m.id`, businessID, ownerID)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (employee, error) {
		var item employee
		err := row.Scan(&item.MembershipID, &item.Email)
		return item, err
	})
	if items == nil {
		items = []employee{}
	}
	return items, err
}
