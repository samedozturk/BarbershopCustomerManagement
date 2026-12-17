package main

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"barbershop/internal/platform/database"
)

func TestWeeklyForecastStorage(t *testing.T) {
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
	defer tx.Rollback(ctx)

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	business := func() int64 {
		t.Helper()
		var id int64
		if err := tx.QueryRow(ctx, "INSERT INTO businesses (name) VALUES ('Weekly test') RETURNING id").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	shop, other := business(), business()
	exec(`WITH recipients AS (
		INSERT INTO users (email, password_hash) VALUES
			('weekly-alert-owner@example.test', 'test'),
			('weekly-alert-employee@example.test', 'test'),
			('weekly-alert-revoked@example.test', 'test')
		RETURNING id, email
	)
	INSERT INTO business_memberships (business_id, user_id, role, removed_at)
	SELECT $1, id,
		CASE WHEN email = 'weekly-alert-employee@example.test' THEN 'employee' ELSE 'owner' END,
		CASE WHEN email = 'weekly-alert-revoked@example.test' THEN now() END
	FROM recipients`, shop)
	exec(`INSERT INTO push_tokens (user_id, token, platform)
		SELECT user_id, 'ExpoPushToken[' || role || id || ']', 'android'
		FROM business_memberships WHERE business_id = $1`, shop)
	report := func(filename string, id int64, week string, visitLow int) string {
		t.Helper()
		sql, err := os.ReadFile("../../../analytics/" + filename)
		if err != nil {
			t.Fatal(err)
		}
		return strings.NewReplacer(
			":'business_id'", strconv.FormatInt(id, 10), ":'week_start'", "'"+week+"'",
			":'visit_low'", strconv.Itoa(visitLow), ":'visit_high'", "5",
			":'revenue_low_cents'", "2550", ":'revenue_high_cents'", "9000",
		).Replace(string(sql))
	}
	exec(report("save_weekly_forecast.sql", shop, "2100-01-04", 2))
	exec(report("save_weekly_forecast.sql", shop, "2100-01-04", 3))
	exec(report("finalize_weekly_forecast.sql", shop, "2100-01-04", 0))

	var low int64
	var stillOpen bool
	err = tx.QueryRow(ctx, `SELECT visit_low, finalized_at IS NULL FROM weekly_forecasts
		WHERE business_id = $1 AND week_start = '2100-01-04'`, shop).Scan(&low, &stillOpen)
	if err != nil || low != 2 || !stillOpen {
		t.Fatalf("future forecast should keep its original bounds and stay open: %d, %v, %v", low, stillOpen, err)
	}

	exec(`INSERT INTO weekly_forecasts
		(business_id, week_start, visit_low, visit_high, revenue_low_cents, revenue_high_cents, created_at)
		VALUES ($1, '2025-01-06', 2, 5, 2550, 9000, '2025-01-05T12:00:00Z'),
		       ($2, '2025-01-06', 0, 5, 0, 9000, '2025-01-05T12:00:00Z')`, shop, other)
	exec(`INSERT INTO customers (business_id, name) VALUES ($1, 'Test customer'), ($2, 'Other customer')`, shop, other)
	exec(`INSERT INTO services (business_id, name, current_price) VALUES ($1, 'A', 50), ($1, 'B', 75)`, shop)
	exec(`WITH added AS (
		INSERT INTO visits (business_id, customer_id, visited_at, cancelled_at)
		SELECT c.business_id, c.id, v.at, v.cancelled
		FROM customers c CROSS JOIN (VALUES
			('2025-01-05T21:00:00Z'::timestamptz, NULL::timestamptz),
			('2025-01-12T20:59:00Z', '2025-01-12T21:00:00Z'),
			('2025-01-12T21:00:00Z', NULL)
		) v(at, cancelled)
		WHERE c.business_id IN ($1, $2)
		RETURNING business_id, id
	)
	INSERT INTO visit_services (business_id, visit_id, service_id, price)
	SELECT a.business_id, a.id, s.id, CASE s.name WHEN 'A' THEN 10.50 ELSE 15 END
	FROM added a JOIN services s ON s.business_id = a.business_id`, shop, other)
	closeWeek := report("finalize_weekly_forecast.sql", shop, "2025-01-06", 0)
	exec(closeWeek)
	exec(closeWeek)
	exec(report("finalize_weekly_forecast.sql", other, "2025-01-06", 0))

	var visits, cents, alerts int64
	var visitDrop, revenueDrop bool
	err = tx.QueryRow(ctx, `SELECT f.actual_visits, f.actual_revenue_cents, a.visits_below_expected, a.revenue_below_expected,
			(SELECT count(*) FROM weekly_forecast_alerts WHERE business_id IN ($1, $2))
		FROM weekly_forecasts f JOIN weekly_forecast_alerts a USING (business_id, week_start)
		WHERE f.business_id = $1 AND f.week_start = '2025-01-06'`, shop, other).
		Scan(&visits, &cents, &visitDrop, &revenueDrop, &alerts)
	if err != nil || visits != 1 || cents != 2550 || !visitDrop || revenueDrop || alerts != 1 {
		t.Fatalf("unexpected weekly outcome: %d visits, %d cents, drops %v/%v, %d alerts: %v",
			visits, cents, visitDrop, revenueDrop, alerts, err)
	}
	var receiptCount int
	var onlyActiveOwner bool
	err = tx.QueryRow(ctx, `SELECT count(*),
			COALESCE(bool_and(m.role = 'owner' AND m.removed_at IS NULL
				AND r.notified_at IS NOT NULL AND r.seen_at IS NULL), false)
		FROM weekly_forecast_alert_receipts r
		JOIN business_memberships m ON m.business_id = r.business_id AND m.id = r.membership_id
		WHERE r.business_id IN ($1, $2) AND r.week_start = '2025-01-06'`, shop, other).
		Scan(&receiptCount, &onlyActiveOwner)
	if err != nil || receiptCount != 1 || !onlyActiveOwner {
		t.Fatalf("weekly close should create one unseen receipt for the active owner: %d, %v, %v",
			receiptCount, onlyActiveOwner, err)
	}

	var queued int
	var queuedOwner bool
	err = tx.QueryRow(ctx, `SELECT count(*), COALESCE(bool_and(m.role = 'owner' AND m.removed_at IS NULL
		AND t.user_id = m.user_id AND o.status = 'pending'), false)
		FROM push_outbox o JOIN business_memberships m ON m.id = o.membership_id
		JOIN push_tokens t ON t.token = o.token
		WHERE o.business_id IN ($1, $2) AND o.week_start = '2025-01-06'`, shop, other).Scan(&queued, &queuedOwner)
	if err != nil || queued != 1 || !queuedOwner {
		t.Fatalf("expected one queued push for the active owner after repeated finalize: %d, %v, %v", queued, queuedOwner, err)
	}

	exec(`INSERT INTO weekly_forecasts
		(business_id, week_start, visit_low, visit_high, revenue_low_cents, revenue_high_cents, created_at)
		VALUES ($1, '2025-01-13', 0, 1, 0, 2000, '2025-01-12T12:00:00Z')`, shop)
	exec(`WITH historical_visits AS (
		INSERT INTO visits (business_id, customer_id, visited_at)
		SELECT c.business_id, c.id, d.at FROM customers c
		CROSS JOIN (VALUES ('2024-12-20T09:00:00Z'::timestamptz), ('2024-12-27T09:00:00Z'), ('2025-01-03T09:00:00Z')) d(at)
		WHERE c.business_id = $1
		RETURNING business_id, id, visited_at
	)
	INSERT INTO visit_services (business_id, visit_id, service_id, price)
	SELECT h.business_id, h.id, s.id,
		CASE h.visited_at::date WHEN '2024-12-20' THEN 15 WHEN '2024-12-27' THEN 20 ELSE 30 END
	FROM historical_visits h JOIN services s ON s.business_id = h.business_id AND s.name = 'A'`, shop)
	var closedShop, recentLow, recentHigh int64
	var closedWeek time.Time
	var visitStatus, revenueStatus string
	var withinRecent, created bool
	err = tx.QueryRow(ctx, report("finalize_weekly_forecast.sql", shop, "2025-01-13", 0)).
		Scan(&closedShop, &closedWeek, &visits, &cents, &visitStatus, &revenueStatus, &recentLow, &recentHigh, &withinRecent, &created)
	if err != nil || visitStatus != "within" || revenueStatus != "above" || !created ||
		!withinRecent || recentLow != 1500 || recentHigh != 3000 {
		t.Fatalf("unexpected upper-bound or historical comparison: %s/%s, recent %d–%d (%v), alert %v: %v",
			visitStatus, revenueStatus, recentLow, recentHigh, withinRecent, created, err)
	}
	var revenueRise bool
	err = tx.QueryRow(ctx, `SELECT revenue_above_expected AND NOT visits_above_expected
		FROM weekly_forecast_alerts WHERE business_id = $1 AND week_start = '2025-01-13'`, shop).Scan(&revenueRise)
	if err != nil || !revenueRise {
		t.Fatalf("alert did not store the revenue rise: %v", err)
	}

	exec(`INSERT INTO visits (business_id, customer_id, visited_at)
		SELECT business_id, id, '2025-01-13T08:00:00Z' FROM customers WHERE business_id = $1`, shop)
	dailySQL := report("daily_shop_totals.sql", shop, "", 0)
	dailySQL = strings.NewReplacer(":'from_day'", "'2025-01-12'", ":'to_day'", "'2025-01-14'").Replace(dailySQL)
	var daily bytes.Buffer
	_, err = tx.Conn().PgConn().CopyTo(ctx, &daily, dailySQL)
	if want := "day,visit_count,revenue_cents\n2025-01-12,0,0\n2025-01-13,2,2550\n"; err != nil || daily.String() != want {
		t.Fatalf("unexpected daily forecast inputs: %q, %v", daily.String(), err)
	}

	exec("DELETE FROM visits WHERE business_id = $1", shop)
	exec("DELETE FROM businesses WHERE id = $1", shop)
	var deleted bool
	err = tx.QueryRow(ctx, `SELECT NOT EXISTS (SELECT 1 FROM weekly_forecasts WHERE business_id = $1)
		AND NOT EXISTS (SELECT 1 FROM weekly_forecast_alerts WHERE business_id = $1)
		AND NOT EXISTS (SELECT 1 FROM weekly_forecast_alert_receipts WHERE business_id = $1)
		AND NOT EXISTS (SELECT 1 FROM push_outbox WHERE business_id = $1)
		AND EXISTS (SELECT 1 FROM weekly_forecasts WHERE business_id = $2)`, shop, other).Scan(&deleted)
	if err != nil || !deleted {
		t.Fatalf("business deletion did not scope forecast cleanup: %v", err)
	}
}
