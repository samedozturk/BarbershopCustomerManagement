package customers

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

var errProfileChanged = errors.New("profile changed")

type profileAction func(pgx.Tx, int64, int64, int64, string) (any, error)

// Lock membership and resolve visibility inside the transaction, including note writes.
func (h *Handler) profileAction(w http.ResponseWriter, r *http.Request, ownerOnly bool, action profileAction) {
	business, user, ok := requestIDs(w, r)
	if !ok {
		return
	}
	id, ok := readCustomerID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	run := func() (any, error) {
		tx, err := h.db.Begin(ctx)
		if err != nil {
			return nil, err
		}
		defer tx.Rollback(context.Background())
		var member int64
		var role string
		err = tx.QueryRow(ctx, `SELECT id,role FROM business_memberships WHERE business_id=$1 AND user_id=$2 AND removed_at IS NULL FOR SHARE`, business, user).Scan(&member, &role)
		if err != nil {
			return nil, err
		}
		if ownerOnly && role != "owner" {
			return nil, pgx.ErrNoRows
		}
		// Merge takes both customer locks in ID order instead.
		if !ownerOnly || r.Method == http.MethodGet {
			if err = LockVisible(ctx, tx, business, member, role, id); err != nil {
				return nil, err
			}
		}
		result, err := action(tx, business, member, id, role)
		if err != nil {
			return nil, err
		}
		return result, tx.Commit(ctx)
	}
	result, err := run()
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, 404, "profile not found or access required")
	case errors.Is(err, errProfileChanged):
		writeError(w, 409, "profile changed, refresh before retrying")
	case err != nil:
		slog.ErrorContext(ctx, "customer profile operation failed", "route", r.Pattern)
		writeError(w, 500, "could not complete customer operation")
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, 200, result)
	}
}

func (h *Handler) Card() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.profileAction(w, r, false, func(tx pgx.Tx, business, member, id int64, role string) (any, error) {
			var data json.RawMessage
			err := tx.QueryRow(r.Context(), `WITH history AS MATERIALIZED (
                SELECT v.id,v.visited_at,(v.visited_at AT TIME ZONE 'Europe/Istanbul')::date AS day,
                    coalesce(sum(vs.price),0) AS amount
                FROM visits v LEFT JOIN visit_services vs ON vs.business_id=v.business_id AND vs.visit_id=v.id
                WHERE v.business_id=$1 AND v.customer_id=$2 AND v.cancelled_at IS NULL AND v.visited_at<=now()
                    AND ($4='owner' OR v.employee_membership_id=$3)
                GROUP BY v.id
            ), recent AS (SELECT * FROM history ORDER BY visited_at DESC,id DESC LIMIT 5),
            services_used AS (
                SELECT s.id,s.name,s.active,count(*) AS uses,max(v.visited_at) AS last_used
                FROM recent v JOIN visit_services vs ON vs.business_id=$1 AND vs.visit_id=v.id
                JOIN services s ON s.business_id=$1 AND s.id=vs.service_id GROUP BY s.id
            ), picks AS (
                SELECT id AS service_id,name,uses FROM services_used WHERE active
                ORDER BY uses DESC,last_used DESC,id LIMIT 3
            )
            SELECT json_build_object(
                'visit_count',count(*),'average_spend',round(avg(amount),2)::text,
                'interval_days',round((max(day)-min(day))::numeric/nullif(count(DISTINCT day)-1,0),1),
                'last_visit',max(visited_at),
                'last_services',coalesce((SELECT json_agg(s.name ORDER BY s.name) FROM visit_services vs
                    JOIN services s ON s.business_id=$1 AND s.id=vs.service_id
                    WHERE vs.business_id=$1 AND vs.visit_id=(SELECT id FROM recent ORDER BY visited_at DESC,id DESC LIMIT 1)),'[]'),
                'suggestions',coalesce((SELECT json_agg(picks) FROM picks),'[]'),
                'note',coalesce((SELECT note FROM customer_notes WHERE business_id=$1 AND customer_id=$2 AND membership_id=$3),''),
                'revision',coalesce((SELECT revision FROM customer_notes WHERE business_id=$1 AND customer_id=$2 AND membership_id=$3),0)
            ) FROM history`, business, id, member, role).Scan(&data)
			return data, err
		})
	})
}

func (h *Handler) SaveNote() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Note     *string `json:"note"`
			Revision *int64  `json:"revision"`
		}
		if !decodeJSON(w, r, &input) || input.Note == nil || input.Revision == nil || *input.Revision < 0 || utf8.RuneCountInString(*input.Note) > 4000 || strings.ContainsRune(*input.Note, 0) {
			writeError(w, 400, "invalid note or revision")
			return
		}
		h.profileAction(w, r, false, func(tx pgx.Tx, business, member, id int64, role string) (any, error) {
			var revision int64
			query := `UPDATE customer_notes SET note=$4,revision=revision+1 WHERE business_id=$1 AND customer_id=$2 AND membership_id=$3 AND revision=$5 RETURNING revision`
			args := []any{business, id, member, strings.TrimSpace(*input.Note)}
			if *input.Revision == 0 {
				query = `INSERT INTO customer_notes(business_id,customer_id,membership_id,note) VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING RETURNING revision`
			} else {
				args = append(args, *input.Revision)
			}
			err := tx.QueryRow(r.Context(), query, args...).Scan(&revision)
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, errProfileChanged
			}
			return map[string]int64{"revision": revision}, err
		})
	})
}
