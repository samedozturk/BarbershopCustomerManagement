package visits

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	errCameraNotAssigned = errors.New("camera has no active barber assignment")
	errNotMember         = errors.New("business membership required")
	errNotFound          = errors.New("service session or related record not found")
	errNotPending        = errors.New("service session is not pending")
	errInvalidInput      = errors.New("invalid confirmation input")
)

type service struct{ repo repository }

func (s service) listSessions(ctx context.Context, businessID, userID int64, archived bool) ([]sessionItem, error) {
	if businessID < 1 || userID < 1 {
		return nil, errNotMember
	}
	return s.repo.listSessions(ctx, businessID, userID, archived)
}

func (s service) listVisits(ctx context.Context, businessID, userID int64, customerID *int64, page, pageSize int64, bounds visitDateBounds) (visitHistoryPage, error) {
	if businessID < 1 || userID < 1 || (customerID != nil && *customerID < 1) || page < 1 || pageSize < 1 || pageSize > 50 || page-1 > (1<<63-1)/pageSize {
		return visitHistoryPage{}, errInvalidInput
	}
	return s.repo.listVisits(ctx, businessID, userID, customerID, page, pageSize, bounds)
}

func (s service) createManualVisit(ctx context.Context, businessID, userID int64, input confirmInput) (int64, error) {
	if businessID < 1 || userID < 1 {
		return 0, errNotMember
	}
	if input.Quick != nil {
		return 0, errInvalidInput
	}
	if err := validateRecordInput(&input); err != nil {
		return 0, err
	}
	return s.repo.createManualVisit(ctx, businessID, userID, input)
}

func (s service) createSession(ctx context.Context, businessID, userID int64, input createSessionInput) (int64, error) {
	if businessID < 1 || userID < 1 {
		return 0, errNotMember
	}
	cameraKey := strings.TrimSpace(input.CameraKey)
	if cameraKey == "" || len([]rune(cameraKey)) > 100 {
		return 0, errInvalidInput
	}
	startedAt, err := time.Parse(time.RFC3339, input.StartedAt)
	if err != nil {
		return 0, errInvalidInput
	}
	endedAt, err := time.Parse(time.RFC3339, input.EndedAt)
	if err != nil || !startedAt.Before(endedAt) {
		return 0, errInvalidInput
	}
	if input.SuggestedCustomerID != nil && *input.SuggestedCustomerID < 1 {
		return 0, errInvalidInput
	}
	return s.repo.createSession(ctx, businessID, userID, startedAt, endedAt, cameraKey, input.SuggestedCustomerID)
}

func (s service) confirmSession(ctx context.Context, businessID, userID, sessionID int64, input confirmInput) (int64, bool, error) {
	if businessID < 1 || userID < 1 {
		return 0, false, errNotMember
	}
	if sessionID < 1 {
		return 0, false, errInvalidInput
	}
	if err := validateRecordInput(&input); err != nil {
		return 0, false, err
	}
	return s.repo.confirmSession(ctx, businessID, userID, sessionID, input)
}

func (s service) dismissSession(ctx context.Context, businessID, userID, sessionID int64, revision int, noService bool) error {
	if businessID < 1 || userID < 1 {
		return errNotMember
	}
	if sessionID < 1 {
		return errNotFound
	}
	return s.repo.dismissSession(ctx, businessID, userID, sessionID, revision, noService)
}

func validateRecordInput(input *confirmInput) error {
	choices := 0
	for _, selected := range []bool{input.CustomerID != nil, input.NewCustomer != nil, input.CreateGuest} {
		if selected {
			choices++
		}
	}
	if choices != 1 || len(input.Services) == 0 {
		return errInvalidInput
	}
	if input.CustomerID != nil && *input.CustomerID < 1 {
		return errInvalidInput
	}
	if input.NewCustomer != nil {
		input.NewCustomer.Name = strings.TrimSpace(input.NewCustomer.Name)
		if input.NewCustomer.Name == "" {
			return errInvalidInput
		}
		if input.NewCustomer.Phone != nil {
			phone := strings.TrimSpace(*input.NewCustomer.Phone)
			input.NewCustomer.Phone = &phone
		}
	}
	return validateServiceIDs(input.Services)
}

func validateServiceIDs(ids []int64) error {
	if len(ids) == 0 {
		return errInvalidInput
	}
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id < 1 {
			return errInvalidInput
		}
		if _, exists := seen[id]; exists {
			return errInvalidInput
		}
		seen[id] = struct{}{}
	}
	return nil
}
