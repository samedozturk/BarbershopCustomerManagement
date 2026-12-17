package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"barbershop/internal/platform/database"
)

func TestRecordLifecycle(t *testing.T) {
	url := os.Getenv("BARBERSHOP_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set BARBERSHOP_TEST_DATABASE_URL to a disposable database with migrations applied")
	}
	db, err := database.New(url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	type resetMail struct{ email, code string }
	mailbox := make(chan resetMail, 4)
	mux := newMux(t.Context(), db, strings.Repeat("test", 8), func(_ context.Context, email, code string) error {
		mailbox <- resetMail{email, code}
		return nil
	})
	request := func(method, path, token, body string, status int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, "/api"+path, bytes.NewBufferString(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s returned %d, want %d", method, path, rec.Code, status)
		}
		var value map[string]any
		if len(rec.Body.Bytes()) > 0 && rec.Body.Bytes()[0] == '{' {
			if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
				t.Fatal(err)
			}
		}
		return value
	}
	const password = `{"password":"LifecyclePassword123!"}`
	stamp := time.Now().UnixNano()
	register := func(role string) (string, string, int64) {
		email := fmt.Sprintf("%s-%d@example.test", role, stamp)
		value := request("POST", "/auth/register", "", fmt.Sprintf(`{"email":%q,"password":"LifecyclePassword123!"}`, email), 201)
		return email, value["token"].(string), int64(value["user_id"].(float64))
	}
	_, owner, ownerID := register("owner")
	email, clerk, clerkID := register("employee")
	_, other, _ := register("other")
	createBusiness := func(token string) (string, int64) {
		value := request("POST", "/businesses", token, `{"name":"Lifecycle test"}`, 201)
		id := int64(value["business_id"].(float64))
		return fmt.Sprintf("/businesses/%d", id), id
	}
	shop, shopID := createBusiness(owner)
	otherShop, _ := createBusiness(other)

	invite := func() string {
		return request("POST", shop+"/invitations", owner, "", 201)["token"].(string)
	}
	accept := func(token, code string, status int) {
		request("POST", "/invitations/accept", token, fmt.Sprintf(`{"token":%q}`, code), status)
	}
	firstInvite := request("POST", shop+"/invitations", owner, "", 201)
	secondInvite := request("POST", shop+"/invitations", owner, "", 201)
	accept(other, secondInvite["token"].(string), 200)
	accept(clerk, firstInvite["token"].(string), 200)
	request("GET", shop+"/employees", owner, "", 200)
	request("GET", shop+"/employees", clerk, "", 404)
	request("DELETE", "/auth/me", owner, password, 409)

	revoked := request("POST", shop+"/invitations", owner, "", 201)
	request("DELETE", fmt.Sprintf("%s/invitations/%v", shop, revoked["invitation_id"]), owner, "", 204)
	accept(clerk, revoked["token"].(string), 410)
	olderPending := request("POST", shop+"/invitations", owner, "", 201)
	pending := request("POST", shop+"/invitations", owner, "", 201)
	request("GET", shop+"/invitations", clerk, "", 403)
	req := httptest.NewRequest("GET", "/api"+shop+"/invitations", nil)
	req.Header.Set("Authorization", "Bearer "+owner)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var invitations []struct {
		ID         int64      `json:"invitation_id"`
		Status     string     `json:"status"`
		AcceptedAt *time.Time `json:"accepted_at"`
		Employee   *struct {
			MembershipID int64  `json:"membership_id"`
			Email        string `json:"email"`
		} `json:"employee"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &invitations); rec.Code != 200 || err != nil || len(invitations) != 4 {
		t.Fatalf("expected two pending and two accepted invitations, HTTP %d, count %d, %v", rec.Code, len(invitations), err)
	}
	if invitations[0].ID != int64(pending["invitation_id"].(float64)) || invitations[0].Status != "pending" ||
		invitations[0].Employee != nil || invitations[0].AcceptedAt != nil ||
		invitations[1].ID != int64(olderPending["invitation_id"].(float64)) || invitations[1].Status != "pending" ||
		invitations[2].Status != "accepted" || invitations[3].Status != "accepted" ||
		invitations[2].ID != int64(firstInvite["invitation_id"].(float64)) ||
		invitations[3].ID != int64(secondInvite["invitation_id"].(float64)) ||
		invitations[2].AcceptedAt == nil || invitations[3].AcceptedAt == nil ||
		!invitations[2].AcceptedAt.After(*invitations[3].AcceptedAt) ||
		invitations[2].Employee == nil || invitations[2].Employee.MembershipID < 1 || invitations[2].Employee.Email != email {
		t.Fatal("invitation order or accepted employee details are incorrect")
	}
	if strings.Contains(rec.Body.String(), pending["token"].(string)) {
		t.Fatal("invitation list exposed the invitation token")
	}

	service := request("POST", shop+"/services", owner, `{"name":"Cut","current_price":100.50}`, 201)["service_id"]
	addedService := request("POST", shop+"/services", owner, `{"name":"Wash","current_price":40.25}`, 201)["service_id"]
	foreignService := request("POST", otherShop+"/services", other, `{"name":"Foreign","current_price":1}`, 201)["service_id"]
	firstVisit := request("POST", shop+"/visits", clerk, fmt.Sprintf(`{"new_customer":{"name":"First","phone":"55501"},"service_ids":[%v]}`, service), 201)["visit_id"]
	lookUp := request("GET", shop+"/customers?q=First", clerk, "", 200)
	customer := lookUp["items"].([]any)[0].(map[string]any)["customer_id"]
	customerPath := fmt.Sprintf("/customers/%v", customer)
	visitPath := fmt.Sprintf("/visits/%v", firstVisit)
	ratingPath := visitPath + "/return-rating"
	const highRating = `{"likelihood":"high"}`
	request("PUT", shop+ratingPath, "", highRating, 401)
	request("PUT", otherShop+ratingPath, other, highRating, 404)
	request("PUT", shop+ratingPath, other, highRating, 404)
	request("PUT", shop+ratingPath, clerk, `{"likelihood":"unknown"}`, 400)
	request("PUT", shop+ratingPath, clerk, highRating, 204)
	request("PUT", shop+ratingPath, clerk, `{"likelihood":"medium"}`, 204)
	var likelihood string
	if err := db.QueryRow(t.Context(), `SELECT likelihood FROM visit_return_ratings WHERE business_id = $1 AND visit_id = $2`,
		shopID, int64(firstVisit.(float64))).Scan(&likelihood); err != nil || likelihood != "medium" {
		t.Fatalf("return rating was not updated: %q, %v", likelihood, err)
	}
	request("PUT", otherShop+customerPath, other, `{"name":"Wrong tenant"}`, 404)
	request("PUT", shop+customerPath, clerk, `{"name":"Updated","phone":null}`, 204)
	updated := request("GET", shop+"/customers?q=Updated", clerk, "", 200)["items"].([]any)
	if len(updated) != 1 || updated[0].(map[string]any)["phone"] != nil {
		t.Fatal("customer update did not clear the phone and change the name")
	}

	request("PUT", fmt.Sprintf("%s/services/%v", shop, service), owner, `{"name":"Cut","current_price":120,"active":true}`, 200)
	request("PATCH", shop+visitPath, other, `{"visited_at":"2026-01-01T10:00:00Z"}`, 404)
	request("PATCH", otherShop+visitPath, other, `{"visited_at":"2026-01-01T10:00:00Z"}`, 404)
	request("PATCH", shop+visitPath, owner, fmt.Sprintf(`{"service_ids":[%v]}`, foreignService), 404)
	request("PATCH", shop+visitPath, clerk, fmt.Sprintf(`{"service_ids":[%v,%v],"visited_at":"2026-01-01T10:00:00Z"}`, service, addedService), 204)
	history := request("GET", shop+customerPath+"/visits", owner, "", 200)["items"].([]any)
	if len(history) != 1 || history[0].(map[string]any)["total_amount"] != "140.75" {
		t.Fatal("visit correction failed to keep the original service price")
	}
	secondVisit := request("POST", shop+"/visits", clerk, fmt.Sprintf(`{"customer_id":%v,"service_ids":[%v]}`, customer, service), 201)["visit_id"]
	cancelPath := fmt.Sprintf("%s/visits/%v", shop, secondVisit)
	request("PUT", cancelPath+"/return-rating", clerk, highRating, 204)
	request("DELETE", cancelPath, other, "", 404)
	request("DELETE", cancelPath, owner, "", 204)
	request("PUT", cancelPath+"/return-rating", clerk, highRating, 404)
	var remainingRatings int
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM visit_return_ratings WHERE business_id = $1`, shopID).
		Scan(&remainingRatings); err != nil || remainingRatings != 1 {
		t.Fatalf("cancelling the second visit should leave only the first rating: %d, %v", remainingRatings, err)
	}
	request("PATCH", cancelPath, owner, `{"visited_at":"2026-01-01T10:00:00Z"}`, 404)

	var embeddingID int64
	if err := db.QueryRow(context.Background(), `INSERT INTO face_embeddings
		(business_id, customer_id, embedding, model_version, consented_at)
		VALUES ($1, $2, '[1,0]'::vector, 'test', now()) RETURNING id`,
		shopID, int64(customer.(float64))).Scan(&embeddingID); err != nil {
		t.Fatal(err)
	}
	request("DELETE", shop+customerPath, clerk, "", 404)
	request("DELETE", shop+customerPath, owner, "", 204)
	request("PUT", shop+ratingPath, clerk, highRating, 404)
	if err := db.QueryRow(t.Context(), `SELECT count(*) FROM visit_return_ratings WHERE business_id = $1`, shopID).
		Scan(&remainingRatings); err != nil || remainingRatings != 0 {
		t.Fatalf("customer deletion left ratings: %d, %v", remainingRatings, err)
	}
	var embeddingExists bool
	if err := db.QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM face_embeddings WHERE id = $1)`,
		embeddingID).Scan(&embeddingExists); err != nil || embeddingExists {
		t.Fatalf("customer deletion left a face embedding: %v", err)
	}
	request("GET", shop+customerPath+"/visits", owner, "", 404)
	request("POST", shop+"/visits", clerk, fmt.Sprintf(`{"customer_id":%v,"service_ids":[%v]}`, customer, service), 404)
	shopHistory := request("GET", shop+"/visits", owner, "", 200)
	items := shopHistory["items"].([]any)
	if shopHistory["total"] != float64(1) || len(items) != 1 || items[0].(map[string]any)["customer_name"] != "Silinmiş müşteri" {
		t.Fatal("business history did not exclude cancellation and anonymize the remaining visit")
	}

	revenueRange := "/revenue-summary?from=2026-01-01T13:00:00%2B03:00&to=2027-01-01T00:00:00Z"
	summary := request("GET", shop+revenueRange, clerk, "", 200)
	if summary["visit_count"] != float64(1) || summary["total_amount"] != "140.75" {
		t.Fatal("revenue excludes cancelled visits and counts each remaining visit once at its stored prices")
	}
	emptyRange := "/revenue-summary?from=2026-01-01T09:00:00Z&to=2026-01-01T10:00:00Z"
	summary = request("GET", shop+emptyRange, owner, "", 200)
	if summary["visit_count"] != float64(0) || summary["total_amount"] != "0.00" {
		t.Fatal("revenue range should exclude the end timestamp and return zero for an empty range")
	}
	request("GET", otherShop+revenueRange, clerk, "", 404)
	request("GET", shop+revenueRange, "", "", 401)
	request("GET", shop+"/revenue-summary?from=2026-01-02T00:00:00Z&to=2026-01-01T00:00:00Z", owner, "", 400)

	request("POST", "/auth/password/reset/request", "", `{"email":"unknown@example.test"}`, 202)
	request("POST", "/auth/password/reset/request", "", fmt.Sprintf(`{"email":%q}`, email), 202)
	var code string
	select {
	case mail := <-mailbox:
		if mail.email != email {
			t.Fatal("reset email was sent to the wrong address")
		}
		code = mail.code
	case <-time.After(5 * time.Second):
		t.Fatal("reset email was not dispatched")
	}
	request("POST", "/auth/password/reset/request", "", fmt.Sprintf(`{"email":%q}`, email), 202)
	request("POST", "/auth/password/reset/request", "", fmt.Sprintf(`{"email":%q}`, email), 429)

	resetBody := fmt.Sprintf(`{"email":%q,"code":%q,"new_password":"ReplacementPassword123!"}`, email, code)
	var previousExpiry time.Time
	if err := db.QueryRow(t.Context(), `UPDATE users SET reset_code_expires_at = now() - interval '1 minute'
		WHERE id = $1 RETURNING reset_last_requested_at + interval '15 minutes'`, clerkID).Scan(&previousExpiry); err != nil {
		t.Fatal(err)
	}
	request("POST", "/auth/password/reset", "", resetBody, 401)
	if err := db.QueryRow(t.Context(), `UPDATE users SET reset_code_expires_at = $2 WHERE id = $1 RETURNING id`,
		clerkID, previousExpiry).Scan(&clerkID); err != nil {
		t.Fatal(err)
	}
	request("POST", "/auth/password/reset", "", resetBody, 204)
	request("POST", "/auth/password/reset", "", resetBody, 401)
	request("GET", "/auth/me", clerk, "", 401)
	clerk = request("POST", "/auth/login", "", fmt.Sprintf(`{"email":%q,"password":"ReplacementPassword123!"}`, email), 200)["token"].(string)

	var clerkMembership int64
	if err := db.QueryRow(context.Background(), `SELECT id FROM business_memberships WHERE business_id=$1 AND user_id=$2`, shopID, clerkID).Scan(&clerkMembership); err != nil {
		t.Fatal(err)
	}
	removePath := fmt.Sprintf("/employees/%d", clerkMembership)
	request("DELETE", otherShop+removePath, other, "", 404)
	request("DELETE", shop+removePath, clerk, "", 404)
	request("DELETE", shop+removePath, owner, "", 204)
	request("GET", shop+"/visits", clerk, "", 404)
	request("GET", "/auth/me", clerk, "", 200)
	accept(clerk, invite(), 200)
	request("GET", shop+"/visits", clerk, "", 200)
	request("DELETE", "/auth/me", clerk, `{"password":"ReplacementPassword123!"}`, 204)
	request("GET", "/auth/me", clerk, "", 401)
	request("DELETE", "/auth/me", owner, password, 409)
	request("DELETE", "/auth/me", other, password, 204)
	pendingInvite := invite()
	request("DELETE", "/auth/me", owner, password, 204)
	request("GET", "/auth/me", owner, "", 401)
	_, outsider, _ := register("outsider")
	accept(outsider, pendingInvite, 410)

	var preserved bool
	err = db.QueryRow(context.Background(), `
		SELECT count(*) = 2 AND count(*) FILTER (WHERE cancelled_at IS NOT NULL) = 1
			AND bool_and(employee_membership_id = $2)
			AND EXISTS (SELECT 1 FROM users WHERE id = $3 AND email IS NULL AND deleted_at IS NOT NULL)
			AND EXISTS (SELECT 1 FROM users WHERE id = $4 AND email IS NULL AND deleted_at IS NOT NULL)
		FROM visits WHERE business_id = $1`, shopID, clerkMembership, ownerID, clerkID).Scan(&preserved)
	if err != nil || !preserved {
		t.Fatalf("archived visit or account state incorrect: %v", err)
	}
}
