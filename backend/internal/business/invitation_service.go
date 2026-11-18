package business

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"
)

var (
	errNotBusinessOwner      = errors.New("user is not a business owner")
	errInvalidInvitation     = errors.New("invitation is invalid or expired")
	errAlreadyBusinessMember = errors.New("user is already a business member")
)

const invitationLifetime = 72 * time.Hour

type invitationService struct{ repo invitationRepository }

func (s invitationService) create(ctx context.Context, businessID, userID int64) (int64, string, time.Time, error) {
	if businessID < 1 || userID < 1 {
		return 0, "", time.Time{}, errNotBusinessOwner
	}

	secret := make([]byte, 6)
	if _, err := rand.Read(secret); err != nil {
		return 0, "", time.Time{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(secret)
	hash := sha256.Sum256([]byte(token))
	expiresAt := time.Now().UTC().Add(invitationLifetime)
	id, err := s.repo.create(ctx, businessID, userID, hash[:], expiresAt)
	return id, token, expiresAt, err
}

func (s invitationService) accept(ctx context.Context, userID int64, token string) (int64, error) {
	if userID < 1 || token == "" || len(token) > 128 {
		return 0, errInvalidInvitation
	}
	hash := sha256.Sum256([]byte(token))
	return s.repo.accept(ctx, userID, hash[:])
}

func (s invitationService) revoke(ctx context.Context, businessID, invitationID, userID int64) error {
	if businessID < 1 || invitationID < 1 || userID < 1 {
		return errInvalidInvitation
	}
	return s.repo.revoke(ctx, businessID, invitationID, userID)
}

func (s invitationService) list(ctx context.Context, businessID, userID int64) ([]invitationSummary, error) {
	if businessID < 1 || userID < 1 {
		return nil, errNotBusinessOwner
	}
	return s.repo.list(ctx, businessID, userID)
}
