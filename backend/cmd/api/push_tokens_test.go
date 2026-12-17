package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"barbershop/internal/platform/database"
)

func TestPushTokenAuthorization(t *testing.T) {
	url := os.Getenv("BARBERSHOP_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set BARBERSHOP_TEST_DATABASE_URL to a disposable migrated database")
	}
	db, err := database.New(url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	mux := newMux(t.Context(), db, strings.Repeat("test", 8), nil)
	call := func(method, path, token, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s returned %d, want %d", method, path, rec.Code, want)
		}
		return rec
	}
	stamp := time.Now().UnixNano()
	register := func(label string) (string, string) {
		t.Helper()
		email := fmt.Sprintf("push-%s-%d@example.test", label, stamp)
		body := fmt.Sprintf(`{"email":%q,"password":"TestPassword123!"}`, email)
		rec := call("POST", "/auth/register", "", body, 201)
		var result struct{ Token string }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result.Token, email
	}
	first, firstEmail := register("first")
	second, secondEmail := register("second")
	device := fmt.Sprintf("ExpoPushToken[test-%d]", stamp)
	post := fmt.Sprintf(`{"token":%q,"platform":"android"}`, device)
	remove := fmt.Sprintf(`{"token":%q}`, device)
	call("POST", "/push-tokens", "", post, 401)
	call("DELETE", "/push-tokens", "", remove, 401)
	call("POST", "/push-tokens", first, `{"token":"invalid","platform":"ios"}`, 400)
	call("POST", "/push-tokens", first, post, 204)
	call("DELETE", "/push-tokens", second, remove, 204)
	assertOwner := func(want string) {
		t.Helper()
		var owner string
		err := db.QueryRow(t.Context(), `SELECT COALESCE(max(u.email), '') FROM push_tokens t
			JOIN users u ON u.id = t.user_id WHERE t.token = $1`, device).Scan(&owner)
		if err != nil || owner != want {
			t.Fatalf("unexpected device ownership: %v", err)
		}
	}
	assertOwner(firstEmail)
	call("POST", "/push-tokens", second, post, 204)
	call("DELETE", "/push-tokens", first, remove, 204)
	assertOwner(secondEmail)
	call("DELETE", "/push-tokens", second, remove, 204)
	assertOwner("")
}
