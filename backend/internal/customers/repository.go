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

func (h *Handler) search(ctx context.Context, businessID, userID int64, query string, page, pageSize int64) (customerPage, error) {
	result := customerPage{Items: []customer{}, Page: page, PageSize: pageSize}
	var member bool
	if err := h.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL)`, businessID, userID).Scan(&member); err != nil {
		return result, err
	}
	if !member {
		return result, errNotMember
	}
	if err := h.db.QueryRow(ctx, `SELECT count(*) FROM customers WHERE business_id = $1 AND deleted_at IS NULL AND ($2 = '' OR name ILIKE '%' || $2 || '%' OR COALESCE(phone, '') ILIKE '%' || $2 || '%')`, businessID, query).Scan(&result.Total); err != nil {
		return result, err
	}
	offset := (page - 1) * pageSize
	rows, err := h.db.Query(ctx, `
		SELECT id, name, phone, created_at::text
		FROM customers
		WHERE business_id = $1 AND deleted_at IS NULL AND ($2 = '' OR name ILIKE '%' || $2 || '%' OR COALESCE(phone, '') ILIKE '%' || $2 || '%')
		ORDER BY name, id
		LIMIT $3 OFFSET $4`, businessID, query, pageSize, offset)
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
			WHERE business_id = $1 AND model_version = $3 AND vector_dims(embedding) = vector_dims($2::vector) AND revoked_at IS NULL AND consented_at IS NOT NULL
			ORDER BY customer_id, distance
		) ranked
		ORDER BY distance, customer_id
		LIMIT 5`, businessID, embedding, modelVersion)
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
