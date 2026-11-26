// Package receiptmail tells a member by mail that a donation receipt is
// ready (S5-ii): a worker sends the rows PENDING of receipt_mails over
// POST <VOS_CORE_URL>/api/v1/module/mail (mail-message.v1, sdk/mail.md)
// with the module's client ID and secret as Basic auth, like package
// notify. The module names the member by pseudonym only; the address is
// known to the core alone.
//
// The log gets counts and status codes only: no pseudonym, no receipt
// and no key.
package receiptmail

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// CallTimeout bounds one call.
const CallTimeout = 5 * time.Second

// Mail is one mail to a member.
type Mail struct {
	// Member is the pseudonym.
	Member  string
	Kind    string
	Key     string
	Subject map[string]string
	Text    map[string]string
}

// Config wires a Sender.
type Config struct {
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits.
	Client *http.Client
}

// Sender sends mails.
type Sender struct {
	cfg Config
}

// New returns a sender, or nil without core address, client ID or secret:
// sending is off then.
func New(cfg Config) *Sender {
	if cfg.CoreURL == "" || cfg.ClientID == "" || cfg.ClientSecret == "" || cfg.Client == nil {
		return nil
	}
	return &Sender{cfg: cfg}
}

// Send posts m and returns the status of the core and, for a 2xx, the id
// of the message; err is set when there was no answer.
func (s *Sender) Send(ctx context.Context, m Mail) (int, string, error) {
	type to struct {
		Member string `json:"member"`
	}
	body, err := json.Marshal(struct {
		To      to                `json:"to"`
		Subject map[string]string `json:"subject"`
		Text    map[string]string `json:"text"`
		Key     string            `json:"key"`
		Kind    string            `json:"kind"`
	}{to{m.Member}, m.Subject, m.Text, m.Key, m.Kind})
	if err != nil {
		return 0, "", fmt.Errorf("receiptmail: encode: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.CoreURL+"/api/v1/module/mail", bytes.NewReader(body))
	if err != nil {
		return 0, "", fmt.Errorf("receiptmail: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(url.QueryEscape(s.cfg.ClientID), url.QueryEscape(s.cfg.ClientSecret))
	resp, err := s.cfg.Client.Do(req)
	if err != nil {
		// The error holds the URL of the core only.
		return 0, "", fmt.Errorf("receiptmail: send: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var answer struct {
		ID string `json:"id"`
	}
	if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
		_ = json.Unmarshal(raw, &answer)
	}
	return resp.StatusCode, answer.ID, nil
}
