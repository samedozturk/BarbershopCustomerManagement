package auth

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequireAuth(t *testing.T) {
	secret := strings.Repeat("s", 32)
	handler := NewHandler(nil, secret)
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := UserID(r.Context())
		if !ok || id != 42 {
			t.Errorf("UserID() = %d, %v; want 42, true", id, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	protected := handler.RequireAuth(next)
	validToken, err := handler.service.issueToken(42)
	if err != nil {
		t.Fatal(err)
	}
	otherToken, err := NewHandler(nil, strings.Repeat("x", 32)).service.issueToken(42)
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
