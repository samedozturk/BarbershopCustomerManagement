package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"time"
)

type resendStatusError int

func (err resendStatusError) Error() string {
	return fmt.Sprintf("resend returned HTTP %d", err)
}

func NewResendSender(apiKey, from string) (func(context.Context, string, string) error, error) {
	if apiKey == "" && from == "" {
		return nil, nil
	}
	if _, err := mail.ParseAddress(from); apiKey == "" || err != nil {
		return nil, errors.New("RESEND_API_KEY ve geçerli RESEND_FROM birlikte tanımlanmalı")
	}
	client := &http.Client{
		Timeout: 5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return (&resendSender{client: client, apiKey: apiKey, from: from}).send, nil
}

type resendSender struct {
	client *http.Client
	apiKey string
	from   string
}

func (s *resendSender) send(ctx context.Context, email, code string) error {
	body, err := json.Marshal(struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		Subject string   `json:"subject"`
		Text    string   `json:"text"`
	}{
		From:    s.from,
		To:      []string{email},
		Subject: "Berber Müşteri Takibi parola sıfırlama kodu",
		Text:    "Parola sıfırlama kodunuz:\n\n" + code + "\n\nKod 15 dakika geçerlidir ve bir kez kullanılabilir. Kodu kimseyle paylaşmayın. Bu isteği siz yapmadıysanız e-postayı yok sayabilirsiniz.",
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resendStatusError(resp.StatusCode)
	}
	return nil
}
