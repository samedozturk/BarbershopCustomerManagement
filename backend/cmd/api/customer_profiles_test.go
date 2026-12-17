package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"barbershop/internal/platform/database"
)

func TestCustomerProfiles(t *testing.T) {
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
	request := func(method, path, token, body string, status int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, "/api"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s returned %d, want %d", method, path, rec.Code, status)
		}
		var response map[string]any
		if rec.Body.Len() > 0 {
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
		}
		return response
	}

	stamp := time.Now().UnixNano()
	register := func(label string) string {
		body := fmt.Sprintf(`{"email":"%s-%d@example.test","password":"TestPassword123!"}`, label, stamp)
		return request("POST", "/auth/register", "", body, 201)["token"].(string)
	}
	owner, employee, colleague := register("owner"), register("employee"), register("colleague")
	business := func(token string) string {
		item := request("POST", "/businesses", token, `{"name":"Customer profile test"}`, 201)
		return fmt.Sprintf("/businesses/%v", item["business_id"])
	}
	shop := business(owner)
	foreignShop := business(colleague)
	for _, token := range []string{employee, colleague} {
		invitation := request("POST", shop+"/invitations", owner, "", 201)["token"]
		request("POST", "/invitations/accept", token, fmt.Sprintf(`{"token":%q}`, invitation), 200)
	}

	customers := shop + "/customers"
	request("POST", customers, "", `{"name":"Ali"}`, 401)
	request("POST", foreignShop+"/customers", employee, `{"name":"Ali"}`, 404)
	request("POST", customers, employee, `{"name":" "}`, 400)
	created := request("POST", customers, employee, `{"name":"  Ali  ","phone":"  "}`, 201)
	if created["name"] != "Ali" || created["phone"] != nil || created["created_at"] == "" || created["created_at"] == nil {
		t.Fatalf("create did not return the trimmed profile: %+v", created)
	}
	suffix := fmt.Sprintf("/customers/%v", created["customer_id"])
	profile := shop + suffix
	request("GET", profile, "", "", 401)
	request("GET", profile, owner, "", 200)
	request("GET", profile, colleague, "", 404)
	if forecast := request("GET", profile+"/forecasts/return", employee, "", 200); forecast["status"] != "unavailable" {
		t.Fatal("employee must be able to open a forecast for a customer they created")
	}
	request("GET", profile+"/forecasts/return", colleague, "", 404)
	request("GET", profile+"/visits", colleague, "", 404)
	request("GET", foreignShop+suffix, colleague, "", 404)
	for _, token := range []string{employee, colleague} {
		total := request("GET", customers, token, "", 200)["total"]
		want := float64(0)
		if token == employee {
			want = 1
		}
		if total != want {
			t.Fatalf("customer search total = %v, want %v", total, want)
		}
	}
	if total := request("GET", profile+"/visits", employee, "", 200)["total"]; total != float64(0) {
		t.Fatalf("profile creation recorded a visit: %v", total)
	}
	request("PUT", profile, colleague, `{"name":"Cannot edit"}`, 404)
	request("PUT", profile, employee, `{"name":"Ali","phone":" 5551234567 "}`, 204)
	if phone := request("GET", profile, employee, "", 200)["phone"]; phone != "5551234567" {
		t.Fatalf("profile did not return the saved phone: %v", phone)
	}
	service := request("POST", shop+"/services", owner, `{"name":"Cut","current_price":100}`, 201)
	visit := fmt.Sprintf(`{"customer_id":%v,"service_ids":[%v]}`, created["customer_id"], service["service_id"])
	request("POST", shop+"/visits", colleague, visit, 404)
	request("POST", shop+"/visits", employee, visit, 201)
	request("DELETE", profile, owner, "", 204)
	request("GET", profile, owner, "", 404)
	request("GET", profile, employee, "", 404)

	shopID, err := strconv.ParseInt(strings.TrimPrefix(shop, "/businesses/"), 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	var visitCount int
	err = db.QueryRow(t.Context(), `
		WITH members AS (
			SELECT m.id, m.business_id, u.email FROM business_memberships m
			JOIN users u ON u.id = m.user_id WHERE m.business_id = $1::bigint
		), customers AS (
			INSERT INTO customers (business_id, name)
			SELECT $1, name FROM (VALUES ('Frequent'), ('Regular'), ('Risk'), ('Lost A'), ('Lost B'), ('Same day')) n(name)
			RETURNING business_id, id, name
		), visits AS (
			INSERT INTO visits (business_id, customer_id, employee_membership_id, visited_at, cancelled_at)
			SELECT c.business_id, c.id, m.id,
				(((statement_timestamp() AT TIME ZONE 'Europe/Istanbul')::date - d.days) + time '12:00')
					AT TIME ZONE 'Europe/Istanbul',
				CASE WHEN d.cancelled THEN now() END
			FROM customers c
			JOIN (VALUES
				('Frequent', 2, false), ('Frequent', 23, false), ('Frequent', 44, false),
				('Regular', 2, false), ('Regular', 24, false), ('Regular', 46, false),
				('Risk', 30, false), ('Risk', 54, false), ('Risk', 78, false),
				('Lost A', 60, false), ('Lost A', 82, false), ('Lost A', 1, true),
				('Lost B', 70, false), ('Lost B', 95, false),
				('Same day', 4, false), ('Same day', 4, false)
			) d(name, days, cancelled) USING (name)
			JOIN members m ON m.email = CASE WHEN c.name = 'Frequent' AND d.days = 23 THEN $2 ELSE $3 END
			RETURNING 1
		)
		SELECT count(*) FROM visits`,
		shopID, fmt.Sprintf("employee-%d@example.test", stamp),
		fmt.Sprintf("owner-%d@example.test", stamp)).Scan(&visitCount)
	if err != nil || visitCount != 16 {
		t.Fatalf("segment visits were not seeded: %d, %v", visitCount, err)
	}
	wantSegments := map[string]string{
		"Frequent": "frequent", "Regular": "regular", "Risk": "at_risk",
		"Lost A": "lost", "Lost B": "lost", "Same day": "insufficient",
	}
	items := request("GET", customers, owner, "", 200)["items"].([]any)
	if len(items) != len(wantSegments) {
		t.Fatalf("customer list including a deleted profile: %+v", items)
	}
	for _, raw := range items {
		item := raw.(map[string]any)
		if item["segment"] != wantSegments[item["name"].(string)] {
			t.Fatalf("incorrect customer segment: %+v", item)
		}
		profilePath := fmt.Sprintf("%s/%v", customers, item["customer_id"])
		detail := request("GET", profilePath, owner, "", 200)
		detailVisit, detailErr := time.Parse(time.RFC3339, fmt.Sprint(detail["last_visit_at"]))
		listVisit, listErr := time.Parse(time.RFC3339, fmt.Sprint(item["last_visit_at"]))
		if detail["segment"] != item["segment"] || detail["days_since_last_visit"] != item["days_since_last_visit"] ||
			detailErr != nil || listErr != nil || !detailVisit.Equal(listVisit) {
			t.Fatalf("customer detail and list use different visit history: %+v / %+v", detail, item)
		}
		if item["name"] == "Frequent" {
			mine := request("GET", profilePath, employee, "", 200)
			if mine["segment"] != "insufficient" || mine["days_since_last_visit"] != float64(23) {
				t.Fatalf("employee segment used another member's visits: %+v", mine)
			}
			request("GET", profilePath, colleague, "", 404)
		}
	}
	lost := request("GET", customers+"?segment=lost&page=2&page_size=1", owner, "", 200)
	page := lost["items"].([]any)
	if lost["total"] != float64(2) || len(page) != 1 || page[0].(map[string]any)["name"] != "Lost B" {
		t.Fatalf("segment filter did not preserve pagination: %+v", lost)
	}
	found := request("GET", customers+"?q=Lost+A&segment=lost", owner, "", 200)
	if found["total"] != float64(1) || found["items"].([]any)[0].(map[string]any)["days_since_last_visit"] != float64(60) {
		t.Fatalf("the 60-day boundary or cancellation filter failed: %+v", found)
	}
	if external := request("GET", foreignShop+"/customers?segment=lost", colleague, "", 200); external["total"] != float64(0) {
		t.Fatalf("foreign customer data appeared in segment filter: %+v", external)
	}
	request("GET", customers+"?segment=invalid", owner, "", 400)
	counts := customers + "/segment-counts"
	for segment, expected := range map[string]float64{"frequent": 1, "regular": 1, "at_risk": 1, "lost": 2, "insufficient": 1} {
		if got := request("GET", counts, owner, "", 200)[segment]; got != expected {
			t.Fatalf("owner segment count %s = %v, want %v", segment, got, expected)
		}
	}
	employeeCounts := request("GET", counts, employee, "", 200)
	if employeeCounts["insufficient"] != float64(1) || employeeCounts["frequent"] != float64(0) || employeeCounts["lost"] != float64(0) {
		t.Fatalf("employee segment counts escaped the employee visit scope: %+v", employeeCounts)
	}
	for _, count := range request("GET", foreignShop+"/customers/segment-counts", colleague, "", 200) {
		if count != float64(0) {
			t.Fatal("empty business should have no customers in any segment")
		}
	}
	request("GET", foreignShop+"/customers/segment-counts", employee, "", 404)
	request("GET", counts, "", "", 401)

	var forecastCount int
	err = db.QueryRow(t.Context(), `
		WITH saved AS (
			INSERT INTO customer_return_forecasts (business_id, customer_id, revision, result, generated_at)
			SELECT c.business_id, c.id, COALESCE(r.revision, 0) + CASE WHEN c.name = 'Risk' THEN 1 ELSE 0 END,
				jsonb_build_object(
					'status', 'available', 'method', 'median', 'estimated_date', '2100-01-10', 'from', '2100-01-01',
					'through', CASE WHEN c.name = 'Lost A' THEN '2000-01-01' ELSE '2100-01-15' END,
					'probabilities', CASE c.name
						WHEN 'Frequent' THEN '{"30":0.4,"60":0.9,"120":0.96}'::jsonb
						WHEN 'Regular' THEN '{"30":0.6,"60":0.7,"120":0.91}'::jsonb
						WHEN 'Lost B' THEN NULL ELSE '{"30":0.8,"60":0.9,"120":1.0}'::jsonb
					END
				), now()
			FROM customers c LEFT JOIN customer_forecast_revisions r
				ON r.business_id = c.business_id AND r.customer_id = c.id
			WHERE c.business_id = $1 AND c.name <> 'Same day'
			RETURNING 1
		)
		SELECT count(*) FROM saved`, shopID).Scan(&forecastCount)
	if err != nil || forecastCount != 6 {
		t.Fatalf("return forecasts were not seeded: %d, %v", forecastCount, err)
	}
	candidates := customers + "/return-candidates"
	readCandidates := func(path, token string, status int) []struct {
		Name, Segment string
		Probabilities map[string]float64
	} {
		t.Helper()
		req := httptest.NewRequest("GET", "/api"+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("return candidates returned %d, want %d", rec.Code, status)
		}
		var items []struct {
			Name, Segment string
			Probabilities map[string]float64
		}
		if status == 200 {
			if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil || items == nil {
				t.Fatalf("invalid return candidate list: %s, %v", rec.Body, err)
			}
		}
		return items
	}
	ranked := readCandidates(candidates, owner, 200)
	if len(ranked) != 2 || ranked[0].Name != "Regular" || ranked[1].Name != "Frequent" ||
		ranked[1].Probabilities["30"] != 0.4 || ranked[1].Segment != "frequent" {
		t.Fatalf("30-day ranking included outdated results or used an incorrect segment: %+v", ranked)
	}
	ranked = readCandidates(candidates+"?horizon=60&limit=1", owner, 200)
	if len(ranked) != 1 || ranked[0].Name != "Frequent" {
		t.Fatalf("60-day ranking or limit is incorrect: %+v", ranked)
	}
	ranked = readCandidates(candidates, employee, 200)
	if len(ranked) != 1 || ranked[0].Name != "Frequent" || ranked[0].Segment != "insufficient" {
		t.Fatalf("employee candidate list escaped its customer or visit scope: %+v", ranked)
	}
	if len(readCandidates(foreignShop+"/customers/return-candidates", colleague, 200)) != 0 {
		t.Fatal("return candidates crossed the business boundary")
	}
	readCandidates(foreignShop+"/customers/return-candidates", employee, 404)
	readCandidates(candidates+"?horizon=15", owner, 400)
	readCandidates(candidates+"?limit=51", owner, 400)
	for _, raw := range items {
		item := raw.(map[string]any)
		path := fmt.Sprintf("%s/%v/forecasts/return", customers, item["customer_id"])
		if item["name"] == "Frequent" {
			got := request("GET", path, employee, "", 200)
			expected := request("GET", path, owner, "", 200)
			if got["status"] != "available" || !reflect.DeepEqual(got, expected) {
				t.Fatal("employee must see the customer-specific forecast for a customer they served")
			}
			request("GET", path, colleague, "", 404)
			request("GET", foreignShop+strings.TrimPrefix(path, shop), employee, "", 404)
		} else {
			request("GET", path, employee, "", 404)
		}
	}

	err = db.QueryRow(t.Context(), `
		WITH reference AS (SELECT (now() AT TIME ZONE 'Europe/Istanbul')::date AS day), changed AS (
			UPDATE customer_return_forecasts f SET result = f.result || jsonb_build_object(
			    'from', ref.day + d.day_offset, 'estimated_date', ref.day + d.day_offset,
			    'through', ref.day + d.day_offset + CASE WHEN d.day_offset < 0 THEN 0 ELSE 1 END)
			FROM reference ref, customers c
			JOIN (VALUES ('Frequent', 6), ('Regular', 7), ('Lost B', 29), ('Risk', 1), ('Lost A', -1)) d(name, day_offset)
			ON d.name = c.name
			WHERE f.business_id = $1 AND f.business_id = c.business_id AND f.customer_id = c.id
			RETURNING 1
		) SELECT count(*) FROM changed`, shopID).Scan(&forecastCount)
	if err != nil || forecastCount != 5 {
		t.Fatalf("could not seed upcoming forecasts: %d, %v", forecastCount, err)
	}
	upcoming := customers + "/upcoming-returns"
	ownerGroups := request("GET", upcoming, owner, "", 200)
	soon := ownerGroups["next_week"].([]any)
	later := ownerGroups["later_this_month"].([]any)
	if len(soon) != 1 || soon[0].(map[string]any)["name"] != "Frequent" ||
		len(later) != 2 || later[0].(map[string]any)["name"] != "Regular" || later[1].(map[string]any)["name"] != "Lost B" {
		t.Fatal("upcoming lists should separate days 7 and 8, preserve order and exclude stale forecasts")
	}
	employeeGroups := request("GET", upcoming, employee, "", 200)
	mine := employeeGroups["next_week"].([]any)
	if len(mine) != 1 || mine[0].(map[string]any)["name"] != "Frequent" ||
		len(employeeGroups["later_this_month"].([]any)) != 0 {
		t.Fatal("upcoming customer data escaped employee scope")
	}
	mineVisit, mineErr := time.Parse(time.RFC3339, mine[0].(map[string]any)["last_visit_at"].(string))
	shopVisit, shopErr := time.Parse(time.RFC3339, soon[0].(map[string]any)["last_visit_at"].(string))
	if mineErr != nil || shopErr != nil || shopVisit.Sub(mineVisit) != 21*24*time.Hour {
		t.Fatal("employee last visit must come from their own visits")
	}
	request("GET", foreignShop+"/customers/upcoming-returns", employee, "", 404)

	request("POST", customers, owner, `{"name":"Reused phone","phone":"+90 (555) 123 45 67"}`, 201)
	request("POST", customers, owner, `{"name":"Duplicate","phone":"05551234567"}`, 409)
	request("POST", foreignShop+"/customers", colleague, `{"name":"Independent","phone":"5551234567"}`, 201)
	withoutPhone := request("POST", customers, owner, `{"name":"Empty phone","phone":" "}`, 201)
	request("POST", customers, owner, `{"name":"No phone"}`, 201)
	request("PUT", fmt.Sprintf("%s/%v", customers, withoutPhone["customer_id"]), owner,
		`{"name":"Duplicate update","phone":"555 123 45 67"}`, 409)
	request("POST", shop+"/visits", owner, fmt.Sprintf(
		`{"new_customer":{"name":"Duplicate visit","phone":"555 123 45 67"},"service_ids":[%v]}`, service["service_id"]), 409)
	var sessionID int64
	err = db.QueryRow(t.Context(), `INSERT INTO service_sessions
		(business_id, assigned_membership_id, started_at, ended_at)
		SELECT business_id, id, now() - interval '1 hour', now() FROM business_memberships
		WHERE business_id = $1 AND role = 'owner' RETURNING id`, shopID).Scan(&sessionID)
	if err != nil {
		t.Fatal(err)
	}
	session := fmt.Sprintf("%s/service-sessions/%d/confirm", shop, sessionID)
	request("POST", session, owner, fmt.Sprintf(
		`{"new_customer":{"name":"Duplicate session","phone":"05551234567"},"service_ids":[%v]}`, service["service_id"]), 409)
	request("POST", session, owner, fmt.Sprintf(
		`{"new_customer":{"name":"Different phone","phone":"5551234568"},"service_ids":[%v]}`, service["service_id"]), 201)
	request("DELETE", shop, owner, "", 204)
	request("DELETE", foreignShop, colleague, "", 204)
}
