package services

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type store interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type item struct {
	ID     int64  `json:"service_id"`
	Name   string `json:"name"`
	Price  string `json:"current_price"`
	Active bool   `json:"active"`
}

type repository struct{ db store }

func (r repository) list(ctx context.Context, businessID, userID int64) ([]item, error) {
	var role string
	if err := r.db.QueryRow(ctx, `SELECT role FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL`, businessID, userID).Scan(&role); errors.Is(err, pgx.ErrNoRows) {
		return nil, errNotMember
	} else if err != nil {
		return nil, err
	}
	rows, err := r.db.Query(ctx, `SELECT id, name, current_price::text, active FROM services WHERE business_id = $1 AND ($2 = 'owner' OR active) ORDER BY name, id`, businessID, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]item, 0)
	for rows.Next() {
		var v item
		if err := rows.Scan(&v.ID, &v.Name, &v.Price, &v.Active); err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

func (r repository) create(ctx context.Context, businessID, userID int64, name, price string) (item, error) {
	var v item
	err := r.db.QueryRow(ctx, `INSERT INTO services (business_id, name, current_price) SELECT $1, $3, $4 FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL AND role = 'owner' FOR SHARE RETURNING id, name, current_price::text, active`, businessID, userID, name, price).Scan(&v.ID, &v.Name, &v.Price, &v.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		return item{}, errNotOwner
	}
	return v, err
}

func (r repository) update(ctx context.Context, businessID, serviceID, userID int64, name, price string, active bool) (item, error) {
	var v item
	err := r.db.QueryRow(ctx, `WITH owner AS (
		SELECT id FROM business_memberships WHERE business_id = $1 AND user_id = $2
			AND removed_at IS NULL AND role = 'owner' FOR SHARE
	)
	UPDATE services s SET name = $4, current_price = $5, active = $6
	WHERE s.id = $3 AND s.business_id = $1 AND EXISTS (SELECT 1 FROM owner)
	RETURNING s.id, s.name, s.current_price::text, s.active`, businessID, userID, serviceID, name, price, active).Scan(&v.ID, &v.Name, &v.Price, &v.Active)
	if errors.Is(err, pgx.ErrNoRows) {
		var owner bool
		if e := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL AND role = 'owner')`, businessID, userID).Scan(&owner); e != nil {
			return item{}, e
		}
		if !owner {
			return item{}, errNotOwner
		}
		return item{}, errNotFound
	}
	return v, err
}
