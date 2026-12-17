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
	type account struct {
		ID    int64  `json:"user_id"`
		Token string `json:"token"`
		Email string
	}
	stamp := time.Now().UnixNano()
	register := func(role string) account {
		t.Helper()
		user := account{Email: fmt.Sprintf("stats-%s-%d@example.test", role, stamp)}
		creds := fmt.Sprintf(`{"email":%q,"password":"LifecyclePassword123!"}`, user.Email)
		if err := json.Unmarshal(request("POST", "/auth/register", creds, "", 201), &user); err != nil {
			t.Fatal(err)
		}
		return user
	}
	owner, employee, formerEmployee := register("owner"), register("employee"), register("former")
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
	var employeeMembership, formerMembership int64
	err = db.QueryRow(t.Context(), `
		WITH employee AS (
			INSERT INTO business_memberships (business_id, user_id, role)
			VALUES ($1, $2, 'employee') RETURNING id
		), former_employee AS (
			INSERT INTO business_memberships (business_id, user_id, role, removed_at)
			VALUES ($1, $3, 'employee', now()) RETURNING id
		), assigned AS (
			UPDATE visits
			SET employee_membership_id = CASE
				WHEN visited_at = '2026-03-02T21:15:00Z' THEN former_employee.id
				ELSE employee.id END
			FROM employee, former_employee
			WHERE business_id = $1 AND visited_at IN (
				'2026-01-10T21:15:00Z', '2026-02-28T21:15:00Z', '2026-03-02T21:15:00Z', '2026-03-03T22:00:00Z'
			)
		), foreign_customer AS (
			INSERT INTO customers (business_id, name) VALUES ($4, 'Other customer') RETURNING id
		), foreign_service AS (
			INSERT INTO services (business_id, name, current_price) VALUES ($4, 'Other service', 500) RETURNING id
		), foreign_visit AS (
			INSERT INTO visits (business_id, customer_id, visited_at)
			SELECT $4, id, '2026-03-02T20:00:00Z' FROM foreign_customer RETURNING id
		), foreign_charge AS (
			INSERT INTO visit_services (business_id, visit_id, service_id, price)
			SELECT $4, foreign_visit.id, foreign_service.id, 500 FROM foreign_visit CROSS JOIN foreign_service
		)
		SELECT employee.id, former_employee.id FROM employee CROSS JOIN former_employee`,
		businessID, employee.ID, formerEmployee.ID, foreignID).Scan(&employeeMembership, &formerMembership)
	if err != nil {
		t.Fatal(err)
	}

	visits := fmt.Sprintf("/businesses/%d/visits", businessID)
	request("GET", visits+"?date=2026-02-30", "", owner.Token, 400)
	request("GET", visits+"?date=", "", owner.Token, 400)
	request("GET", visits+"?date=2026-03-03", "", formerEmployee.Token, 404)
	for _, tc := range []struct {
		day, token string
		total      int
	}{
		{"2026-03-03", owner.Token, 2},
		{"2026-03-03", employee.Token, 0},
		{"2026-03-01", employee.Token, 1},
		{"2026-03-04", owner.Token, 0}, // midnight belongs to March 5; cancelled visit is excluded
		{"2026-03-05", owner.Token, 1},
	} {
		var page struct {
			Total int               `json:"total"`
			Items []json.RawMessage `json:"items"`
		}
		body := request("GET", visits+"?date="+tc.day+"&page_size=1", "", tc.token, 200)
		if err := json.Unmarshal(body, &page); err != nil || page.Total != tc.total || len(page.Items) != min(1, tc.total) {
			t.Fatalf("filtered visit page for %s: total %d, items %d, %v", tc.day, page.Total, len(page.Items), err)
		}
	}

	var returningID int64
	if err := db.QueryRow(t.Context(), "SELECT id FROM customers WHERE business_id = $1 AND name = 'Returning'", businessID).Scan(&returningID); err != nil {
		t.Fatal(err)
	}
	history := fmt.Sprintf("/businesses/%d/customers/%d/visits", businessID, returningID)
	request("GET", history+"?period=2026-13", "", owner.Token, 400)
	request("GET", history+"?period=2026-03-01", "", owner.Token, 400)
	request("GET", history+"?period=2026", "", formerEmployee.Token, 404)
	for _, tc := range []struct {
		period, token string
		total         int
	}{
		{"2026-02", owner.Token, 0}, // February 28 at 21:15 UTC belongs to March in Istanbul.
		{"2026-03", owner.Token, 2},
		{"2026-03", employee.Token, 1},
		{"2026", owner.Token, 3},
		{"2026", employee.Token, 2},
	} {
		var page struct {
			Total int               `json:"total"`
			Items []json.RawMessage `json:"items"`
		}
		body := request("GET", history+"?period="+tc.period+"&page_size=1", "", tc.token, 200)
		if err := json.Unmarshal(body, &page); err != nil || page.Total != tc.total || len(page.Items) != min(1, tc.total) {
			t.Fatalf("customer history period %s: total %d, items %d, %v", tc.period, page.Total, len(page.Items), err)
		}
	}

	revenue := fmt.Sprintf("/businesses/%d/revenue-summary?from=2026-03-01T00:00:00%%2B03:00&to=2026-03-05T00:00:00%%2B03:00", businessID)
	for _, tc := range []struct {
		token  string
		count  int
		amount string
	}{
		{owner.Token, 4, "410.00"},
		{employee.Token, 1, "140.00"},
	} {
		var summary struct {
			Count  int    `json:"visit_count"`
			Amount string `json:"total_amount"`
		}
		body := request("GET", revenue, "", tc.token, 200)
		if err := json.Unmarshal(body, &summary); err != nil || summary.Count != tc.count || summary.Amount != tc.amount {
			t.Fatalf("revenue summary escaped membership scope: %+v, %v", summary, err)
		}
	}
	request("GET", revenue, "", formerEmployee.Token, 404)

	path := fmt.Sprintf("/businesses/%d/visit-statistics", businessID)
	period := "?from=2026-03-01&to=2026-03-05"
	comparison := "&compare_from=2026-01-01&compare_to=2026-02-01"
	body := request("GET", path+period+comparison+"&page=2&page_size=1", "", owner.Token, 200)
	type totals struct {
		Visits  int    `json:"visit_count"`
		Amount  string `json:"total_amount"`
		Average string `json:"average_amount"`
	}
	type employeeTotal struct {
		totals
		MembershipID *int64  `json:"membership_id"`
		Email        *string `json:"email"`
	}
	var stats struct {
		Current    totals          `json:"current_period"`
		Comparison totals          `json:"comparison_period"`
		Change     totals          `json:"change"`
		Employees  []employeeTotal `json:"employees"`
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
	if len(stats.Employees) != 3 {
		t.Fatalf("expected two employees and one unassigned group, got %+v", stats.Employees)
	}
	unassigned, active, former := stats.Employees[0], stats.Employees[1], stats.Employees[2]
	if unassigned.MembershipID != nil || unassigned.Email != nil || unassigned.totals != (totals{2, "190.00", "95.00"}) ||
		active.MembershipID == nil || *active.MembershipID != employeeMembership ||
		active.Email == nil || *active.Email != employee.Email || active.totals != (totals{1, "140.00", "140.00"}) ||
		former.MembershipID == nil || *former.MembershipID != formerMembership ||
		former.Email == nil || *former.Email != formerEmployee.Email || former.totals != (totals{1, "80.00", "80.00"}) {
		t.Fatalf("unexpected employee breakdown: %+v", stats.Employees)
	}
	var employeeStats struct {
		Current   totals          `json:"current_period"`
		Employees []employeeTotal `json:"employees"`
	}
	if err := json.Unmarshal(request("GET", path+period, "", employee.Token, 200), &employeeStats); err != nil {
		t.Fatal(err)
	}
	if employeeStats.Current != (totals{1, "140.00", "140.00"}) ||
		employeeStats.Employees == nil || len(employeeStats.Employees) != 0 {
		t.Fatalf("employee should see only their own total and no breakdown: %+v", employeeStats)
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
	var actualDay string
	err = db.QueryRow(t.Context(), `
		WITH current_day AS (
			SELECT (now() AT TIME ZONE 'Europe/Istanbul')::date AS day
		), forecasts AS (
			INSERT INTO daily_activity_forecasts (business_id, membership_id, target_date, visit_count, revenue_cents, intraday, generated_at)
			SELECT $1, member_id, day + offset_day, estimate, estimate * 1000,
			       jsonb_build_object('morning', estimate, 'afternoon', 0, 'evening', 0),
			       (day + offset_day - 1)::timestamp AT TIME ZONE 'Europe/Istanbul'
			FROM current_day CROSS JOIN (VALUES (NULL::bigint, 0, 90), (NULL, 1, 91),
				($2::bigint, 1, 11), ($3::bigint, 1, 22), (NULL, 2, 92)) f(member_id, offset_day, estimate)
		), recent AS (
			INSERT INTO visits (business_id, customer_id, employee_membership_id, visited_at, cancelled_at)
			SELECT c.business_id, c.id, member_id, day::timestamp AT TIME ZONE 'Europe/Istanbul', cancelled_at
			FROM current_day JOIN customers c ON c.business_id = $1 AND c.name = 'Returning'
			CROSS JOIN (VALUES ($2::bigint, NULL::timestamptz), ($3::bigint, NULL), (NULL, now())) f(member_id, cancelled_at)
			RETURNING id, business_id, employee_membership_id
		), prices AS (
			INSERT INTO visit_services (business_id, visit_id, service_id, price)
			SELECT r.business_id, r.id, s.id, CASE WHEN r.employee_membership_id = $2 THEN 25 ELSE 50 END
			FROM recent r JOIN services s ON s.business_id = r.business_id AND s.name = 'Cut'
		)
		SELECT day::text FROM current_day`, businessID, employeeMembership, formerMembership).Scan(&actualDay)
	if err != nil {
		t.Fatal(err)
	}
	activity := fmt.Sprintf("/businesses/%d/forecasts/activity", businessID)
	request("GET", activity+"?history_days=8", "", owner.Token, 400)
	request("GET", activity, "", formerEmployee.Token, 404)
	request("GET", fmt.Sprintf("/businesses/%d/forecasts/activity", foreignID), "", employee.Token, 404)
	for _, tc := range []struct {
		token                      string
		visits, revenue, predicted int
	}{
		{owner.Token, 2, 7500, 91},
		{employee.Token, 1, 2500, 11},
	} {
		type values struct {
			Visits  int `json:"visit_count"`
			Revenue int `json:"revenue_cents"`
		}
		var result struct {
			Today, Tomorrow string
			Intraday        struct{ Morning int }
			Series          []struct {
				Date             string
				Actual, Forecast *values
			}
		}
		body := request("GET", activity+"?history_days=30", "", tc.token, 200)
		if err := json.Unmarshal(body, &result); err != nil || result.Today != actualDay || len(result.Series) != 31 {
			t.Fatalf("unexpected activity series: %+v, %v", result, err)
		}
		current := result.Series[29]
		future := result.Series[30]
		if current.Date != actualDay || current.Actual == nil || *current.Actual != (values{tc.visits, tc.revenue}) ||
			future.Date != result.Tomorrow || future.Actual != nil || future.Forecast == nil ||
			*future.Forecast != (values{tc.predicted, tc.predicted * 1000}) || result.Intraday.Morning != tc.predicted ||
			result.Series[0].Forecast != nil {
			t.Fatalf("activity values escaped the date or membership scope: %+v", result)
		}
		if tc.token == employee.Token && current.Forecast != nil {
			t.Fatal("shop forecast leaked into the employee series")
		}
	}

}
