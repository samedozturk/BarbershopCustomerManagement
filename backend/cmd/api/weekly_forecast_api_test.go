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

func TestWeeklyForecastAPI(t *testing.T) {
	url := os.Getenv("BARBERSHOP_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set BARBERSHOP_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	db, err := database.New(url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mux := newMux(t.Context(), db, strings.Repeat("test", 8), nil)
	request := func(method, path, body, token string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got HTTP %d, want %d: %s", method, path, w.Code, status, w.Body)
		}
		return w
	}

	var user struct {
		ID    int64  `json:"user_id"`
		Token string `json:"token"`
	}
	body := fmt.Sprintf(`{"email":"forecast-%d@example.test","password":"LifecyclePassword123!"}`, time.Now().UnixNano())
	if err := json.Unmarshal(request("POST", "/api/auth/register", body, "", 201).Body.Bytes(), &user); err != nil {
		t.Fatal(err)
	}
	var own, foreign, employee, revoked int64
	err = db.QueryRow(t.Context(), `
		WITH shops AS (
			INSERT INTO businesses (name)
			VALUES ('Forecast own'), ('Forecast other'), ('Forecast employee'), ('Forecast revoked')
			RETURNING id, name
		), memberships AS (
			INSERT INTO business_memberships (business_id, user_id, role, removed_at)
			SELECT id, $1, CASE WHEN name = 'Forecast employee' THEN 'employee' ELSE 'owner' END,
				CASE WHEN name = 'Forecast revoked' THEN now() END
			FROM shops WHERE name <> 'Forecast other'
		), forecasts AS (
			INSERT INTO weekly_forecasts (
				business_id, week_start, visit_low, visit_high, revenue_low_cents, revenue_high_cents,
				created_at, finalized_at, actual_visits, actual_revenue_cents
			)
			SELECT id, DATE '2025-01-06', 2, 5, 2550, 9000, TIMESTAMPTZ '2025-01-05T12:00:00Z',
				TIMESTAMPTZ '2025-01-13T12:00:00Z', 1, 9500 FROM shops
			UNION ALL
			SELECT id, '2100-01-04', 2, 5, 2550, 9000, '2025-01-05T12:00:00Z',
				NULL, NULL, NULL FROM shops WHERE name = 'Forecast own'
		)
		SELECT max(id) FILTER (WHERE name = 'Forecast own'), max(id) FILTER (WHERE name = 'Forecast other'),
			max(id) FILTER (WHERE name = 'Forecast employee'), max(id) FILTER (WHERE name = 'Forecast revoked')
		FROM shops`, user.ID).Scan(&own, &foreign, &employee, &revoked)
	if err != nil {
		t.Fatal(err)
	}
	path := func(id int64, week string) string {
		return fmt.Sprintf("/api/businesses/%d/forecasts/weekly?week_start=%s", id, week)
	}
	request("GET", path(own, "2025-01-06"), "", "", 401)
	request("GET", path(own, "2025-01-07"), "", user.Token, 400)
	for _, id := range []int64{foreign, employee, revoked} {
		request("GET", path(id, "2025-01-06"), "", user.Token, 404)
	}

	for _, tc := range []struct {
		week, status, forecast, actual string
	}{
		{"2025-01-06", "finalized", `{"visit_low":2,"visit_high":5,"revenue_low_cents":2550,"revenue_high_cents":9000}`,
			`{"visit_count":1,"revenue_cents":9500,"visits_vs_forecast":"below","revenue_vs_forecast":"above"}`},
		{"2100-01-04", "pending_close", `{"visit_low":2,"visit_high":5,"revenue_low_cents":2550,"revenue_high_cents":9000}`, "null"},
		{"2025-01-13", "unavailable", "null", "null"},
	} {
		t.Run(tc.status, func(t *testing.T) {
			w := request("GET", path(own, tc.week), "", user.Token, 200)
			if w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal("forecast responses must not be cached")
			}
			week, _ := time.Parse(time.DateOnly, tc.week)
			expected := fmt.Sprintf(`{"week_start":"%s","week_end":"%s","time_zone":"Europe/Istanbul","status":"%s","forecast":%s,"actual":%s}`,
				tc.week, week.AddDate(0, 0, 7).Format(time.DateOnly), tc.status, tc.forecast, tc.actual)
			var actual, want map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &actual); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(expected), &want); err != nil {
				t.Fatal(err)
			}
			got, _ := json.Marshal(actual)
			wantJSON, _ := json.Marshal(want)
			if string(got) != string(wantJSON) {
				t.Fatalf("response = %s, want %s", got, wantJSON)
			}
		})
	}

	var customerID, foreignCustomerID int64
	err = db.QueryRow(t.Context(), `
		WITH people AS (
			INSERT INTO customers (business_id, name) VALUES ($1, 'Prediction'), ($2, 'External')
			RETURNING id, business_id
		), returns AS (
			INSERT INTO customer_return_forecasts (business_id, customer_id, revision, result, generated_at)
			SELECT business_id, id, 0, jsonb_build_object('status','available','method','median',
				'estimated_date','2100-01-02','from','2100-01-01','through','2100-01-04'), now() FROM people
		), business AS (
			INSERT INTO business_forecasts (business_id, start_date, days, result, generated_at)
			VALUES ($1, '2100-01-01', 30, '{"visit_count":{"point":8,"low":5,"high":12}}', now())
		), intraday AS (
			INSERT INTO intraday_forecasts (business_id, target_date, result, generated_at)
			VALUES ($1, '2100-01-01', '{"morning":2,"afternoon":4,"evening":3}', now()),
			       ($3, '2100-01-01', '{"morning":1,"afternoon":1,"evening":1}', now())
		)
		SELECT max(id) FILTER (WHERE business_id = $1), max(id) FILTER (WHERE business_id = $2) FROM people`,
		own, foreign, employee).Scan(&customerID, &foreignCustomerID)
	if err != nil {
		t.Fatal(err)
	}
	forecastPath := func(id int64, endpoint string) string {
		return fmt.Sprintf("/api/businesses/%d/forecasts/%s", id, endpoint)
	}
	customerPath := func(businessID, id int64) string {
		return fmt.Sprintf("/api/businesses/%d/customers/%d/forecasts/return", businessID, id)
	}
	checkStatus := func(path, expected string) {
		t.Helper()
		w := request("GET", path, "", user.Token, 200)
		var response struct{ Status string }
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Status != expected {
			t.Fatalf("expected %s: %s, %v", expected, w.Body, err)
		}
	}
	checkStatus(forecastPath(own, "business?start_date=2100-01-01&days=30"), "available")
	checkStatus(forecastPath(own, "business?start_date=2100-01-01&days=1"), "unavailable")
	request("GET", forecastPath(own, "business?start_date=2100-01-01&days=7"), "", user.Token, 400)
	request("GET", forecastPath(employee, "business?start_date=2100-01-01&days=30"), "", user.Token, 404)
	checkStatus(forecastPath(employee, "intraday?date=2100-01-01"), "available")
	request("GET", forecastPath(foreign, "intraday?date=2100-01-01"), "", user.Token, 404)
	checkStatus(customerPath(own, customerID), "available")
	request("GET", customerPath(own, foreignCustomerID), "", user.Token, 404)

	var changedID int64
	err = db.QueryRow(t.Context(), "INSERT INTO visits (business_id, customer_id) VALUES ($1, $2) RETURNING id",
		own, customerID).Scan(&changedID)
	if err != nil {
		t.Fatal(err)
	}
	checkStatus(customerPath(own, customerID), "unavailable")
	err = db.QueryRow(t.Context(), "UPDATE customers SET deleted_at = now() WHERE id = $1 RETURNING id",
		customerID).Scan(&changedID)
	if err != nil {
		t.Fatal(err)
	}
	request("GET", customerPath(own, customerID), "", user.Token, 404)
}
