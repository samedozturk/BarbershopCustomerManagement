package auth

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestResendSender(t *testing.T) {
	sender := resendSender{apiKey: "test-key", from: "accounts@example.test"}
	sender.client = &http.Client{Transport: testTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != http.MethodPost || req.URL.String() != "https://api.resend.com/emails" ||
			req.Header.Get("Authorization") != "Bearer test-key" || req.Header.Get("Content-Type") != "application/json" {
			t.Error("incorrect Resend request metadata")
		}
		var body struct {
			From string
			To   []string
			Text string
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil ||
			body.From != sender.from || len(body.To) != 1 || body.To[0] != "customer@example.test" ||
			!strings.Contains(body.Text, "test-code") {
			t.Error("incorrect Resend message")
		}
		return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader("provider detail"))}, nil
	})}
	var status resendStatusError
	if err := sender.send(t.Context(), "customer@example.test", "test-code"); !errors.As(err, &status) || status != 429 {
		t.Fatal("provider failure did not return its status")
	}
}
