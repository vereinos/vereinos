// Package notify sends a notification to the core
// (POST <VOS_CORE_URL>/api/v1/module/notifications, notification.v1 in
// sdk/notifications.md) with the module's client ID and secret as Basic
// auth. It is a copy of the notify package of the module Spenden
// (modules import no other module): it sends one notification at once and
// returns the status: the caller remembers the key only after the core took it, and
// tries again on its next run otherwise. The key is fixed by the caller,
// so a repetition within 7 days creates nothing new at the core.
//
// Nothing here logs; errors name neither recipient, title nor key.
package notify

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

// Text is a text per language.
type Text map[string]string

// Notification is one notice for every account with a role.
type Notification struct {
	Role       string
	Kind       string
	Importance string
	Title      Text
	Text       Text
	// URL leads to a page of the module (its public address); "" sends
	// none.
	URL string
	Key string
}

// Config wires a Sender.
type Config struct {
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits.
	Client *http.Client
}

// Sender sends notifications.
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

// Send posts n and returns the status of the core; err is set when there
// was no answer.
func (s *Sender) Send(ctx context.Context, n Notification) (int, error) {
	type to struct {
		Role string `json:"role"`
	}
	body, err := json.Marshal(struct {
		To         to     `json:"to"`
		Kind       string `json:"kind"`
		Importance string `json:"importance"`
		Title      Text   `json:"title"`
		Text       Text   `json:"text,omitempty"`
		URL        string `json:"url,omitempty"`
		Key        string `json:"key"`
	}{to{n.Role}, n.Kind, n.Importance, n.Title, n.Text, n.URL, n.Key})
	if err != nil {
		return 0, fmt.Errorf("notify: encode: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.CoreURL+"/api/v1/module/notifications", bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("notify: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.SetBasicAuth(url.QueryEscape(s.cfg.ClientID), url.QueryEscape(s.cfg.ClientSecret))
	resp, err := s.cfg.Client.Do(req)
	if err != nil {
		// The error holds the URL of the core only.
		return 0, fmt.Errorf("notify: send: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	return resp.StatusCode, nil
}
