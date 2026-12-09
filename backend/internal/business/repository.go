package business

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type beginner interface {
	Begin(context.Context) (pgx.Tx, error)
}

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type store interface {
	beginner
	queryer
	queryRower
}

type queryRower interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

type membership struct {
	BusinessID int64  `json:"business_id"`
	Name       string `json:"name"`
	Role       string `json:"role"`
}

type repository struct{ db store }

func (r repository) createWithOwner(ctx context.Context, userID int64, name string) (int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, userID).Scan(&userID); err != nil {
		return 0, err
	}

	var businessID int64
	if err := tx.QueryRow(ctx, "INSERT INTO businesses (name) VALUES ($1) RETURNING id", name).Scan(&businessID); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx,
		"INSERT INTO business_memberships (business_id, user_id, role) VALUES ($1, $2, 'owner')",
		businessID, userID,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return businessID, nil
}

func (r repository) listForUser(ctx context.Context, userID int64) ([]membership, error) {
	rows, err := r.db.Query(ctx, `
		SELECT b.id, b.name, bm.role
		FROM businesses b
		JOIN business_memberships bm ON bm.business_id = b.id
		WHERE bm.user_id = $1 AND bm.removed_at IS NULL
		ORDER BY b.name, b.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]membership, 0)
	for rows.Next() {
		var item membership
		if err := rows.Scan(&item.BusinessID, &item.Name, &item.Role); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r repository) deleteOwned(ctx context.Context, businessID, userID int64) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var membershipID int64
	err = tx.QueryRow(ctx, `
		SELECT id FROM business_memberships
		WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL AND role = 'owner'
		FOR UPDATE`, businessID, userID).Scan(&membershipID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotBusinessOwner
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM business_invitations WHERE business_id = $1", businessID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM join_requests WHERE business_id = $1", businessID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM service_sessions WHERE business_id = $1", businessID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM visits WHERE business_id = $1", businessID); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, "DELETE FROM businesses WHERE id = $1 RETURNING id", businessID).Scan(&businessID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
