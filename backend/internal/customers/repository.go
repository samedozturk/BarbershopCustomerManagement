package customers

import (
	"context"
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

const visibleCustomer = `(m.role = 'owner' OR c.created_by_membership_id = m.id OR EXISTS (
	SELECT 1 FROM visits v WHERE v.business_id = c.business_id AND v.customer_id = c.id
	AND v.employee_membership_id = m.id AND v.cancelled_at IS NULL))`

func (h *Handler) create(ctx context.Context, businessID, userID int64, input customerInput) (customer, error) {
	var item customer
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

func (h *Handler) get(ctx context.Context, businessID, userID, customerID int64) (customer, error) {
	var item customer
	err := h.db.QueryRow(ctx, `
		SELECT c.id, c.name, c.phone, c.created_at::text
		FROM customers c JOIN business_memberships m ON m.business_id = c.business_id
		WHERE c.business_id = $1 AND m.user_id = $2 AND c.id = $3
		AND m.removed_at IS NULL AND c.deleted_at IS NULL AND `+visibleCustomer, businessID, userID, customerID).
		Scan(&item.ID, &item.Name, &item.Phone, &item.CreatedAt)
	return item, err
}

func (h *Handler) search(ctx context.Context, businessID, userID int64, query string, page, pageSize int64) (customerPage, error) {
	result := customerPage{Items: []customer{}, Page: page, PageSize: pageSize}
	var member bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL)`, businessID, userID).Scan(&member); err != nil {
		return result, err
	}
	if !member {
		return result, errNotMember
	}
	const visible = `
		FROM customers c
		JOIN business_memberships m ON m.business_id = c.business_id AND m.user_id = $3 AND m.removed_at IS NULL
		WHERE c.business_id = $1 AND c.deleted_at IS NULL
		AND ($2 = '' OR c.name ILIKE '%' || $2 || '%' OR COALESCE(c.phone, '') ILIKE '%' || $2 || '%')
		AND ` + visibleCustomer
	if err := h.db.QueryRow(ctx, `SELECT count(*)`+visible, businessID, query, userID).Scan(&result.Total); err != nil {
		return result, err
	}
	offset := (page - 1) * pageSize
	rows, err := h.db.Query(ctx, `SELECT c.id, c.name, c.phone, c.created_at::text`+visible+`
		ORDER BY c.name, c.id LIMIT $4 OFFSET $5`, businessID, query, userID, pageSize, offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item customer
		if err := rows.Scan(&item.ID, &item.Name, &item.Phone, &item.CreatedAt); err != nil {
			return result, err
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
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
			SELECT DISTINCT ON (customer_id) customer_id, embedding <=> $2::vector AS distance
			FROM face_embeddings
			WHERE business_id = $1 AND EXISTS (
				SELECT 1 FROM business_memberships m WHERE m.business_id = face_embeddings.business_id
				AND m.user_id = $4 AND m.removed_at IS NULL AND (m.role = 'owner' OR EXISTS (
					SELECT 1 FROM visits v WHERE v.business_id = m.business_id AND v.customer_id = face_embeddings.customer_id
					AND v.employee_membership_id = m.id AND v.cancelled_at IS NULL)))
				AND model_version = $3 AND vector_dims(embedding) = vector_dims($2::vector) AND revoked_at IS NULL AND consented_at IS NOT NULL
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
