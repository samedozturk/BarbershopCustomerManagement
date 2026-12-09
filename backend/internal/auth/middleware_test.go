package auth

import (
	"context"

	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireAuth(t *testing.T) {
	secret := strings.Repeat("s", 32)
	handler := NewHandler(testAccounts{}, secret)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := UserID(r.Context())
		if !ok || id != 42 {
			t.Errorf("UserID() = %d, %v; want 42, true", id, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	protected := handler.RequireAuth(next)
	validToken, err := handler.service.issueToken(42, 0)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := NewHandler(nil, strings.Repeat("x", 32)).service.issueToken(42, 0)
	if err != nil {
		t.Fatal(err)
	}

	oldToken, err := handler.service.issueToken(42, 1)
	if err != nil {
		t.Fatal(err)
	}
	deletedToken, err := handler.service.issueToken(43, 0)
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name   string
		token  string
		status int
	}{
		{name: "missing token", status: http.StatusUnauthorized},
		{name: "wrong signature", token: otherToken, status: http.StatusUnauthorized},
		{name: "revoked token version", token: oldToken, status: http.StatusUnauthorized},
		{name: "deleted account", token: deletedToken, status: http.StatusUnauthorized},
		{name: "valid token", token: validToken, status: http.StatusNoContent},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/auth/me", nil)
			if test.token != "" {
				req.Header.Set("Authorization", "Bearer "+test.token)
			}
			res := httptest.NewRecorder()
			protected.ServeHTTP(res, req)
			if res.Code != test.status {
				t.Fatalf("status = %d, want %d", res.Code, test.status)
			}
		})
	}
}

type testAccounts struct{ accountStore }

func (testAccounts) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	return testAccountRow(args[0].(int64))
}

type testAccountRow int64

func (r testAccountRow) Scan(dest ...any) error {
	if r != 42 {
		return pgx.ErrNoRows
	}
	*dest[0].(*int64) = 0
	return nil
}
