package push

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sender timing and limits.
const (
	// SendInterval is how often Run looks for due pushes when nothing
	// wakes it.
	SendInterval = 30 * time.Second
	// sendBatch is how many pushes one round sends at most.
	sendBatch = 100
	// parallel is how many requests run at once.
	parallel = 4
	// requestTimeout bounds every push request.
	requestTimeout = 10 * time.Second
	// maxResponse is how much of an answer is read.
	maxResponse = 4 << 10
	// ttlSeconds is the TTL header: a push service keeps the message
	// for an offline device at most this long.
	ttlSeconds   = "86400"
	firstBackoff = time.Minute
	maxBackoff   = time.Hour
)

// NotificationsPath is where a push without a link leads.
const NotificationsPath = "/benachrichtigungen"

// publicTransport is the transport of the default client: only public
// addresses (publicDialer) and no proxy, as the check must see the real
// address.
func publicTransport() *http.Transport {
	return &http.Transport{
		DialContext:           publicDialer().DialContext,
		TLSHandshakeTimeout:   requestTimeout,
		ResponseHeaderTimeout: requestTimeout,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          parallel * 2,
		IdleConnTimeout:       90 * time.Second,
	}
}

// Enqueue queues the stored notification seq of accountID for every
// device of the account that consented to ConsentVersion, in tx (the one
// that stored it); Wake then starts sending. A notification of importance
// low is never pushed.
func (s *Service) Enqueue(ctx context.Context, tx *sql.Tx, accountID string, seq int64, importance string) error {
	if importance == "low" {
		return nil
	}
	ts := formatTime(s.now())
	_, err := tx.ExecContext(ctx, `INSERT INTO push_queue (notification_seq, subscription_id, attempts, next_at, created_at)
		SELECT ?, id, 0, ?, ? FROM push_subscriptions WHERE account_id = ? AND consent_version = ? ON CONFLICT DO NOTHING`,
		seq, ts, ts, accountID, ConsentVersion)
	if err != nil {
		return fmt.Errorf("push: enqueue: %w", err)
	}
	return nil
}

// Wake tells Run that pushes wait; it never blocks.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Run sends the due pushes at once, then whenever Wake is called and
// every SendInterval, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(SendInterval)
	defer t.Stop()
	for {
		_, full, err := s.sendRound(ctx)
		if err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "push: round failed", "err", err)
		}
		if full && err == nil && ctx.Err() == nil {
			// More may be due: a backlog beyond one batch goes on at
			// once, not one batch per SendInterval.
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
		}
	}
}

// job is one due push.
type job struct {
	queueID             int64
	attempts            int
	created             time.Time
	subscriptionID      string
	endpoint, lang      string
	p256dh, auth        []byte
	notificationID, url string
	importance          string
	title               map[string]string
	read, locked        bool
	// consent is the consent version of the device.
	consent int
}

// outcome is what became of a job; it is also the "result" of the logs.
type outcome string

const (
	sent    outcome = "sent"
	retry   outcome = "retry"
	gone    outcome = "gone"
	dropped outcome = "dropped"
	skipped outcome = "skipped"
	stopped outcome = "stopped"
)

// SendDue sends at most sendBatch due pushes, parallel at once. Read
// notifications, locked accounts, devices without the current consent and
// pushes older than QueueTTL go without a request. It returns how many
// pushes a push service accepted.
func (s *Service) SendDue(ctx context.Context) (int, error) {
	n, _, err := s.sendRound(ctx)
	return n, err
}

// sendRound is SendDue; full reports whether the batch was full.
func (s *Service) sendRound(ctx context.Context) (n int, full bool, err error) {
	jobs, err := s.due(ctx)
	if err != nil {
		return 0, false, err
	}
	var mu sync.Mutex
	counts := map[outcome]int{}
	var firstErr error
	sem := make(chan struct{}, parallel)
	var wg sync.WaitGroup
	for _, j := range jobs {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Go(func() {
			defer func() { <-sem }()
			o, err := s.process(ctx, j)
			mu.Lock()
			defer mu.Unlock()
			counts[o]++
			if err != nil && firstErr == nil && ctx.Err() == nil {
				firstErr = err
			}
		})
	}
	wg.Wait()
	if len(jobs) > 0 {
		s.log.InfoContext(ctx, "push: round", "sent", counts[sent], "retry", counts[retry], "gone", counts[gone],
			"dropped", counts[dropped], "skipped", counts[skipped])
	}
	return counts[sent], len(jobs) == sendBatch, firstErr
}

// due reads the due pushes, oldest first. A push whose notification
// belongs to another account than the device any more is not taken.
func (s *Service) due(ctx context.Context) ([]job, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT q.id, q.attempts, q.created_at, d.id, d.endpoint, d.lang, d.p256dh, d.auth,
			n.id, n.url, n.importance, n.title, n.read_at IS NOT NULL, a.disabled_at IS NOT NULL, d.consent_version
		FROM push_queue q
		JOIN push_subscriptions d ON d.id = q.subscription_id
		JOIN notifications n ON n.seq = q.notification_seq AND n.account_id = d.account_id
		JOIN accounts a ON a.id = d.account_id
		WHERE q.next_at <= ? ORDER BY q.next_at, q.id LIMIT ?`, formatTime(s.now()), sendBatch)
	if err != nil {
		return nil, fmt.Errorf("push: queue: %w", err)
	}
	defer rows.Close()
	var out []job
	for rows.Next() {
		var j job
		var created, title string
		if err := rows.Scan(&j.queueID, &j.attempts, &created, &j.subscriptionID, &j.endpoint, &j.lang, &j.p256dh, &j.auth,
			&j.notificationID, &j.url, &j.importance, &title, &j.read, &j.locked, &j.consent); err != nil {
			return nil, fmt.Errorf("push: queue: %w", err)
		}
		if j.created, err = parseTime(created); err != nil {
			return nil, fmt.Errorf("push: queue: %w", err)
		}
		if err := json.Unmarshal([]byte(title), &j.title); err != nil {
			return nil, fmt.Errorf("push: queue: title: %w", err)
		}
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("push: queue: %w", err)
	}
	return out, nil
}

// payload is all a push carries: never the text of the notification.
type payload struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

// pickTitle returns the title in lang (or its base language), else in
// German, English or the first language.
func pickTitle(title map[string]string, lang string) string {
	base, _, _ := strings.Cut(lang, "-")
	for _, l := range []string{lang, base, "de", "en"} {
		if t := title[l]; t != "" {
			return t
		}
	}
	keys := make([]string, 0, len(title))
	for k := range title {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if title[k] != "" {
			return title[k]
		}
	}
	return ""
}

// process sends one push and records the outcome.
func (s *Service) process(ctx context.Context, j job) (outcome, error) {
	now := s.now()
	if j.read || j.locked || j.consent != ConsentVersion || !now.Before(j.created.Add(QueueTTL)) {
		return skipped, s.done(ctx, j, false)
	}
	u, origin, ok := checkEndpoint(j.endpoint)
	if !ok {
		// Stored before the rules got stricter: the device goes.
		s.log.WarnContext(ctx, "push: delivery", "result", gone, "reason", "endpoint")
		return gone, s.removeDevice(ctx, j)
	}
	host := u.Hostname()
	url := j.url
	if url == "" {
		url = NotificationsPath
	}
	plain, err := json.Marshal(payload{Title: pickTitle(j.title, j.lang), URL: url, Tag: j.notificationID})
	if err != nil {
		return dropped, s.done(ctx, j, false)
	}
	body, err := encrypt(plain, j.p256dh, j.auth)
	if err != nil {
		s.log.WarnContext(ctx, "push: delivery", "result", dropped, "reason", "encrypt", "host", host)
		return dropped, s.done(ctx, j, false)
	}
	authz, err := s.authorization(origin)
	if err != nil {
		// Backoff as for any failure, so the push is not due again at once.
		return retry, errors.Join(err, s.retryLater(ctx, j, 0))
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, j.endpoint, bytes.NewReader(body))
	if err != nil {
		return dropped, s.done(ctx, j, false)
	}
	req.Header.Set("Authorization", authz)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", ttlSeconds)
	urgency := "normal"
	if j.importance == "high" {
		urgency = "high"
	}
	req.Header.Set("Urgency", urgency)
	res, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			// Shutting down is no failed attempt.
			return stopped, nil
		}
		// The error names the endpoint: it is never logged.
		s.log.WarnContext(ctx, "push: delivery", "result", retry, "reason", "network", "host", host)
		return retry, s.retryLater(ctx, j, 0)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxResponse))
	res.Body.Close()
	switch code := res.StatusCode; {
	case code >= 200 && code < 300:
		s.log.DebugContext(ctx, "push: delivery", "result", sent, "status", code, "host", host)
		return sent, s.done(ctx, j, true)
	case code == http.StatusNotFound || code == http.StatusGone:
		s.log.InfoContext(ctx, "push: delivery", "result", gone, "status", code, "host", host)
		return gone, s.removeDevice(ctx, j)
	case code == http.StatusTooManyRequests || code >= 500:
		s.log.WarnContext(ctx, "push: delivery", "result", retry, "status", code, "host", host)
		return retry, s.retryLater(ctx, j, retryAfter(res.Header.Get("Retry-After"), now))
	default:
		s.log.WarnContext(ctx, "push: delivery", "result", dropped, "status", code, "host", host)
		return dropped, s.done(ctx, j, false)
	}
}

// done deletes the push from the queue; success also records
// last_success_at of the device.
func (s *Service) done(ctx context.Context, j job, success bool) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_queue WHERE id = ?`, j.queueID); err != nil {
		return fmt.Errorf("push: queue: %w", err)
	}
	if success {
		if _, err := s.db.ExecContext(ctx, `UPDATE push_subscriptions SET last_success_at = ? WHERE id = ?`,
			formatTime(s.now()), j.subscriptionID); err != nil {
			return fmt.Errorf("push: queue: %w", err)
		}
	}
	return nil
}

// removeDevice deletes the device, and with it everything queued for it:
// the push service does not know it any more.
func (s *Service) removeDevice(ctx context.Context, j job) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE id = ?`, j.subscriptionID); err != nil {
		return fmt.Errorf("push: queue: %w", err)
	}
	return nil
}

// retryLater counts a failed attempt and schedules the next one: 1 minute,
// doubling up to 1 hour, or later if the push service asked for it. A push
// whose next attempt would be after QueueTTL is dropped now.
func (s *Service) retryLater(ctx context.Context, j job, after time.Duration) error {
	wait := min(firstBackoff<<min(j.attempts, 10), maxBackoff)
	wait = max(wait, after)
	next := s.now().Add(wait)
	if !next.Before(j.created.Add(QueueTTL)) {
		return s.done(ctx, j, false)
	}
	_, err := s.db.ExecContext(ctx, `UPDATE push_queue SET attempts = attempts + 1, next_at = ? WHERE id = ?`, formatTime(next), j.queueID)
	if err != nil {
		return fmt.Errorf("push: queue: %w", err)
	}
	return nil
}

// retryAfter reads a Retry-After header (seconds or an HTTP date); 0 for
// none or one that does not parse.
func retryAfter(v string, now time.Time) time.Duration {
	if v == "" {
		return 0
	}
	if n, err := strconv.Atoi(v); err == nil {
		if n < 0 {
			return 0
		}
		return min(time.Duration(n)*time.Second, QueueTTL)
	}
	t, err := http.ParseTime(v)
	if err != nil || !t.After(now) {
		return 0
	}
	return min(t.Sub(now), QueueTTL)
}
