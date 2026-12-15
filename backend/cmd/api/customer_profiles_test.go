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
	request("DELETE", shop, owner, "", 204)
}
