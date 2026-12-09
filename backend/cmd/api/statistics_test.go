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

func TestVisitStatistics(t *testing.T) {
	dbURL := os.Getenv("BARBERSHOP_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("set BARBERSHOP_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	db, err := database.New(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mux := newMux(t.Context(), db, strings.Repeat("test", 8), nil)
	request := func(method, path, body, token string, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s %s: got HTTP %d, want %d", method, path, w.Code, status)
		}
		return w.Body.Bytes()
	}
	var owner struct {
		ID    int64  `json:"user_id"`
		Token string `json:"token"`
	}
	creds := fmt.Sprintf(`{"email":"stats-%d@example.test","password":"LifecyclePassword123!"}`, time.Now().UnixNano())
	if err := json.Unmarshal(request("POST", "/auth/register", creds, "", 201), &owner); err != nil {
		t.Fatal(err)
	}
	var businessID, foreignID int64
	err = db.QueryRow(t.Context(), `
		WITH business AS (
			INSERT INTO businesses (name) VALUES ('Test statistics') RETURNING id
		), foreign_business AS (
			INSERT INTO businesses (name) VALUES ('Other test business') RETURNING id
		), owner AS (
			INSERT INTO business_memberships (business_id, user_id, role)
			SELECT id, $1, 'owner' FROM business
		), people AS (
			INSERT INTO customers (business_id, name, deleted_at)
			SELECT id, name, deleted_at FROM business
			CROSS JOIN (VALUES
				('Returning', NULL::timestamptz), ('New', NULL), ('Inactive', NULL),
				('Inactive second', NULL), ('Deleted', '2026-04-01T00:00:00Z')
			) p(name, deleted_at)
			RETURNING id, business_id, name
		), catalog AS (
			INSERT INTO services (business_id, name, current_price)
			SELECT id, name, 200 FROM business CROSS JOIN (VALUES ('Cut'), ('Wash')) s(name)
			RETURNING id, business_id, name
		), records AS (
			INSERT INTO visits (business_id, customer_id, visited_at, cancelled_at)
			SELECT p.business_id, p.id, v.visited_at, v.cancelled_at
			FROM people p JOIN (VALUES
				('Returning', '2026-01-10T21:15:00Z'::timestamptz, NULL::timestamptz),
				('Returning', '2026-02-28T21:15:00Z', NULL),
				('Returning', '2026-03-02T21:15:00Z', NULL),
				('New', '2026-03-02T20:00:00Z', NULL),
				('New', '2026-03-04T21:00:00Z', NULL),
				('Inactive', '2026-01-01T21:00:00Z', NULL),
				('Inactive second', '2026-01-02T21:00:00Z', NULL),
				('Deleted', '2026-03-02T22:00:00Z', NULL),
				('Returning', '2026-03-03T22:00:00Z', '2026-03-04T00:00:00Z')
			) v(name, visited_at, cancelled_at) USING (name)
			RETURNING id, business_id, visited_at
		), charges AS (
			INSERT INTO visit_services (business_id, visit_id, service_id, price)
			SELECT r.business_id, r.id, s.id, p.price FROM records r
			JOIN (VALUES
				('2026-01-10T21:15:00Z'::timestamptz, 'Cut', 50),
				('2026-02-28T21:15:00Z', 'Cut', 100), ('2026-02-28T21:15:00Z', 'Wash', 40),
				('2026-03-02T21:15:00Z', 'Cut', 80), ('2026-03-02T20:00:00Z', 'Cut', 100),
				('2026-03-04T21:00:00Z', 'Cut', 30), ('2026-01-01T21:00:00Z', 'Cut', 20),
				('2026-01-02T21:00:00Z', 'Cut', 10), ('2026-03-02T22:00:00Z', 'Cut', 90),
				('2026-03-03T22:00:00Z', 'Cut', 110)
			) p(visited_at, service, price) USING (visited_at)
			JOIN catalog s ON s.business_id = r.business_id AND s.name = p.service
		)
		SELECT business.id, foreign_business.id FROM business CROSS JOIN foreign_business`, owner.ID).Scan(&businessID, &foreignID)
	if err != nil {
		t.Fatal(err)
	}

	path := fmt.Sprintf("/businesses/%d/visit-statistics", businessID)
	period := "?from=2026-03-01&to=2026-03-05"
	comparison := "&compare_from=2026-01-01&compare_to=2026-02-01"
	body := request("GET", path+period+comparison+"&page=2&page_size=1", "", owner.Token, 200)
	type totals struct {
		Visits  int    `json:"visit_count"`
		Amount  string `json:"total_amount"`
		Average string `json:"average_amount"`
	}
	var stats struct {
		Current    totals `json:"current_period"`
		Comparison totals `json:"comparison_period"`
		Change     totals `json:"change"`
		Daily      []struct {
			totals
			Date string `json:"date"`
		}
		Services []struct {
			Name   string `json:"name"`
			Uses   int    `json:"use_count"`
			Amount string `json:"total_amount"`
		}
		Customers struct {
			New       int     `json:"new_count"`
			Returning int     `json:"returning_count"`
			Median    float64 `json:"median_visit_gap_days"`
			Inactive  struct {
				Total int
				Items []struct {
					Name string
					Days int `json:"days_since_last_visit"`
				}
			}
		}
	}
	if err := json.Unmarshal(body, &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Current != (totals{4, "410.00", "102.50"}) ||
		stats.Comparison != (totals{3, "80.00", "26.67"}) || stats.Change != (totals{1, "330.00", "75.83"}) {
		t.Fatal("period totals should count each visit once and use recorded prices")
	}
	if len(stats.Daily) != 4 || stats.Daily[0].Date != "2026-03-01" || stats.Daily[0].Amount != "140.00" ||
		stats.Daily[3].Visits != 0 || stats.Daily[3].Amount != "0.00" {
		t.Fatal("daily totals should follow Istanbul dates and fill empty days")
	}
	if len(stats.Services) != 2 || stats.Services[0].Name != "Cut" || stats.Services[0].Uses != 4 ||
		stats.Services[0].Amount != "370.00" || stats.Services[1].Amount != "40.00" {
		t.Fatal("service totals should count recorded uses and ignore later prices")
	}
	customers := stats.Customers
	if customers.New != 1 || customers.Returning != 1 || customers.Median != 25.5 ||
		customers.Inactive.Total != 2 || len(customers.Inactive.Items) != 1 ||
		customers.Inactive.Items[0].Name != "Inactive second" || customers.Inactive.Items[0].Days != 61 {
		t.Fatal("customer counts, visit gap or inactive page is incorrect")
	}
	response := request("GET", path+period, "", owner.Token, 200)
	var defaultComparison struct {
		Comparison struct{ From, To string } `json:"comparison_period"`
	}
	if err := json.Unmarshal(response, &defaultComparison); err != nil ||
		defaultComparison.Comparison.From != "2026-02-25" || defaultComparison.Comparison.To != "2026-03-01" {
		t.Fatal("default comparison should use the immediately preceding period")
	}
	request("GET", path+period+"&compare_from=2026-02-01", "", owner.Token, 400)
	request("GET", path+period+"&page_size=51", "", owner.Token, 400)
	request("GET", fmt.Sprintf("/businesses/%d/visit-statistics", foreignID)+period, "", owner.Token, 404)
	request("GET", path+period, "", "", 401)
}
