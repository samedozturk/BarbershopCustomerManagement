package customers

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

type duplicate struct {
	ID           int64      `json:"customer_id"`
	Name         string     `json:"name"`
	Visits       int        `json:"visits"`
	Last         *time.Time `json:"last_visit"`
	TargetVisits int        `json:"target_visits"`
	TargetName   string     `json:"target_name"`
	TargetLast   *time.Time `json:"target_last_visit"`
	LastServices []string   `json:"last_services"`
	Version      string     `json:"version"`
}

// Require three disjoint pairs. A single matching view cannot vote three times.
// Compare original profiles only, never learned, revoked or cross-model samples.
func duplicates(ctx context.Context, tx pgx.Tx, business, target, source int64) ([]duplicate, error) {
	rows, err := tx.Query(ctx, `WITH faces AS MATERIALIZED (
        SELECT f.id,f.customer_id,f.embedding FROM face_embeddings f
        JOIN customers c ON c.business_id=f.business_id AND c.id=f.customer_id
        WHERE f.business_id=$1 AND c.deleted_at IS NULL AND NOT f.learned AND f.revoked_at IS NULL
        AND f.model_version='sface-2021dec-yunet-2023mar-v1' AND vector_dims(f.embedding)=128
        AND (c.id=$2 OR (c.is_guest AND c.phone IS NULL AND ($3::bigint=0 OR c.id=$3)))
    ), pairs AS MATERIALIZED (
        SELECT b.customer_id AS guest,a.id AS x,b.id AS y FROM faces a CROSS JOIN faces b
        WHERE a.customer_id=$2 AND b.customer_id<>$2 AND (a.embedding <=> b.embedding)<=0.35
    ), matches AS (
        SELECT DISTINCT p.guest FROM pairs p JOIN pairs q ON p.guest=q.guest AND p.x<q.x AND p.y<>q.y
        JOIN pairs r ON p.guest=r.guest AND q.x<r.x AND r.y NOT IN (p.y,q.y)
    )
    SELECT g.id,g.name,gh.n,gh.last_at,th.n,t.name,th.last_at,
        ARRAY(SELECT s.name FROM visit_services vs JOIN services s ON s.business_id=vs.business_id AND s.id=vs.service_id
            WHERE vs.business_id=$1 AND vs.visit_id=(SELECT id FROM visits WHERE business_id=$1 AND customer_id=g.id
            AND cancelled_at IS NULL ORDER BY visited_at DESC,id DESC LIMIT 1) ORDER BY s.name),
        concat_ws('-',g.xmin,t.xmin,gh.n,gh.last_at,th.n,th.last_at,
            (SELECT max(id) FROM faces WHERE customer_id=g.id),(SELECT max(id) FROM faces WHERE customer_id=t.id))
    FROM matches JOIN customers g ON g.business_id=$1 AND g.id=matches.guest
    JOIN customers t ON t.business_id=$1 AND t.id=$2
    CROSS JOIN LATERAL (SELECT count(*) n,max(visited_at) last_at FROM visits
        WHERE business_id=$1 AND customer_id=g.id AND cancelled_at IS NULL) gh
    CROSS JOIN LATERAL (SELECT count(*) n,max(visited_at) last_at FROM visits
        WHERE business_id=$1 AND customer_id=t.id AND cancelled_at IS NULL) th
    ORDER BY gh.last_at DESC NULLS LAST,g.id LIMIT 10`, business, target, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []duplicate{}
	for rows.Next() {
		var d duplicate
		if err = rows.Scan(&d.ID, &d.Name, &d.Visits, &d.Last, &d.TargetVisits, &d.TargetName, &d.TargetLast, &d.LastServices, &d.Version); err != nil {
			return nil, err
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

func (h *Handler) Duplicates() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.profileAction(w, r, true, func(tx pgx.Tx, business, member, target int64, role string) (any, error) {
			items, err := duplicates(r.Context(), tx, business, target, 0)
			return map[string]any{"items": items}, err
		})
	})
}

func (h *Handler) MergeGuest() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			Source  int64  `json:"guest_id"`
			Version string `json:"version"`
			Confirm bool   `json:"confirm"`
		}
		if !decodeJSON(w, r, &input) || !input.Confirm || input.Source < 1 || input.Version == "" {
			writeError(w, 400, "preview and confirmation required")
			return
		}
		h.profileAction(w, r, true, func(tx pgx.Tx, business, member, target int64, role string) (any, error) {
			ctx := r.Context()
			source := input.Source
			tag, err := tx.Exec(ctx, `SELECT id FROM customers WHERE business_id=$1 AND id IN ($2,$3) AND deleted_at IS NULL ORDER BY id FOR UPDATE`, business, target, source)
			if err != nil {
				return nil, err
			}
			if tag.RowsAffected() != 2 {
				return nil, pgx.ErrNoRows
			}
			items, err := duplicates(ctx, tx, business, target, source)
			if err != nil {
				return nil, err
			}
			if len(items) != 1 || items[0].Version != input.Version {
				return nil, errProfileChanged
			}
			var busy bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM service_sessions s WHERE s.business_id=$1
                AND s.status='pending' AND (s.suggested_customer_id=$2 OR EXISTS(
                    SELECT 1 FROM service_session_candidates sc WHERE sc.business_id=$1 AND sc.session_id=s.id AND sc.customer_id=$2)))
                OR EXISTS(SELECT 1 FROM face_enrollment_jobs WHERE business_id=$1 AND customer_id IN ($2,$3) AND status='pending')`, business, source, target).Scan(&busy)
			if err != nil {
				return nil, err
			}
			if busy {
				return nil, errProfileChanged
			}
			// Reassign visits in place. Preserve prices, assignees, cancellations and visit IDs.
			for _, query := range []string{
				`UPDATE visits SET customer_id=$3 WHERE business_id=$1 AND customer_id=$2`,
				`UPDATE visit_return_ratings SET customer_id=$3 WHERE business_id=$1 AND customer_id=$2`,
				`UPDATE service_sessions SET suggested_customer_id=$3 WHERE business_id=$1 AND suggested_customer_id=$2`,
				`INSERT INTO customer_notes(business_id,customer_id,membership_id,note,revision)
                    SELECT business_id,$3,membership_id,note,revision+1 FROM customer_notes WHERE business_id=$1 AND customer_id=$2
                    ON CONFLICT (business_id,customer_id,membership_id) DO UPDATE
                    SET note=concat_ws(chr(10),nullif(customer_notes.note,''),nullif(excluded.note,'')),revision=customer_notes.revision+1`,
				`DELETE FROM customer_return_forecasts WHERE business_id=$1 AND customer_id IN ($2,$3)`,
			} {
				if _, err = tx.Exec(ctx, query, business, source, target); err != nil {
					return nil, err
				}
			}
			// Keep only the destination's verified profile. Do not expand it from a duplicate.
			for _, query := range []string{
				`DELETE FROM service_session_candidates WHERE business_id=$1 AND customer_id=$2`,
				`DELETE FROM face_embeddings WHERE business_id=$1 AND customer_id=$2`,
				`UPDATE customers SET name='Birleştirilmiş misafir',deleted_at=now() WHERE business_id=$1 AND id=$2`,
			} {
				if _, err = tx.Exec(ctx, query, business, source); err != nil {
					return nil, err
				}
			}
			return map[string]int64{"customer_id": target}, nil
		})
	})
}
