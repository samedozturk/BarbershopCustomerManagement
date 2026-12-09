package main

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"barbershop/internal/platform/database"
)

func TestPasswordResetMailQuotas(t *testing.T) {
	url := os.Getenv("BARBERSHOP_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set BARBERSHOP_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	db, err := database.New(url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sent := make(chan string, 4)
	mux := newMux(ctx, db, strings.Repeat("test", 8), func(_ context.Context, email, _ string) error {
		sent <- email
		return nil
	})
	request := func(path, ip, body string, status int) {
		t.Helper()
		req := httptest.NewRequest("POST", "/api/auth/"+path, strings.NewReader(body))
		req.RemoteAddr = ip
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s: got HTTP %d, want %d", path, rec.Code, status)
		}
	}

	stamp := time.Now().UnixNano()
	emails := make([]string, 4)
	for i := range emails {
		emails[i] = fmt.Sprintf("quota-%d-%d@example.test", stamp, i)
		request("register", "192.0.2.1:8000", fmt.Sprintf(`{"email":%q,"password":"LifecyclePassword123!"}`, emails[i]), 201)
	}
	var id int64
	if err := db.QueryRow(ctx, `UPDATE users SET reset_last_requested_at = now()
		WHERE email = $1 RETURNING id`, emails[0]).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(ctx, `UPDATE users SET reset_hour_count = 3, reset_hour_started_at = now() - interval '10 minutes',
		reset_last_requested_at = now() - interval '3 minutes' WHERE email = $1 RETURNING id`, emails[1]).Scan(&id); err != nil {
		t.Fatal(err)
	}
	var count int
	var originalCount int
	var originalDay time.Time
	if err := db.QueryRow(ctx, `SELECT quota_day, send_count FROM password_reset_mail_quota WHERE singleton`).
		Scan(&originalDay, &originalCount); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		if err := db.QueryRow(t.Context(), `UPDATE password_reset_mail_quota SET quota_day = $1,
			send_count = $2 WHERE singleton RETURNING send_count`, originalDay, originalCount).Scan(&count); err != nil {
			t.Error(err)
		}
	}()
	if err := db.QueryRow(ctx, `UPDATE password_reset_mail_quota SET send_count = 29,
		quota_day = (now() AT TIME ZONE 'UTC')::date RETURNING send_count`).Scan(&count); err != nil {
		t.Fatal(err)
	}

	for i, email := range emails {
		request("password/reset/request", fmt.Sprintf("192.0.2.%d:8000", i+1), fmt.Sprintf(`{"email":%q}`, email), 202)
	}
	select {
	case email := <-sent:
		if email != emails[2] {
			t.Fatal("per-account cooldown or hourly quota was bypassed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("last available daily email was not sent")
	}
	select {
	case <-sent:
		t.Fatal("daily quota was bypassed")
	case <-time.After(1500 * time.Millisecond):
	}
	if err := db.QueryRow(ctx, `SELECT send_count FROM password_reset_mail_quota WHERE singleton`).Scan(&count); err != nil || count != 30 {
		t.Fatalf("daily quota count = %d, err = %v", count, err)
	}
	var tokenExists bool
	if err := db.QueryRow(ctx, `SELECT recovery_code_hash IS NOT NULL FROM users WHERE email = $1`, emails[3]).Scan(&tokenExists); err != nil || tokenExists {
		t.Fatalf("daily limit did not roll back the suppressed code: %v", err)
	}
}
