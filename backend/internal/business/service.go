package business

import (
	"context"
	"errors"
	"strings"
)

var errInvalidInput = errors.New("invalid business name")

type service struct{ repo repository }

func (s service) create(ctx context.Context, userID int64, name string) (int64, string, error) {
	name = strings.TrimSpace(name)
	if userID < 1 || name == "" {
		return 0, "", errInvalidInput
	}
	id, err := s.repo.createWithOwner(ctx, userID, name)
	return id, name, err
}

func (s service) list(ctx context.Context, userID int64) ([]membership, error) {
	return s.repo.listForUser(ctx, userID)
}

func (s service) delete(ctx context.Context, userID, businessID int64) error {
	if userID < 1 || businessID < 1 {
		return errNotBusinessOwner
	}
	return s.repo.deleteOwned(ctx, businessID, userID)
}
