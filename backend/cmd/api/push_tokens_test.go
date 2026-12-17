package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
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
	mux := logRequests(newMux(t.Context(), db, strings.Repeat("test", 8), nil))
	call := func(t *testing.T, method, path, token, body string, want int) *httptest.ResponseRecorder {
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
		rec := call(t, "POST", "/auth/register", "", body, 201)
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
	call(t, "POST", "/push-tokens", "", post, 401)
	call(t, "DELETE", "/push-tokens", "", remove, 401)
	call(t, "POST", "/push-tokens", first, `{"token":"invalid","platform":"ios"}`, 400)
	call(t, "POST", "/push-tokens", first, post, 204)
	call(t, "DELETE", "/push-tokens", second, remove, 204)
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
	call(t, "POST", "/push-tokens", second, post, 204)
	call(t, "DELETE", "/push-tokens", first, remove, 204)
	assertOwner(secondEmail)
	call(t, "DELETE", "/push-tokens", second, remove, 204)
	assertOwner("")

	t.Run("redacts push tokens on database errors", func(t *testing.T) {
		ctx := t.Context()
		// A failed check includes the rejected row, including the token, in PostgreSQL's error detail.
		ddl := func(statement string) {
			t.Helper()
			tx, err := db.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback(ctx)
			if _, err := tx.Exec(ctx, statement); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
		ddl(`ALTER TABLE push_tokens ADD CONSTRAINT test_push_token_log_redaction
			CHECK (token <> 'ExpoPushToken[handler-log-check]') NOT VALID`)
		defer ddl("ALTER TABLE push_tokens DROP CONSTRAINT test_push_token_log_redaction")

		var logs bytes.Buffer
		original := slog.Default()
		slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
		defer slog.SetDefault(original)
		const rejected = "ExpoPushToken[handler-log-check]"
		call(t, "POST", "/push-tokens", first, fmt.Sprintf(`{"token":%q,"platform":"android"}`, rejected), 500)
		if !strings.Contains(logs.String(), "push token update failed") {
			t.Fatal("push token handler did not log the database error")
		}
		if strings.Contains(logs.String(), rejected) || strings.Contains(logs.String(), first) {
			t.Fatal("push token handler logged a device or bearer token")
		}
	})
}
