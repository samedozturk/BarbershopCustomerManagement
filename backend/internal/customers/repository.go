package customers

import (
	"context"
	_ "embed"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	errNotMember         = errors.New("business membership required")
	errInvalidPagination = errors.New("invalid pagination")
)

type store interface {
	Begin(context.Context) (pgx.Tx, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type faceCandidate struct {
	CustomerID int64   `json:"customer_id"`
	Distance   float64 `json:"distance"`
}

// VisibleCustomerSQL scopes a customer (c) to an active member (m) of the same business.
const VisibleCustomerSQL = `(m.role = 'owner' OR c.created_by_membership_id = m.id OR EXISTS (
	SELECT 1 FROM visits v WHERE v.business_id = c.business_id AND v.customer_id = c.id
	AND v.employee_membership_id = m.id AND v.cancelled_at IS NULL))`

//go:embed segment.sql
var segmentSQL string

func (h *Handler) create(ctx context.Context, businessID, userID int64, input customerInput) (customer, error) {
	if input.CreateGuest {
		tx, err := h.db.Begin(ctx)
		if err != nil {
			return customer{}, err
		}
		defer tx.Rollback(context.Background())
		var member int64
		if err := tx.QueryRow(ctx, `SELECT id FROM business_memberships WHERE business_id=$1 AND user_id=$2 AND removed_at IS NULL FOR SHARE`, businessID, userID).Scan(&member); err != nil {
			return customer{}, err
		}
		item, err := CreateGuest(ctx, tx, businessID, member)
		if err != nil {
			return customer{}, err
		}
		return item, tx.Commit(ctx)
	}
	item := customer{Segment: "insufficient"}
	err := h.db.QueryRow(ctx, `
		WITH member AS (
			SELECT id FROM business_memberships WHERE business_id = $1 AND user_id = $2
			AND removed_at IS NULL FOR SHARE
		)
		INSERT INTO customers (business_id, name, phone, created_by_membership_id)
		SELECT $1, $3, NULLIF($4::text, ''), id FROM member
		RETURNING id, name, phone, created_at::text`, businessID, userID, input.Name, input.Phone).
		Scan(&item.ID, &item.Name, &item.Phone, &item.CreatedAt)
	return item, err
}

// CreateGuest uses the caller's locked membership and transaction.
func CreateGuest(ctx context.Context, tx pgx.Tx, businessID, membershipID int64) (customer, error) {
	item := customer{Segment: "insufficient", IsGuest: true}
	err := tx.QueryRow(ctx, `INSERT INTO customers (business_id,name,created_by_membership_id,is_guest)
        VALUES ($1,'Misafir',$2,true) RETURNING id,created_at::text`, businessID, membershipID).Scan(&item.ID, &item.CreatedAt)
	if err == nil {
		err = tx.QueryRow(ctx, `UPDATE customers SET name='Misafir #' || id WHERE business_id=$1 AND id=$2 RETURNING name`, businessID, item.ID).Scan(&item.Name)
	}
	return item, err
}

func (h *Handler) get(ctx context.Context, businessID, userID, customerID int64) (customer, error) {
	var item customer
	err := h.db.QueryRow(ctx, `
		SELECT c.id, c.name, c.phone, c.created_at::text, s.segment, s.last_visit_at, s.days_since_last_visit, c.is_guest
		FROM customers c JOIN business_memberships m ON m.business_id = c.business_id
		`+segmentSQL+`
		WHERE c.business_id = $1 AND m.user_id = $2 AND c.id = $3
		AND m.removed_at IS NULL AND c.deleted_at IS NULL AND `+VisibleCustomerSQL, businessID, userID, customerID).
		Scan(&item.ID, &item.Name, &item.Phone, &item.CreatedAt, &item.Segment, &item.LastVisitAt, &item.DaysSinceLastVisit, &item.IsGuest)
	return item, err
}

func (h *Handler) search(ctx context.Context, businessID, userID int64, query, segment string, page, pageSize int64, guest string) (customerPage, error) {
	var result customerPage
	err := h.db.QueryRow(ctx, `
		WITH member AS (
			SELECT business_id, id, role FROM business_memberships
			WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL
		), visible AS (
			SELECT c.* FROM customers c JOIN member m USING (business_id)
			WHERE c.deleted_at IS NULL AND (NULLIF($8::text, '') IS NULL OR c.is_guest = NULLIF($8::text, '')::boolean)
			AND ($3 = '' OR c.name ILIKE '%' || $3 || '%' OR COALESCE(c.phone, '') ILIKE '%' || $3 || '%')
			AND `+VisibleCustomerSQL+`
		), candidates AS (
			SELECT * FROM visible ORDER BY name, id
			LIMIT CASE WHEN $4 = '' THEN $6::bigint END
			OFFSET CASE WHEN $4 = '' THEN $7::bigint ELSE 0 END
		), profiles AS (
			SELECT c.id AS customer_id, c.name, c.phone, c.created_at::text AS created_at,
				s.segment, s.last_visit_at, s.days_since_last_visit, c.is_guest
			FROM candidates c JOIN member m USING (business_id)
			`+segmentSQL+`
			WHERE $4 = '' OR s.segment = $4
		), selected AS (
			SELECT * FROM profiles ORDER BY name, customer_id
			LIMIT $6 OFFSET CASE WHEN $4 = '' THEN 0 ELSE $7 END
		)
		SELECT jsonb_build_object(
			'items', COALESCE((SELECT jsonb_agg(to_jsonb(p) ORDER BY p.name, p.customer_id) FROM selected p), '[]'::jsonb),
			'page', $5::bigint, 'page_size', $6,
			'total', CASE WHEN $4 = '' THEN (SELECT count(*) FROM visible) ELSE (SELECT count(*) FROM profiles) END
		)
		FROM member`, businessID, userID, query, segment, page, pageSize, (page-1)*pageSize, guest).Scan(&result)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, errNotMember
	}
	return result, err
}

func (h *Handler) matchFace(ctx context.Context, businessID, userID int64, modelVersion, embedding string) ([]faceCandidate, error) {
	var member bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL)`, businessID, userID).Scan(&member); err != nil {
		return nil, err
	}
	if !member {
		return nil, errNotMember
	}
	rows, err := h.db.Query(ctx, `
		SELECT customer_id, distance
		FROM (
			SELECT DISTINCT ON (customer_id) customer_id, CASE WHEN vector_dims(embedding) = vector_dims($2::vector) THEN embedding <=> $2::vector END AS distance
			FROM face_embeddings
			WHERE business_id = $1 AND EXISTS (
				SELECT 1 FROM business_memberships m WHERE m.business_id = face_embeddings.business_id
				AND m.user_id = $4 AND m.removed_at IS NULL AND (m.role = 'owner' OR EXISTS (
					SELECT 1 FROM visits v WHERE v.business_id = m.business_id AND v.customer_id = face_embeddings.customer_id
					AND v.employee_membership_id = m.id AND v.cancelled_at IS NULL)))
				AND model_version = $3 AND vector_dims(embedding) = vector_dims($2::vector) AND revoked_at IS NULL AND COALESCE(enrolled_at,consented_at) IS NOT NULL
                AND EXISTS (SELECT 1 FROM customers c WHERE c.business_id=face_embeddings.business_id
                    AND c.id=face_embeddings.customer_id AND c.deleted_at IS NULL)
			ORDER BY customer_id, distance
		) ranked
		ORDER BY distance, customer_id
		LIMIT 5`, businessID, embedding, modelVersion, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]faceCandidate, 0, 5)
	for rows.Next() {
		var item faceCandidate
		if err := rows.Scan(&item.CustomerID, &item.Distance); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
