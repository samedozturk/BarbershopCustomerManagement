package main

import (
	"context"
	"errors"
	"os"
	"testing"

	"barbershop/internal/platform/database"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestFixedServiceChairs(t *testing.T) {
	url := os.Getenv("BARBERSHOP_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set BARBERSHOP_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	ctx := t.Context()
	db, err := database.New(url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())

	var shop, other, member, colleague, outsider int64
	err = tx.QueryRow(ctx, `
		WITH shops AS (
			INSERT INTO businesses (name) VALUES ('Chair test'), ('Other chair test') RETURNING id, name
		), accounts AS (
			INSERT INTO users (email, password_hash) VALUES
				('chair-one@example.test', 'test'), ('chair-two@example.test', 'test'),
				('chair-three@example.test', 'test') RETURNING id, email
		), memberships AS (
			INSERT INTO business_memberships (business_id, user_id, role)
			SELECT s.id, a.id, 'employee' FROM accounts a JOIN shops s
			ON s.name = CASE WHEN a.email = 'chair-three@example.test' THEN 'Other chair test' ELSE 'Chair test' END
			RETURNING business_id, user_id, id
		)
		SELECT m.business_id, c.business_id, m.id, b.id, c.id
		FROM memberships m JOIN accounts a ON a.id = m.user_id
		CROSS JOIN memberships b JOIN accounts ba ON ba.id = b.user_id
		CROSS JOIN memberships c JOIN accounts ca ON ca.id = c.user_id
		WHERE a.email = 'chair-one@example.test' AND ba.email = 'chair-two@example.test'
			AND ca.email = 'chair-three@example.test'`).Scan(&shop, &other, &member, &colleague, &outsider)
	if err != nil {
		t.Fatal(err)
	}

	const insert = "INSERT INTO service_chairs (business_id, membership_id, camera_key) VALUES ($1, $2, $3)"
	if _, err := tx.Exec(ctx, insert, shop, member, "camera-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, insert, other, outsider, "camera-1"); err != nil {
		t.Fatal(err)
	}
	assertRejected := func(businessID, membershipID int64, camera, code string) {
		t.Helper()
		attempt, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer attempt.Rollback(context.Background())
		_, err = attempt.Exec(ctx, insert, businessID, membershipID, camera)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != code {
			t.Fatalf("expected PostgreSQL error %s, got %v", code, err)
		}
	}
	assertRejected(shop, outsider, "camera-2", "23503")
	assertRejected(shop, colleague, "camera-1", "23505")
	assertRejected(shop, member, "camera-2", "23505")

	if _, err := tx.Exec(ctx, "DELETE FROM businesses WHERE id = $1", shop); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM service_chairs WHERE business_id IN ($1, $2)", shop, other).
		Scan(&count); err != nil || count != 1 {
		t.Fatalf("business deletion should leave only the other business's assignment: %d, %v", count, err)
	}
}
