// Package tasknotify tells keepers who switched it on that tasks are due
// today: one notification of the core (notification.v1, POST
// <VOS_CORE_URL>/api/v1/module/notifications, as
// modules/chat/internal/notify) per apiary and day, with the client ID
// and secret of the module as Basic auth.
//
// A run sends synchronously: the key tasks-<apiary>-<day> makes a repeat
// safe, and the tasks are marked notified only after the core accepted.
// Whatever fails is tried again at the next run. 401 and 403 end the run:
// the client may not be registered again after the update of the
// manifest.
//
// Logs name neither subject, apiary nor its name, only status codes and
// counts.
package tasknotify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Kind is the kind of notification in provides.notifications.
const Kind = "task.due"

// Defaults.
const (
	CallTimeout = 5 * time.Second
	// DefaultFromHour is the hour of the club's day from which a run
	// sends: nobody wants a notification at midnight.
	DefaultFromHour = 7
	// maxName bounds the name of the apiary in the text (300 per
	// language).
	maxName = 200
)

// Store is what a run needs of the store.
type Store interface {
	DueTaskNotices(ctx context.Context, day string) ([]store.TaskNotice, error)
	MarkTasksNotified(ctx context.Context, ids []string, day string) error
	Location() *time.Location
}

// Options of a Notifier; zero values take the defaults.
type Options struct {
	CoreURL      string
	ClientID     string
	ClientSecret string
	// ModuleURL is the public address of the module; the notification
	// leads to its start ("Heute"). Empty: no link.
	ModuleURL string
	Client    *http.Client // nil: a client without own time limit (each call has CallTimeout)
	Now       func() time.Time
	FromHour  *int
	Logger    *slog.Logger
}

// Notifier sends the notifications of due tasks. A nil *Notifier sends
// nothing.
type Notifier struct {
	st   Store
	opts Options
	from int
}

// New returns a notifier, nil without core address, client ID or secret.
func New(st Store, opts Options) *Notifier {
	if opts.CoreURL == "" || opts.ClientID == "" || opts.ClientSecret == "" {
		return nil
	}
	if opts.Client == nil {
		opts.Client = &http.Client{}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	from := DefaultFromHour
	if opts.FromHour != nil {
		from = *opts.FromHour
	}
	return &Notifier{st: st, opts: opts, from: from}
}

// Run calls RunOnce at once and at every tick until ctx ends.
func (n *Notifier) Run(ctx context.Context, tick <-chan time.Time) {
	if n == nil {
		return
	}
	for {
		if sent, err := n.RunOnce(ctx); err != nil && ctx.Err() == nil {
			n.opts.Logger.Warn("imkerei: notifying due tasks failed", "err", err, "sent", sent)
		} else if sent > 0 {
			n.opts.Logger.Info("imkerei: due tasks notified", "count", sent)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

// RunOnce sends one notification per apiary with tasks due today that
// were not notified yet and returns how many the core accepted. Before
// FromHour it sends nothing.
func (n *Notifier) RunOnce(ctx context.Context) (int, error) {
	if n == nil {
		return 0, nil
	}
	now := n.opts.Now().In(n.st.Location())
	if now.Hour() < n.from {
		return 0, nil
	}
	day := now.Format(time.DateOnly)
	notices, err := n.st.DueTaskNotices(ctx, day)
	if err != nil {
		return 0, err
	}
	sent, failed := 0, 0
	for _, notice := range notices {
		status, err := n.send(ctx, notice, day)
		switch {
		case err != nil:
			// The error may hold the URL of the core; only that it failed counts.
			failed++
			if ctx.Err() != nil {
				return sent, ctx.Err()
			}
		case status == http.StatusUnauthorized || status == http.StatusForbidden:
			return sent, fmt.Errorf("the core refuses notifications (status %d); register the client again", status)
		case status < 200 || status > 299:
			failed++
			n.opts.Logger.Warn("imkerei: notification of due tasks refused", "status", status)
		default:
			if err := n.st.MarkTasksNotified(ctx, notice.TaskIDs, day); err != nil {
				return sent, err
			}
			sent++
		}
	}
	if failed > 0 {
		return sent, fmt.Errorf("%d notifications not sent, trying again at the next run", failed)
	}
	return sent, nil
}

type text map[string]string

// message builds title and text: the title is neutral, the text names
// the number of tasks and the apiary, never a person.
func message(count int, apiary string) (title, body text) {
	if r := []rune(apiary); len(r) > maxName {
		apiary = string(r[:maxName]) + "…"
	}
	title = text{"de": "Aufgaben in der Imkerei", "en": "Beekeeping tasks"}
	if count == 1 {
		body = text{"de": fmt.Sprintf("1 Aufgabe heute fällig am Stand „%s“", apiary), "en": fmt.Sprintf("1 task due today at apiary “%s”", apiary)}
	} else {
		body = text{"de": fmt.Sprintf("%d Aufgaben heute fällig am Stand „%s“", count, apiary),
			"en": fmt.Sprintf("%d tasks due today at apiary “%s”", count, apiary)}
	}
	return title, body
}

func (n *Notifier) send(ctx context.Context, notice store.TaskNotice, day string) (int, error) {
	title, body := message(len(notice.TaskIDs), notice.ApiaryName)
	type to struct {
		Subject string `json:"subject"`
	}
	payload := struct {
		To         to     `json:"to"`
		Kind       string `json:"kind"`
		Importance string `json:"importance"`
		Title      text   `json:"title"`
		Text       text   `json:"text"`
		URL        string `json:"url,omitempty"`
		Key        string `json:"key"`
	}{to{notice.OwnerSub}, Kind, "normal", title, body, "", "tasks-" + notice.ApiaryID + "-" + day}
	if n.opts.ModuleURL != "" {
		payload.URL = n.opts.ModuleURL + "/"
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return 0, fmt.Errorf("encode: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.opts.CoreURL+"/api/v1/module/notifications", bytes.NewReader(b))
	if err != nil {
		return 0, fmt.Errorf("request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// As at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(n.opts.ClientID), url.QueryEscape(n.opts.ClientSecret))
	resp, err := n.opts.Client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("call: %w", err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	return resp.StatusCode, nil
}
