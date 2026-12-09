package business

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

type invitationRepository struct{ db store }

type invitationSummary struct {
	ID        int64     `json:"invitation_id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Status    string    `json:"status"`
}

func (r invitationRepository) list(ctx context.Context, businessID, userID int64) ([]invitationSummary, error) {
	var owner bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM business_memberships WHERE business_id = $1 AND user_id = $2 AND removed_at IS NULL AND role = 'owner')`, businessID, userID).Scan(&owner); err != nil {
		return nil, err
	}
	if !owner {
		return nil, errNotBusinessOwner
	}
	rows, err := r.db.Query(ctx, `
		SELECT id, created_at, expires_at,
		       CASE WHEN revoked_at IS NOT NULL THEN 'revoked'
		            WHEN expires_at <= clock_timestamp() THEN 'expired'
		            ELSE 'pending' END
		FROM business_invitations
		WHERE business_id = $1 AND accepted_at IS NULL
		ORDER BY created_at DESC, id DESC`, businessID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]invitationSummary, 0)
	for rows.Next() {
		var item invitationSummary
		if err := rows.Scan(&item.ID, &item.CreatedAt, &item.ExpiresAt, &item.Status); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r invitationRepository) create(ctx context.Context, businessID, userID int64, tokenHash []byte, expiresAt time.Time) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO business_invitations (business_id, invited_by_membership_id, token_hash, expires_at)
		SELECT $1, id, $2, $3
		FROM business_memberships
		WHERE business_id = $1 AND user_id = $4 AND removed_at IS NULL AND role = 'owner' FOR SHARE
		RETURNING business_invitations.id`, businessID, tokenHash, expiresAt, userID).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, errNotBusinessOwner
		}
		return 0, err
	}
	return id, nil
}

func (r invitationRepository) accept(ctx context.Context, userID int64, tokenHash []byte) (int64, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 AND deleted_at IS NULL FOR SHARE`, userID).Scan(&userID); err != nil {
		return 0, err
	}
	// Lock the inviter before the invitation so account deletion cannot leave a new employee behind.
	var inviterID int64
	err = tx.QueryRow(ctx, `
		SELECT m.id FROM business_invitations i
		JOIN business_memberships m ON m.business_id = i.business_id AND m.id = i.invited_by_membership_id
		WHERE i.token_hash = $1 AND m.role = 'owner' AND m.removed_at IS NULL FOR SHARE OF m`,
		tokenHash).Scan(&inviterID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, errInvalidInvitation
	}
	if err != nil {
		return 0, err
	}

	var invitationID, businessID int64
	var usable bool
	err = tx.QueryRow(ctx, `
		SELECT id, business_id,
		       expires_at > clock_timestamp() AND accepted_at IS NULL AND revoked_at IS NULL
		FROM business_invitations
		WHERE token_hash = $1
		FOR UPDATE`, tokenHash).Scan(&invitationID, &businessID, &usable)
	if err == pgx.ErrNoRows || err == nil && !usable {
		return 0, errInvalidInvitation
	}
	if err != nil {
		return 0, err
	}

	tag, err := tx.Exec(ctx,
		`INSERT INTO business_memberships (business_id, user_id, role) VALUES ($1, $2, 'employee')
		ON CONFLICT (business_id, user_id) DO UPDATE SET removed_at = NULL
		WHERE business_memberships.role = 'employee' AND business_memberships.removed_at IS NOT NULL`,
		businessID, userID,
	)
	if err != nil {
		return 0, err
	}
	if tag.RowsAffected() == 0 {
		return 0, errAlreadyBusinessMember
	}
	if _, err := tx.Exec(ctx,
		"UPDATE business_invitations SET accepted_by_user_id = $1, accepted_at = now() WHERE id = $2",
		userID, invitationID,
	); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return businessID, nil
}

func (r invitationRepository) revoke(ctx context.Context, businessID, invitationID, userID int64) error {
	var id int64
	return r.db.QueryRow(ctx, `
		UPDATE business_invitations i
		SET revoked_at = clock_timestamp()
		WHERE i.id = $1 AND i.business_id = $2
		  AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > clock_timestamp()
		  AND EXISTS (
		      SELECT 1 FROM business_memberships m
		      WHERE m.business_id = i.business_id AND m.user_id = $3 AND m.removed_at IS NULL AND m.role = 'owner'
		  )
		RETURNING i.id`, invitationID, businessID, userID).Scan(&id)
}
