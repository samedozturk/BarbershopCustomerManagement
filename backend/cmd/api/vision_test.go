package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"

	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"barbershop/internal/platform/database"
	"barbershop/internal/vision"
)

func TestCameraWorkerFlow(t *testing.T) {
	url := os.Getenv("BARBERSHOP_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("disposable PostgreSQL required")
	}
	db, err := database.New(url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	secret := strings.Repeat("test", 8)
	mux := newMux(t.Context(), db, secret, nil)
	call := func(method, path, token, body string, status int) map[string]any {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s: status %d, want %d (%s)", method, path, rec.Code, status, rec.Body.String())
		}
		value := map[string]any{}
		if bytes.HasPrefix(rec.Body.Bytes(), []byte("{")) {
			if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
				t.Fatal(err)
			}
		}
		return value
	}
	register := func(role string) (string, int64) {
		data := call("POST", "/api/auth/register", "", fmt.Sprintf(`{"email":"vision-%s@example.test","password":"CameraTest123!"}`, role), 201)
		return data["token"].(string), int64(data["user_id"].(float64))
	}
	owner, _ := register("owner")
	clerk, clerkID := register("clerk")
	business := int64(call("POST", "/api/businesses", owner, `{"name":"Camera test"}`, 201)["business_id"].(float64))
	prefix := fmt.Sprintf("/api/businesses/%d", business)
	invite := call("POST", prefix+"/invitations", owner, "", 201)["token"]
	call("POST", "/api/invitations/accept", clerk, fmt.Sprintf(`{"token":%q}`, invite), 200)
	var membership int64
	if err := db.QueryRow(t.Context(), "SELECT id FROM business_memberships WHERE business_id=$1 AND user_id=$2", business, clerkID).Scan(&membership); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	config := vision.Config{SocketPath: filepath.Join(dir, "api.sock")}
	stop, err := vision.Start(db, config)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	transport := http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", config.SocketPath)
	}}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: &transport, Timeout: 3 * time.Second}
	scope := business
	worker := func(method, path, body string, status int) map[string]any {
		t.Helper()
		request, err := http.NewRequestWithContext(t.Context(), method, "http://socket"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if method != "GET" {
			request.Header.Set("X-Vision-Business", fmt.Sprint(scope))
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(response.Body)
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != status {
			t.Fatalf("%s: got %d, want %d (%s)", path, response.StatusCode, status, data)
		}
		var value map[string]any
		if err := json.Unmarshal(data, &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	chairs := prefix + "/service-chairs"
	chair := fmt.Sprintf("%s/%d", chairs, membership)
	call("GET", chairs, clerk, "", 403)
	call("GET", "/v1/work", owner, "", 404)
	call("PUT", chair, owner, `{"stream_url":"127.0.0.1"}`, 400)
	call("PUT", chair, owner, `{"stream_url":"rtsp://192.168.55.50:8080"}`, 400)
	rtsp := call("PUT", chair, owner, `{"stream_url":"rtsp://192.168.55.50:8080/live"}`, 200)
	call("DELETE", chair+"?assignment_id="+rtsp["assignment_id"].(string), owner, "", 204)
	assignment := call("PUT", chair, owner, `{"stream_url":"192.168.55.50"}`, 200)
	if assignment["stream_url"] != "http://192.168.55.50:8080/video" {
		t.Fatal("URL was not normalized")
	}
	if call("PUT", chair, owner, `{"stream_url":"http://192.168.55.50:8080/video"}`, 200)["assignment_id"] != assignment["assignment_id"] {
		t.Fatal("same URL rotated assignment")
	}
	work := worker("GET", "/v1/work", "", 200)
	if len(work["cameras"].([]any)) != 1 {
		t.Fatal("worker did not see camera")
	}
	if _, ok := work["cameras"].([]any)[0].(map[string]any)["panel"]; ok {
		t.Fatal("unexpected diagnostics")
	}
	panel := func() map[string]any {
		for _, item := range worker("GET", "/v1/work?panel=1", "", 200)["cameras"].([]any) {
			camera := item.(map[string]any)
			if camera["assignment_id"] == assignment["assignment_id"] {
				return camera["panel"].(map[string]any)
			}
		}
		t.Fatal("missing assignment")
		return nil
	}
	if info := panel(); info["role"] != "employee" || info["email"] == nil || info["latest"] != nil {
		t.Fatal("wrong camera details")
	}
	customer := call("POST", prefix+"/customers", clerk, `{"name":"Camera fixture"}`, 201)["customer_id"]
	jobID := "e76324af-6e30-405c-8ce4-3e7b54364854"
	jobPath := fmt.Sprintf("%s/customers/%v/face-enrollments", prefix, customer)
	jobBody := fmt.Sprintf(`{"assignment_id":%q,"request_id":%q}`, assignment["assignment_id"], jobID)
	call("POST", jobPath, clerk, jobBody, 202)
	call("POST", jobPath, clerk, jobBody, 200)
	vector := make([]float64, 128)
	vector[0] = 1
	embedding, _ := json.Marshal(vector)
	faceBody := fmt.Sprintf(`"assignment_id":%q,"model_version":"sface-2021dec-yunet-2023mar-v1","embedding":%s`, assignment["assignment_id"], embedding)
	outcome := worker("POST", "/v1/enrollments/"+jobID+"/result", "{"+faceBody+"}", 200)
	if outcome["status"] != "succeeded" {
		t.Fatal("enrollment did not succeed")
	}
	worker("POST", "/v1/enrollments/"+jobID+"/result", "{"+faceBody+"}", 200)
	if err := db.QueryRow(t.Context(), `INSERT INTO face_embeddings(business_id,customer_id,model_version,embedding,consented_at)
        VALUES($1,$2,'sface-2021dec-yunet-2023mar-v1','[1,0,0]',now()) RETURNING customer_id`, business, int64(customer.(float64))).Scan(new(int64)); err != nil {
		t.Fatal(err)
	}
	key := assignment["camera_key"]
	match := worker("POST", "/v1/match", fmt.Sprintf(`{"camera_key":%q,%s}`, key, faceBody), 200)
	details := worker("POST", "/v1/match?panel=1", fmt.Sprintf(`{"camera_key":%q,%s}`, key, faceBody), 200)
	if details["name"] != "Camera fixture" || details["distance"] != float64(0) || match["name"] != nil {
		t.Fatal("invalid match details")
	}
	if match["suggested_customer_id"] != customer {
		t.Fatal("worker did not find enrolled customer")
	}
	otherOwner, _ := register("second-owner")
	other := int64(call("POST", "/api/businesses", otherOwner, `{"name":"Other shop"}`, 201)["business_id"].(float64))
	var secondMember int64
	if err := db.QueryRow(t.Context(), "SELECT id FROM business_memberships WHERE business_id=$1", other).Scan(&secondMember); err != nil {
		t.Fatal(err)
	}
	secondPath := fmt.Sprintf("/api/businesses/%d/service-chairs/%d", other, secondMember)
	call("PUT", secondPath, owner, `{"stream_url":"10.4.3.2:9623"}`, 403)
	second := call("PUT", secondPath, otherOwner, `{"stream_url":"10.4.3.2:9623"}`, 200)
	all := worker("GET", "/v1/work", "", 200)["cameras"].([]any)
	if len(all) != 2 || all[0].(map[string]any)["business_id"] != float64(business) || all[1].(map[string]any)["business_id"] != float64(other) {
		t.Fatal("incomplete multi-business discovery")
	}
	scope = other
	worker("POST", "/v1/match", fmt.Sprintf(`{"camera_key":%q,%s}`, key, faceBody), 409)
	secondBody := strings.Replace(faceBody, assignment["assignment_id"].(string), second["assignment_id"].(string), 1)
	if worker("POST", "/v1/match", fmt.Sprintf(`{"camera_key":%q,%s}`, second["camera_key"], secondBody), 200)["suggested_customer_id"] != nil {
		t.Fatal("cross-business match")
	}
	scope = business
	now := time.Now().UTC()
	event := fmt.Sprintf(`{"event_id":"880f8d2d-7f99-4e50-8b89-19f3597bb75a","camera_key":%q,
		"assignment_id":%q,"started_at":%q,"ended_at":%q,"suggested_customer_id":%v}`,
		key, assignment["assignment_id"], now.Add(-time.Minute).Format(time.RFC3339), now.Format(time.RFC3339), customer)
	scope = other
	worker("POST", "/v1/sessions", event, 409)
	secondEvent := strings.Replace(strings.Replace(event, key.(string), second["camera_key"].(string), 1), assignment["assignment_id"].(string), second["assignment_id"].(string), 1)
	otherSession := worker("POST", "/v1/sessions", secondEvent, 201)
	var isolated bool
	if err := db.QueryRow(t.Context(), "SELECT suggested_customer_id IS NULL AND assigned_membership_id=$1 FROM service_sessions WHERE business_id=$2 AND id=$3", secondMember, other, int64(otherSession["session_id"].(float64))).Scan(&isolated); err != nil || !isolated {
		t.Fatal("wrong tenant or customer", err)
	}
	call("DELETE", secondPath+"?assignment_id="+second["assignment_id"].(string), otherOwner, "", 204)
	scope = business
	session := worker("POST", "/v1/sessions", event, 201)
	if worker("POST", "/v1/sessions", event, 200)["session_id"] != session["session_id"] {
		t.Fatal("duplicate session")
	}
	if latest := panel()["latest"].(map[string]any); latest["id"] != session["session_id"] || latest["status"] != "pending" {
		t.Fatal("wrong pending session")
	}
	service := call("POST", prefix+"/services", owner, `{"name":"Test cut","current_price":100}`, 201)["service_id"]
	confirm := fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, session["session_id"])
	confirmBody := fmt.Sprintf(`{"customer_id":%v,"service_ids":[%v]}`, customer, service)
	call("POST", confirm, owner, confirmBody, 404)
	call("POST", confirm, clerk, confirmBody, 201)
	call("POST", confirm, clerk, confirmBody, 409)
	if panel()["latest"].(map[string]any)["status"] != "confirmed" {
		t.Fatal("missing confirmation")
	}
	var visits int
	var revenue string
	if err := db.QueryRow(t.Context(), `SELECT count(*),sum(vs.price)::text FROM visit_services vs
        JOIN visits v ON v.business_id=vs.business_id AND v.id=vs.visit_id WHERE v.business_id=$1`, business).Scan(&visits, &revenue); err != nil {
		t.Fatal(err)
	}
	if visits != 1 || revenue != "100.00" {
		t.Fatalf("unexpected visits or revenue: %d %s", visits, revenue)
	}
	call("DELETE", fmt.Sprintf("%s/employees/%d", prefix, membership), owner, "", 204)
	worker("POST", "/v1/sessions", event, 200)
	worker("POST", "/v1/sessions", strings.Replace(event, "880f8d2d-7f99-4e50-8b89-19f3597bb75a", "775742a2-7aa3-4137-b890-91d74e73837b", 1), 409)
	if len(worker("GET", "/v1/work", "", 200)["cameras"].([]any)) != 0 {
		t.Fatal("removed employee left a camera")
	}
}
