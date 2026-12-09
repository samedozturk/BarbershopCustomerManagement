package auth

import (
	"context"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

var (
	errEmailExists        = errors.New("email already exists")
	errInvalidCredentials = errors.New("invalid credentials")
	errInvalidInput       = errors.New("invalid input")
)

type service struct {
	repo   repository
	secret []byte
}

func (s service) register(ctx context.Context, email, password string) (string, int64, error) {
	email, err := normalizeEmail(email)
	if err != nil || len(password) < 12 || len(password) > 72 {
		return "", 0, errInvalidInput
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", 0, err
	}
	id, err := s.repo.create(ctx, email, string(hash))
	if err != nil {
		return "", 0, err
	}
	token, err := s.issueToken(id, 0)
	return token, id, err
}

func (s service) login(ctx context.Context, email, password string) (string, int64, error) {
	email, err := normalizeEmail(email)
	if err != nil || password == "" {
		return "", 0, errInvalidCredentials
	}
	u, err := s.repo.findByEmail(ctx, email)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(u.passwordHash), []byte(password)) != nil {
		return "", 0, errInvalidCredentials
	}
	token, err := s.issueToken(u.id, u.tokenVersion)
	return token, u.id, err
}

func normalizeEmail(value string) (string, error) {
	email := strings.ToLower(strings.TrimSpace(value))
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed.Address != email {
		return "", errInvalidInput
	}
	return email, nil
}

type tokenClaims struct {
	jwt.RegisteredClaims
	Version int64 `json:"ver,omitempty"`
}

func (s service) issueToken(userID, version int64) (string, error) {
	now := time.Now()
	claims := tokenClaims{Version: version, RegisteredClaims: jwt.RegisteredClaims{
		Subject:   strconv.FormatInt(userID, 10),
		Issuer:    "barbershop",
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(24 * time.Hour)),
	}}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
}
