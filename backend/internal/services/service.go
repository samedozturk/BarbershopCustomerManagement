package services

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

var (
	errNotMember    = errors.New("business membership required")
	errNotOwner     = errors.New("business owner required")
	errNotFound     = errors.New("service not found")
	errInvalidInput = errors.New("invalid service input")
	validPrice      = regexp.MustCompile(`^(0|[1-9][0-9]{0,7})(\.[0-9]{1,2})?$`)
)

type service struct{ repo repository }

func (s service) list(ctx context.Context, businessID, userID int64) ([]item, error) {
	if businessID < 1 || userID < 1 {
		return nil, errNotMember
	}
	return s.repo.list(ctx, businessID, userID)
}

func (s service) create(ctx context.Context, businessID, userID int64, name string, price json.Number) (item, error) {
	name = strings.TrimSpace(name)
	if businessID < 1 || userID < 1 {
		return item{}, errNotOwner
	}
	p := price.String()
	if name == "" || !validPrice.MatchString(p) {
		return item{}, errInvalidInput
	}
	return s.repo.create(ctx, businessID, userID, name, p)
}

func (s service) update(ctx context.Context, businessID, serviceID, userID int64, name string, price json.Number, active bool) (item, error) {
	name = strings.TrimSpace(name)
	if businessID < 1 || serviceID < 1 || userID < 1 {
		return item{}, errNotOwner
	}
	p := price.String()
	if name == "" || !validPrice.MatchString(p) {
		return item{}, errInvalidInput
	}
	return s.repo.update(ctx, businessID, serviceID, userID, name, p, active)
}
