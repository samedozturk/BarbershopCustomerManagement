package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"

	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"barbershop/internal/customers"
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
	scans := vision.NewScanQueue()
	mux := newMux(t.Context(), db, secret, nil, scans)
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
		if bytes.HasPrefix(rec.Body.Bytes(), []byte("[")) {
			var items []map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
				t.Fatal(err)
			}
			value["items"] = items
		}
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
	stop, err := vision.Start(db, config, scans)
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
	livePath := prefix + "/chair-status"
	heartbeat := fmt.Sprintf(`{"assignment_id":%q,"state":"active","seconds":39}`, assignment["assignment_id"])
	worker("POST", "/v1/chair-status", heartbeat, 200)
	worker("POST", "/v1/chair-status", strings.Replace(heartbeat, "active", "bogus", 1), 400)
	call("POST", "/v1/chair-status", owner, heartbeat, 404)
	var boss int64
	if err := db.QueryRow(t.Context(), "SELECT id FROM business_memberships WHERE business_id=$1 AND role='owner'", business).Scan(&boss); err != nil {
		t.Fatal(err)
	}
	bossPath := fmt.Sprintf("%s/%d", chairs, boss)
	bossChair := call("PUT", bossPath, owner, `{"stream_url":"10.0.0.123"}`, 200)
	if len(call("GET", livePath, owner, "", 200)["chairs"].([]any)) != 2 {
		t.Fatal("owner needs both chairs")
	}
	mine := call("GET", livePath, clerk, "", 200)["chairs"].([]any)
	if len(mine) != 1 {
		t.Fatal("unexpected chair visibility")
	}
	summary := mine[0].(map[string]any)
	if summary["state"] != "active" || summary["seconds"] != float64(39) || summary["stream_url"] != nil || summary["assignment_id"] != nil {
		t.Fatal("invalid live summary")
	}
	call("DELETE", bossPath+"?assignment_id="+bossChair["assignment_id"].(string), owner, "", 204)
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
	preview := worker("POST", "/v1/match?employee_only=1", fmt.Sprintf(`{"camera_key":%q,%s}`, key, faceBody), 200)
	if len(preview) != 1 || preview["employee_match"] != false {
		t.Fatal("employee-only check must not return customer matches")
	}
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
	worker("POST", "/v1/chair-status", heartbeat, 409)
	call("GET", livePath, otherOwner, "", 403)
	worker("POST", "/v1/match", fmt.Sprintf(`{"camera_key":%q,%s}`, key, faceBody), 409)
	secondBody := strings.Replace(faceBody, assignment["assignment_id"].(string), second["assignment_id"].(string), 1)
	if worker("POST", "/v1/match", fmt.Sprintf(`{"camera_key":%q,%s}`, second["camera_key"], secondBody), 200)["suggested_customer_id"] != nil {
		t.Fatal("cross-business match")
	}
	scope = business
	now := time.Now().UTC()
	event := fmt.Sprintf(`{"event_id":"880f8d2d-7f99-4e50-8b89-19f3597bb75a","camera_key":%q,
		"assignment_id":%q,"started_at":%q,"ended_at":%q,"suggested_customer_id":%v}`,
		key, assignment["assignment_id"], now.Add(-6*time.Minute).Format(time.RFC3339), now.Add(-5*time.Minute).Format(time.RFC3339), customer)
	scope = other
	worker("POST", "/v1/sessions", event, 409)
	secondEvent := strings.Replace(strings.Replace(event, key.(string), second["camera_key"].(string), 1), assignment["assignment_id"].(string), second["assignment_id"].(string), 1)
	// Return at exactly 15 minutes, recognized only after a minute in the chair.
	// A separate mirror interval must remain independently actionable.
	at := func(seconds int) string {
		return now.Add(time.Duration(seconds) * time.Second).Format(time.RFC3339Nano)
	}
	gapEvent := func(id string, from, to int, extra string) string {
		return fmt.Sprintf(`{"event_id":%q,"camera_key":%q,"assignment_id":%q,"started_at":%q,"ended_at":%q%s}`,
			id, second["camera_key"], second["assignment_id"], at(from), at(to), extra)
	}
	before := "bc2b5c0d-28e3-45f5-a626-43874d0bfd05"
	mirror := "ed63f0e8-8993-4757-b8b7-f30e8e941411"
	after := "17541328-8002-44ad-9979-9ebd918be926"
	parent := worker("POST", "/v1/sessions", gapEvent(before, -1020, -960, ""), 201)["session_id"]
	middle := worker("POST", "/v1/sessions", gapEvent(mirror, -800, -620, `,"service_score":50,"match_reason":"no_match"`), 201)["session_id"]
	reserve := func(start int, proof string, status int) {
		worker("POST", "/v1/sessions/"+before+"/hold-return", fmt.Sprintf(
			`{"assignment_id":%q,"returning_event_id":%q,"started_at":%q,"verified_at":%q,"intervening_events":[%s]}`,
			second["assignment_id"], after, at(start), at(0), proof), status)
	}
	reserve(-60, "", 409)
	reserve(-59, fmt.Sprintf("%q", mirror), 409)
	reserve(-60, fmt.Sprintf("%q", mirror), 200)
	worker("POST", "/v1/sessions", gapEvent(after, -60, -5, fmt.Sprintf(`,"previous_event_id":%q`, before)), 201)
	shop := fmt.Sprintf("/api/businesses/%d", other)
	cut := call("POST", shop+"/services", otherOwner, `{"name":"Break test","current_price":80}`, 201)["service_id"]
	call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", shop, parent), otherOwner,
		fmt.Sprintf(`{"create_guest":true,"service_ids":[%v],"session_revision":1}`, cut), 201)
	zone, err := time.LoadLocation("Europe/Istanbul")
	if err != nil {
		t.Fatal(err)
	}
	day := now.Add(-5 * time.Second).In(zone).Format(time.DateOnly)
	if summary := call("GET", shop+"/daily-summary?date="+day, otherOwner, "", 200); summary["average_seconds"] != float64(115) {
		t.Fatalf("break time counted as service: %v", summary)
	}
	items := call("GET", shop+"/service-sessions", otherOwner, "", 200)["items"].([]map[string]any)
	if len(items) != 1 || items[0]["review_reason"] != "break" || items[0]["session_id"] != middle {
		t.Fatal("mirror event not separated after verified return", items)
	}
	call("POST", fmt.Sprintf("%s/service-sessions/%v/dismiss?reason=no_service&session_revision=1", shop, middle), otherOwner, "", 204)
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
	// A linked camera interval needs a barber decision before either interval can be booked.
	firstID := "5f1f3771-2d85-45ea-a148-9d4e37f59958"
	nextID := "9d9985ef-ae24-4610-826d-f057ad9d7f61"
	t0 := now.Add(-4 * time.Minute).Format(time.RFC3339)
	t1 := now.Add(-3 * time.Minute).Format(time.RFC3339)
	t2 := now.Add(-2 * time.Minute).Format(time.RFC3339)
	makeEvent := func(id, start, end, extra string) string {
		return fmt.Sprintf(`{"event_id":%q,"camera_key":%q,"assignment_id":%q,"started_at":%q,"ended_at":%q%s}`,
			id, key, assignment["assignment_id"], start, end, extra)
	}
	link := fmt.Sprintf(`,"previous_event_id":%q,"candidate_customer_ids":[%v]`, firstID, customer)
	nextBody := makeEvent(nextID, t1, t2, link)
	diagnostic := makeEvent("c17994c5-b38a-4a1a-99f3-645003f5b83f", t0, t1, `,"match_reason":"match_unavailable"`)
	next := worker("POST", "/v1/sessions", nextBody, 201)["session_id"]
	first := worker("POST", "/v1/sessions", makeEvent(firstID, t0, t1, `,"awaits_next":true`), 201)["session_id"]
	worker("POST", "/v1/sessions", nextBody, 200)
	firstPath := fmt.Sprintf("%s/service-sessions/%v", prefix, first)
	nextPath := fmt.Sprintf("%s/service-sessions/%v", prefix, next)
	guestBody := fmt.Sprintf(`{"create_guest":true,"service_ids":[%v]}`, service)
	call("POST", nextPath+"/dismiss?reason=invalid", clerk, "", 400)
	call("POST", nextPath+"/dismiss?reason=no_service", clerk, "", 204)
	if call("GET", livePath, owner, "", 200)["false_detections"] != float64(1) {
		t.Fatal("missing camera feedback")
	}
	visit := call("POST", firstPath+"/confirm", clerk, guestBody, 201)["visit_id"]
	call("POST", firstPath+"/confirm", clerk, guestBody, 409)
	var guest int64
	if err := db.QueryRow(t.Context(), `SELECT customer_id FROM visits WHERE business_id=$1 AND id=$2`, business, int64(visit.(float64))).Scan(&guest); err != nil {
		t.Fatal(err)
	}
	guestPath := fmt.Sprintf("%s/customers/%d", prefix, guest)
	if call("GET", prefix+"/customers?is_guest=true", clerk, "", 200)["total"] != float64(1) {
		t.Fatal("guest filter lost the new profile")
	}
	call("PUT", guestPath, clerk, `{"name":"Updated guest"}`, 204)
	if call("GET", prefix+"/customers?is_guest=true", clerk, "", 200)["total"] != float64(0) {
		t.Fatal("guest conversion kept the flag")
	}
	sampleEvent := "c0584acb-bbc4-4185-9997-a4f9a3a6a3c7"
	sampleSession := worker("POST", "/v1/sessions", makeEvent(sampleEvent, t1, t2, ""), 201)["session_id"]
	samples := make([][]float64, 3)
	for i := range samples {
		samples[i] = make([]float64, 128)
		samples[i][1] = 1
	}
	rawSamples, _ := json.Marshal(samples)
	samplePath := fmt.Sprintf("/v1/sessions/%v/samples", sampleSession)
	sampleBody := fmt.Sprintf(`{"event_id":%q,"assignment_id":%q,"model_version":"sface-2021dec-yunet-2023mar-v1","embeddings":%s}`, sampleEvent, assignment["assignment_id"], rawSamples)
	worker("POST", samplePath, sampleBody, 200)
	booked := call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, sampleSession), clerk, guestBody, 201)
	if booked["face_saved"] != true {
		t.Fatal("confirmation did not report stored face samples")
	}
	newVisit := booked["visit_id"]
	var matchedGuest int64
	if err := db.QueryRow(t.Context(), `SELECT customer_id FROM visits WHERE business_id=$1 AND id=$2`, business, int64(newVisit.(float64))).Scan(&matchedGuest); err != nil {
		t.Fatal(err)
	}
	rawFace, _ := json.Marshal(samples[0])
	matchBody := fmt.Sprintf(`{"camera_key":%q,"assignment_id":%q,"model_version":"sface-2021dec-yunet-2023mar-v1","embedding":%s}`, key, assignment["assignment_id"], rawFace)
	if result := worker("POST", "/v1/match", matchBody, 200); result["suggested_customer_id"] != float64(matchedGuest) || len(result["candidates"].([]any)) != 1 {
		t.Fatal("guest samples did not match a single profile")
	}
	worker("POST", samplePath, sampleBody, 404)
	for _, eventID := range []string{"1d8ac93a-7fe7-48ba-933e-1a628ccb530c", "8dc75b3b-763c-4766-81ff-dd590223cc4f", "a0703907-e6bf-4804-bb42-bf3a27884622", "e640498f-9c6c-42a4-9592-0c53577a483a"} {
		extra := fmt.Sprintf(`,"suggested_customer_id":%d`, matchedGuest)
		item := worker("POST", "/v1/sessions", makeEvent(eventID, t1, t2, extra), 201)
		call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, item["session_id"]), clerk,
			fmt.Sprintf(`{"customer_id":%d,"service_ids":[%v]}`, matchedGuest, service), 201)
	}
	matchedPath := fmt.Sprintf("%s/customers/%d", prefix, matchedGuest)
	call("PUT", matchedPath, clerk, `{"name":"Returning customer","phone":"5555551234"}`, 204)
	if err := db.QueryRow(t.Context(), `SELECT count(*),sum(vs.price)::text FROM visits v
            JOIN visit_services vs ON vs.business_id=v.business_id AND vs.visit_id=v.id
            WHERE v.business_id=$1 AND v.customer_id=$2`, business, matchedGuest).Scan(&visits, &revenue); err != nil || visits != 5 || revenue != "500.00" {
		t.Fatalf("guest history should survive conversion: %d %s %v", visits, revenue, err)
	}
	liveBody := strings.Replace(heartbeat, "}", fmt.Sprintf(`,"suggested_customer_id":%d}`, matchedGuest), 1)
	worker("POST", "/v1/chair-status", liveBody, 200)
	liveChair := call("GET", livePath, clerk, "", 200)["chairs"].([]any)[0].(map[string]any)
	if liveChair["suggested_customer_name"] != "Returning customer" || liveChair["last_services"].([]any)[0] != "Test cut" || liveChair["suggested_customer_id"] != nil {
		t.Fatal("wrong live summary")
	}
	worker("POST", "/v1/chair-status", strings.Replace(liveBody, "active", "break", 1), 400)
	t.Run("learn only confirmed strong and compatible views", func(t *testing.T) {
		for i, kind := range []string{"accepted", "duplicate", "outlier", "corrected", "ambiguous", "accepted", "accepted"} {
			eventID := fmt.Sprintf("06d75340-715b-4605-a6d5-%012d", i)
			extra := fmt.Sprintf(`,"match_reason":"strong","suggested_customer_id":%d`, matchedGuest)
			if kind == "ambiguous" {
				extra = `,"match_reason":"ambiguous"`
			}
			sid := worker("POST", "/v1/sessions", makeEvent(eventID, t1, t2, extra), 201)["session_id"]
			vec := make([]float64, 128)
			vec[1], vec[10+i] = .8, .6
			if kind == "duplicate" {
				vec[10], vec[11] = .6, 0
			}
			if kind == "outlier" {
				vec[1], vec[12] = 0, 1
			}
			views, _ := json.Marshal([][]float64{vec, vec, vec})
			body := strings.Replace(strings.Replace(sampleBody, sampleEvent, eventID, 1), string(rawSamples), string(views), 1)
			worker("POST", fmt.Sprintf("/v1/sessions/%v/samples", sid), body, 200)
			selected := matchedGuest
			if kind == "corrected" {
				selected = int64(customer.(float64))
			}
			confirmation := fmt.Sprintf(`{"customer_id":%d,"service_ids":[%v]}`, selected, service)
			if i == 0 || kind == "ambiguous" {
				found := false
				for _, pending := range call("GET", prefix+"/service-sessions", clerk, "", 200)["items"].([]map[string]any) {
					if pending["session_id"] != sid {
						continue
					}
					found = true
					if kind == "ambiguous" {
						if pending["quick_services"] != nil {
							t.Fatal("unexpected quick option")
						}
						break
					}
					preview, _ := json.Marshal(pending["quick_services"])
					if !strings.Contains(string(preview), "100.00") {
						t.Fatal("missing preview")
					}
					confirmation = strings.TrimSuffix(confirmation, "}") + `,"quick_services":` + string(preview) + "}"
					call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, sid), clerk, strings.Replace(confirmation, "100.00", "90.00", 1), 409)
				}
				if !found {
					t.Fatal("missing pending session")
				}
			}
			response := call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, sid), clerk, confirmation, 201)
			if response["face_saved"] != (kind == "accepted") {
				t.Fatalf("unexpected learning decision for %s", kind)
			}
		}
		var count, trained int
		if err := db.QueryRow(t.Context(), `SELECT count(*),count(*) FILTER(WHERE learned) FROM face_embeddings WHERE business_id=$1 AND customer_id=$2 AND revoked_at IS NULL`, business, matchedGuest).Scan(&count, &trained); err != nil || count != 5 || trained != 2 {
			t.Fatal("invalid bounded profile", err, count, trained)
		}
		metrics := call("GET", livePath, clerk, "", 200)
		if metrics["corrected"] != float64(1) || metrics["suggested"] != float64(6) {
			t.Fatal("wrong review counters", metrics)
		}
	})
	t.Run("optional learning failure preserves service", func(t *testing.T) {
		eventID := "8e6ca543-e7a6-4c12-a445-d34a9f68ca2c"
		extra := fmt.Sprintf(`,"match_reason":"strong","suggested_customer_id":%d`, matchedGuest)
		sid := worker("POST", "/v1/sessions", makeEvent(eventID, t1, t2, extra), 201)["session_id"]
		// Simulate an invalid vector in temporary storage after the API validation step.
		customers.KeepSessionFaces(business, int64(sid.(float64)), "sface-2021dec-yunet-2023mar-v1", []string{"invalid", "invalid", "invalid"}, time.Now().Add(time.Minute))
		response := call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, sid), clerk, fmt.Sprintf(`{"customer_id":%d,"service_ids":[%v]}`, matchedGuest, service), 201)
		if response["face_saved"] != false || response["visit_id"] == nil {
			t.Fatal("learning failure affected confirmation")
		}
	})
	t.Run("manual guest creation and reuse", func(t *testing.T) {
		profiles := prefix + "/customers"
		manual := prefix + "/visits"
		call("POST", profiles, clerk, `{"create_guest":true,"name":"Conflict"}`, 400)
		g := call("POST", profiles, clerk, `{"create_guest":true}`, 201)
		id := int64(g["customer_id"].(float64))
		if g["is_guest"] != true || g["name"] != fmt.Sprintf("Misafir #%d", id) || g["phone"] != nil {
			t.Fatal("invalid guest profile")
		}
		call("PUT", fmt.Sprintf("%s/%d", profiles, id), clerk, `{"create_guest":true}`, 400)
		results := call("GET", profiles+fmt.Sprintf("?q=Misafir%%20%%23%d&is_guest=true", id), clerk, "", 200)["items"].([]any)
		if len(results) != 1 || results[0].(map[string]any)["customer_id"] != g["customer_id"] {
			t.Fatal("guest not searchable")
		}
		check := func(wantGuests, wantVisits int, wantTotal string) {
			t.Helper()
			var count, n int
			var total string
			err := db.QueryRow(t.Context(), `SELECT count(distinct c.id),count(v.id),coalesce(sum(vs.price),0)::text
              FROM customers c LEFT JOIN visits v ON v.business_id=c.business_id AND v.customer_id=c.id
              LEFT JOIN visit_services vs ON vs.business_id=v.business_id AND vs.visit_id=v.id
              WHERE c.business_id=$1 AND c.id >= $2 AND c.is_guest`, business, id).Scan(&count, &n, &total)
			if err != nil || count != wantGuests || n != wantVisits || total != wantTotal {
				t.Fatalf("guests=%d visits=%d total=%s err=%v", count, n, total, err)
			}
		}
		check(1, 0, "0")
		call("POST", manual, clerk, `{"create_guest":true,"service_ids":[999999999]}`, 404)
		call("POST", manual, clerk, fmt.Sprintf(`{"create_guest":true,"customer_id":%d,"service_ids":[%v]}`, id, service), 400)
		check(1, 0, "0")
		call("POST", manual, clerk, fmt.Sprintf(`{"customer_id":%d,"service_ids":[%v]}`, id, service), 201)
		check(1, 1, "100.00")
		call("POST", manual, clerk, guestBody, 201)
		check(2, 2, "200.00")
	})
	for _, token := range []string{owner, clerk} {
		pushToken := "ExpoPushToken[test-owner]"
		if token == clerk {
			pushToken = "ExpoPushToken[test-assigned]"
		}
		call("POST", "/api/push-tokens", token, fmt.Sprintf(`{"token":%q,"platform":"android"}`, pushToken), 204)
	}
	t.Run("low service evidence is recoverable by assigned barber", func(t *testing.T) {
		id := "226e2f26-512a-49c9-8c40-981cc362d38a"
		body := makeEvent(id, t0, t1, `,"service_score":25,"match_reason":"no_match"`)
		worker("POST", "/v1/sessions", strings.Replace(body, `score":25`, `score":101`, 1), 400)
		sid := worker("POST", "/v1/sessions", body, 201)["session_id"]
		path := fmt.Sprintf("%s/service-sessions/%v", prefix, sid)
		var pushes int
		if err := db.QueryRow(t.Context(), "SELECT count(*) FROM push_outbox WHERE business_id=$1 AND session_id=$2", business, int64(sid.(float64))).Scan(&pushes); err != nil || pushes != 0 {
			t.Fatal("unexpected push", err, pushes)
		}
		check := func(reason any) {
			for _, row := range call("GET", prefix+"/service-sessions", clerk, "", 200)["items"].([]map[string]any) {
				if row["session_id"] == sid && row["review_reason"] == reason && row["service_score"] == float64(25) {
					return
				}
			}
			t.Fatal("missing session or incorrect classification")
		}
		check("standing")
		restore := path + "/restore?session_revision=0"
		call("POST", restore, owner, "", 409)
		call("POST", restore, clerk, "", 204)
		call("POST", restore, clerk, "", 409)
		worker("POST", "/v1/sessions", body, 200)
		check(nil)
		call("POST", path+"/dismiss?session_revision=1", clerk, "", 204)
		call("POST", path+"/restore?session_revision=2", clerk, "", 409)
	})
	t.Run("normal approval survives weak posture evidence", func(t *testing.T) {
		short := now.Add(-210 * time.Second).Format(time.RFC3339)
		for i, extra := range []string{
			`,"service_score":25,"match_reason":"no_match"`,
			fmt.Sprintf(`,"service_score":25,"suggested_customer_id":%v,"match_reason":"strong"`, customer),
			`,"service_score":25,"match_reason":"match_unavailable"`,
			`,"service_score":50,"match_reason":"no_match"`,
		} {
			end := t1
			if i == 0 {
				end = short
			}
			body := makeEvent(fmt.Sprintf("bd7bf767-0a8f-42b5-bfe2-fad1b8eb5e3%d", i), t0, end, extra)
			sid := worker("POST", "/v1/sessions", body, 201)["session_id"]
			var normal bool
			if err := db.QueryRow(t.Context(), `SELECT review_reason IS NULL AND EXISTS (
				SELECT 1 FROM push_outbox o WHERE o.business_id=s.business_id AND o.session_id=s.id)
				FROM service_sessions s WHERE business_id=$1 AND id=$2`, business, int64(sid.(float64))).Scan(&normal); err != nil || !normal {
				t.Fatal("normal session lost or silenced", i, err)
			}
			call("POST", fmt.Sprintf("%s/service-sessions/%v/dismiss", prefix, sid), clerk, "", 204)
		}
	})
	t.Run("short review archive and atomic dismissal", func(t *testing.T) {
		base := prefix + "/service-sessions"
		var ids []any
		for i, seconds := range []int{299, 180, 100, 300} {
			id := fmt.Sprintf("af673082-63e2-4784-8cef-fe6fd546353%d", i)
			body := makeEvent(id, at(-1500-seconds), at(-1500), `,"service_score":25,"match_reason":"no_match"`)
			ids = append(ids, worker("POST", "/v1/sessions", body, 201)["session_id"])
		}
		archived := func(token string) int {
			return len(call("GET", base+"?archived=true", token, "", 200)["items"].([]map[string]any))
		}
		if archived(clerk) != 3 || archived(owner) != 0 {
			t.Fatal("wrong archive scope or duration")
		}
		for _, row := range call("GET", base, clerk, "", 200)["items"].([]map[string]any) {
			if row["session_id"] == ids[0] {
				t.Fatal("archived card visible in active list")
			}
		}
		path := base + "/dismiss-batch"
		payload := func(a, b any, rev int) string {
			return fmt.Sprintf(`{"sessions":[{"session_id":%v,"session_revision":0},{"session_id":%v,"session_revision":%d}]}`, a, b, rev)
		}
		call("POST", path, clerk, payload(ids[0], ids[0], 0), 400)
		call("POST", path, owner, payload(ids[0], ids[1], 0), 409)
		call("POST", path, clerk, payload(ids[0], ids[1], 1), 409)
		call("POST", path, clerk, payload(ids[0], ids[3], 0), 409)
		if archived(clerk) != 3 {
			t.Fatal("partial batch dismissal")
		}
		call("POST", fmt.Sprintf("%s/%v/restore?session_revision=0", base, ids[2]), clerk, "", 204)
		call("POST", path, clerk, payload(ids[0], ids[1], 0), 204)
		if archived(clerk) != 0 {
			t.Fatal("archive not cleared")
		}
		call("POST", path, clerk, payload(ids[0], ids[1], 0), 409)
		call("POST", fmt.Sprintf("%s/%v/dismiss?session_revision=1", base, ids[2]), clerk, "", 204)
		call("POST", fmt.Sprintf("%s/%v/dismiss", base, ids[3]), clerk, "", 204)
	})
	t.Run("strong pending returns", func(t *testing.T) {
		strong := fmt.Sprintf(`,"suggested_customer_id":%v,"match_reason":"strong"`, customer)
		add := func(start int, extra string) int64 {
			body := makeEvent(fmt.Sprintf("3e71f398-24ae-48a5-8931-%012d", -start), at(start), at(start+60), extra)
			id := worker("POST", "/v1/sessions", body, 201)["session_id"]
			if worker("POST", "/v1/sessions", body, 200)["session_id"] != id {
				t.Fatal("retry changed event ID")
			}
			return int64(id.(float64))
		}
		check := func(id, parent int64, rev int) {
			t.Helper()
			var ok bool
			err := db.QueryRow(t.Context(), `SELECT revision=$3 AND
				CASE WHEN $4::bigint=0 THEN status='pending'
				ELSE status='merged' AND merged_into_session_id=$4 END
				FROM service_sessions WHERE business_id=$1 AND id=$2`, business, id, rev, parent).Scan(&ok)
			if err != nil || !ok {
				t.Fatalf("session %d expected parent %d revision %d: %v", id, parent, rev, err)
			}
		}
		root := add(-18000, strong)
		second := add(-17820, strong)
		check(root, 0, 1)
		check(second, root, 0)
		third := add(-16860, strong)
		check(root, 0, 2)
		check(third, root, 0)
		var pushes int
		if err := db.QueryRow(t.Context(), `SELECT count(*) FROM push_outbox
			WHERE business_id=$1 AND session_id IN ($2,$3,$4)`, business, root, second, third).Scan(&pushes); err != nil || pushes != 1 {
			t.Fatalf("expected a single push, got %d: %v", pushes, err)
		}
		firstBoundary := add(-6000, strong)
		check(add(-5895, strong), firstBoundary, 0)
		check(add(-5791, strong), 0, 0)
		late := add(-15899, strong)
		blocker := add(-15800, `,"match_reason":"no_match"`)
		after := add(-15700, strong)
		weak := add(-15520, fmt.Sprintf(`,"suggested_customer_id":%v`, customer))
		different := add(-15340, fmt.Sprintf(`,"suggested_customer_id":%d,"match_reason":"strong"`, matchedGuest))
		other := add(-15160, strong)
		// Simulate two pending cards left by an earlier API version.
		old := add(-9000, strong)
		backfill := add(-8820, fmt.Sprintf(`,"suggested_customer_id":%v`, customer))
		tx, err := db.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(t.Context())
		if _, err = tx.Exec(t.Context(), `UPDATE service_sessions SET match_reason='strong' WHERE business_id=$1 AND id=$2`, business, backfill); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			if err := vision.ReconcilePending(t.Context(), db); err != nil {
				t.Fatal(err)
			}
		}
		check(old, 0, 1)
		check(backfill, old, 0)
		check(root, 0, 2)
		for _, id := range []int64{late, blocker, after, weak, different, other} {
			check(id, 0, 0)
		}
	})
	diagnosticID := worker("POST", "/v1/sessions", diagnostic, 201)["session_id"]
	worker("POST", "/v1/sessions", diagnostic, 200)
	worker("POST", "/v1/sessions", strings.Replace(diagnostic, "match_unavailable", "no_match", 1), 409)
	if call("GET", livePath, clerk, "", 200)["unmatched"].(float64) < 1 || call("GET", livePath, owner, "", 200)["unmatched"] != float64(0) {
		t.Fatal("unmatched reminders must go only to the assigned member")
	}
	var tokenCount int
	var recipient string
	if err := db.QueryRow(t.Context(), `SELECT count(*), COALESCE(min(token),'') FROM push_outbox
        WHERE business_id=$1 AND session_id=$2`, business, int64(diagnosticID.(float64))).Scan(&tokenCount, &recipient); err != nil ||
		tokenCount != 1 || recipient != "ExpoPushToken[test-assigned]" {
		t.Fatalf("unexpected session push recipients: %d %v", tokenCount, err)
	}
	req := httptest.NewRequest("GET", prefix+"/service-sessions", nil)
	req.Header.Set("Authorization", "Bearer "+clerk)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var pending []map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &pending) != nil {
		t.Fatalf("invalid pending response: %d %s", rec.Code, rec.Body.String())
	}
	found := false
	for _, item := range pending {
		if item["session_id"] == diagnosticID {
			found = item["match_reason"] == "match_unavailable"
		}
	}
	if !found {
		t.Fatal("match reason missing from assigned member's pending list")
	}
	// A longer break leaves the first interval pending until a verified return holds it.
	clock := time.Now().UTC()
	firstBreak := "c2d14fb0-0826-4ef2-a4fb-7eee072e0336"
	secondBreak := "95348f6f-f716-4c15-8e37-dde3c5551d85"
	timestamp := func(delta time.Duration) string { return clock.Add(delta).Format(time.RFC3339Nano) }
	firstBreakID := worker("POST", "/v1/sessions", makeEvent(firstBreak, timestamp(-150*time.Second), timestamp(-110*time.Second), ""), 201)["session_id"]
	holdPath := "/v1/sessions/" + firstBreak + "/hold-return"
	holdBody := fmt.Sprintf(`{"assignment_id":%q,"returning_event_id":%q,"started_at":%q}`, assignment["assignment_id"], secondBreak, timestamp(-26*time.Second))
	worker("POST", holdPath, holdBody, 200)
	worker("POST", holdPath, holdBody, 200)
	call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, firstBreakID), clerk, guestBody, 409)
	breakReturnBody := makeEvent(secondBreak, timestamp(-26*time.Second), timestamp(-time.Second), fmt.Sprintf(`,"previous_event_id":%q`, firstBreak))
	secondBreakID := worker("POST", "/v1/sessions", breakReturnBody, 201)["session_id"]
	if worker("POST", "/v1/sessions", breakReturnBody, 200)["session_id"] != secondBreakID {
		t.Fatal("duplicate delivery changed the event ID mapping")
	}
	var combinedEnd time.Time
	var revision int
	if err := db.QueryRow(t.Context(), `SELECT p.ended_at,p.revision FROM service_sessions p JOIN service_sessions c
        ON c.business_id=p.business_id AND c.merged_into_session_id=p.id
        WHERE p.business_id=$1 AND p.id=$2 AND c.id=$3 AND p.status='pending' AND c.status='merged'
            AND c.reviewed_by_membership_id IS NULL`, business, int64(firstBreakID.(float64)), int64(secondBreakID.(float64))).
		Scan(&combinedEnd, &revision); err != nil || revision != 1 || combinedEnd.Sub(clock.Add(-time.Second)).Abs() > time.Microsecond {
		t.Fatalf("return did not merge automatically: %v, revision %d, %v", combinedEnd, revision, err)
	}
	firstBreakPath := fmt.Sprintf("%s/service-sessions/%v", prefix, firstBreakID)
	call("POST", firstBreakPath+"/confirm", clerk, guestBody, 409)
	call("POST", firstBreakPath+"/dismiss", clerk, "", 409)
	call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, secondBreakID), clerk, guestBody, 409)
	worker("POST", fmt.Sprintf("/v1/sessions/%v/samples", secondBreakID),
		fmt.Sprintf(`{"event_id":%q,"assignment_id":%q,"model_version":"sface-2021dec-yunet-2023mar-v1","embeddings":%s}`,
			secondBreak, assignment["assignment_id"], rawSamples), 200)
	mergedGuest := fmt.Sprintf(`{"create_guest":true,"service_ids":[%v],"session_revision":1}`, service)
	if call("POST", firstBreakPath+"/confirm", clerk, mergedGuest, 201)["face_saved"] != true {
		t.Fatal("merged session did not receive its final interval samples")
	}
	call("POST", firstBreakPath+"/confirm", clerk, mergedGuest, 409)
	worker("POST", holdPath, holdBody, 409)
	ownInvitePath := prefix + "/employees/me/face-enrollment-request"
	call("POST", fmt.Sprintf("%s/employees/%d/face-enrollment-request", prefix, membership), owner, "", 409)
	if call("GET", ownInvitePath, clerk, "", 200)["requested"] != false {
		t.Fatal("retired invitation still appeared")
	}
	employeePath := prefix + "/employees/me/face-enrollments"
	call("POST", employeePath, clerk, "", 409)
	call("DELETE", fmt.Sprintf("%s/employees/%d/face-enrollments", prefix, membership), owner, "", 405)
	statusPath := prefix + "/employees/me/face-status"
	if call("GET", statusPath, clerk, "", 200)["status"] != "missing" {
		t.Fatal("new employee should need a face scan")
	}
	employeeVector := make([]float64, 128)
	employeeVector[120] = 1
	// An employee may already have been saved as a customer before enrollment.
	namedEvent := "7cfacc04-3cf0-4364-87e4-d992b5a5c003"
	namedSession := worker("POST", "/v1/sessions", makeEvent(namedEvent, t1, t2, ""), 201)["session_id"]
	namedInput := fmt.Sprintf(`{"new_customer":{"name":"Test Customer"},"service_ids":[%v]}`, service)
	staffSamples, _ := json.Marshal([][]float64{employeeVector, employeeVector, employeeVector})
	startScan := func(token, revision string) <-chan *httptest.ResponseRecorder {
		t.Helper()
		var form bytes.Buffer
		writer := multipart.NewWriter(&form)
		if err := writer.WriteField("revision", revision); err != nil {
			t.Fatal(err)
		}
		for i := range 5 {
			frame, err := writer.CreateFormFile("frame", fmt.Sprintf("%d.jpg", i))
			if err != nil {
				t.Fatal(err)
			}
			if err := jpeg.Encode(frame, image.NewGray(image.Rect(0, 0, 96+i, 96)), nil); err != nil {
				t.Fatal(err)
			}
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest("POST", prefix+"/employees/me/face-scan", &form)
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("Authorization", "Bearer "+token)
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			done <- rec
		}()
		return done
	}
	takeScan := func() string {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			job := worker("GET", "/v1/phone-scans", "", 200)
			if id, ok := job["id"].(string); ok {
				return id
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("vision socket received no phone scan")
		return ""
	}
	postScan := func(id, result string) {
		worker("POST", "/v1/phone-scans/"+id, result, 200)
	}
	namedSamples := strings.Replace(strings.Replace(sampleBody, sampleEvent, namedEvent, 1), string(rawSamples), string(staffSamples), 1)
	worker("POST", fmt.Sprintf("/v1/sessions/%v/samples", namedSession), namedSamples, 200)
	if call("POST", fmt.Sprintf("%s/service-sessions/%v/confirm", prefix, namedSession), clerk, namedInput, 201)["face_saved"] != true {
		t.Fatal("new named customer lost session samples")
	}
	staffVector, _ := json.Marshal(employeeVector)
	staffMatch := strings.Replace(matchBody, string(rawFace), string(staffVector), 1)
	if worker("POST", "/v1/match", staffMatch, 200)["suggested_customer_id"] == nil {
		t.Fatal("named customer was not recognized on return")
	}
	validScan := fmt.Sprintf(`{"model_version":"sface-2021dec-yunet-2023mar-v1","embeddings":%s}`, staffSamples)
	ownerScan := startScan(owner, "0")
	postScan(takeScan(), validScan)
	if rec := <-ownerScan; rec.Code != 200 {
		t.Fatalf("unassigned owner scan: %d %s", rec.Code, rec.Body)
	}
	call("DELETE", employeePath, owner, "", 204)
	clerkScan := startScan(clerk, "0")
	postScan(takeScan(), validScan)
	if rec := <-clerkScan; rec.Code != 200 {
		t.Fatalf("employee scan: %d %s", rec.Code, rec.Body)
	}
	if call("GET", statusPath, clerk, "", 200)["status"] != "ready" {
		t.Fatal("valid scan did not mark employee ready")
	}
	failedRenewal := startScan(clerk, "1")
	postScan(takeScan(), `{"error_code":"low_quality"}`)
	if rec := <-failedRenewal; rec.Code != 400 {
		t.Fatalf("low quality renewal: %d", rec.Code)
	}
	if call("GET", statusPath, clerk, "", 200)["status"] != "ready" {
		t.Fatal("failed renewal invalidated the old profile")
	}
	if staff := worker("POST", "/v1/match?employee_only=1", staffMatch, 200); len(staff) != 1 || staff["employee_match"] != true {
		t.Fatal("preview should identify staff without looking up customers")
	}
	result := worker("POST", "/v1/match", staffMatch, 200)
	if result["employee_match"] != true || result["suggested_customer_id"] != nil || len(result["candidates"].([]any)) != 0 {
		t.Fatal("employee should override an existing customer profile")
	}
	oblique := make([]float64, 128)
	oblique[120], oblique[121] = .5, .8660254
	angledVector, _ := json.Marshal(oblique)
	if worker("POST", "/v1/match", strings.Replace(staffMatch, string(staffVector), string(angledVector), 1), 200)["employee_match"] != true {
		t.Fatal("multiple compatible employee samples should support an angled view")
	}
	pendingRenewal := startScan(clerk, "1")
	renewalID := takeScan()
	call("DELETE", employeePath, clerk, "", 204)
	postScan(renewalID, validScan)
	if rec := <-pendingRenewal; rec.Code != 409 {
		t.Fatalf("late scan after delete: %d", rec.Code)
	}
	if call("GET", statusPath, clerk, "", 200)["status"] != "missing" {
		t.Fatal("late scan restored a deleted profile")
	}
	if worker("POST", "/v1/match", staffMatch, 200)["employee_match"] != false {
		t.Fatal("revoked employee match should disappear")
	}
	call("DELETE", fmt.Sprintf("%s/employees/%d", prefix, membership), owner, "", 204)
	worker("POST", "/v1/sessions", event, 200)
	worker("POST", "/v1/sessions", strings.Replace(event, "880f8d2d-7f99-4e50-8b89-19f3597bb75a", "775742a2-7aa3-4137-b890-91d74e73837b", 1), 409)
	if len(worker("GET", "/v1/work", "", 200)["cameras"].([]any)) != 0 {
		t.Fatal("removed employee left a camera")
	}
}
