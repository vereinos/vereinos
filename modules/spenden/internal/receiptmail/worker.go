package receiptmail

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

const (
	// Every is the tick of the worker.
	Every = time.Minute
	// Batch bounds the mails of one tick.
	Batch = 50
	// MaxAttempts is how often a mail is tried before it fails as
	// unavailable.
	MaxAttempts = 10
	// Kind is the kind of mail of provides.mail.
	Kind = "spenden.receipt-ready"
	// lookupLimit bounds the check of the register for one mail.
	lookupLimit = 10 * time.Second
)

// Backoff is the wait after the first, second, third and every later
// failed try.
var Backoff = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

// messageID is the form of the id the core answers (a UUID).
var messageID = regexp.MustCompile(`^[0-9A-Za-z-]{1,64}$`)

// Key is the idempotency key of the mail of the receipt id: the core
// keeps it 90 days and answers a repetition with the same id. It holds no
// personal data.
func Key(receiptID string) string { return "receipt-ready/" + receiptID }

// Store is what the worker needs of the database (*store.Store).
type Store interface {
	PendingMails(ctx context.Context, limit int) ([]store.PendingMail, error)
	MailQueued(ctx context.Context, id, messageID string) error
	MailDone(ctx context.Context, id, state, code string) error
	MailRetry(ctx context.Context, id string, attempts int, wait time.Duration) error
}

// Directory tells whether a member has an account, from a fresh register
// (*coredir.Client).
type Directory interface {
	AccountOf(ctx context.Context, member string) (bool, error)
}

// Mailer sends a mail and returns the status and message id of the core
// (*Sender).
type Mailer interface {
	Send(ctx context.Context, m Mail) (int, string, error)
}

// Worker sends the pending mails.
type Worker struct {
	Store     Store
	Directory Directory
	Mailer    Mailer
	// ModuleURL is VOS_MODULE_URL without trailing slash.
	ModuleURL string
	Log       *slog.Logger

	// accepted, if set, runs after the core took a mail and before it is
	// recorded; false stops the tick there, as a crash would (tests).
	accepted func() bool
}

// Counts is what one tick did.
type Counts struct {
	Queued, Skipped, Failed, Retried int
}

// Loop runs Run at once and at every tick until ctx ends. A panic in a
// tick is logged and the next tick runs, so a bug here never takes the
// module down.
func (w *Worker) Loop(ctx context.Context, tick <-chan time.Time) {
	for {
		w.safeRun(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

func (w *Worker) safeRun(ctx context.Context) {
	defer func() {
		if r := recover(); r != nil {
			w.Log.Error("spenden: receipt mail tick panicked", "stack", string(debug.Stack()))
		}
	}()
	w.Run(ctx)
}

// Run is one tick: at most Batch pending mails that are due. A failure of
// the core (register or mail) backs off the mail at hand and ends the
// tick; the rest wait for the next one.
func (w *Worker) Run(ctx context.Context) Counts {
	var c Counts
	list, err := w.Store.PendingMails(ctx, Batch)
	if err != nil {
		if ctx.Err() == nil {
			w.Log.Error("spenden: reading pending receipt mails failed", "err", err)
		}
		return c
	}
	for _, p := range list {
		if ctx.Err() != nil {
			break
		}
		if !w.one(ctx, p, &c) {
			break
		}
	}
	if c != (Counts{}) {
		w.Log.Info("spenden: receipt mails", "queued", c.Queued, "skipped", c.Skipped, "failed", c.Failed, "retried", c.Retried)
	}
	return c
}

// one handles the mail p and reports whether the tick goes on.
func (w *Worker) one(ctx context.Context, p store.PendingMail, c *Counts) bool {
	if p.ReceiptState != store.ReceiptIssued {
		return w.done(ctx, p, store.MailSkipped, store.MailRevoked, c)
	}
	if p.Member == "" {
		return w.done(ctx, p, store.MailSkipped, store.MailNoAccount, c)
	}
	lookup, cancel := context.WithTimeout(ctx, lookupLimit)
	has, err := w.Directory.AccountOf(lookup, p.Member)
	cancel()
	if ctx.Err() != nil {
		return false // shutting down: no try, nothing to log
	}
	if err != nil {
		w.Log.Warn("spenden: receipt mail waits, the register of the core is unavailable")
		w.retry(ctx, p, c)
		return false
	}
	if !has {
		return w.done(ctx, p, store.MailSkipped, store.MailNoAccount, c)
	}
	status, id, err := w.Mailer.Send(ctx, Mail{Member: p.Member, Kind: Kind, Key: Key(p.ReceiptID), Subject: Subject(), Text: Text(w.ModuleURL)})
	switch {
	case err != nil && ctx.Err() != nil:
		return false // shutting down: the same key goes out on the next start
	case err != nil:
		w.Log.Warn("spenden: receipt mail not taken", "err", "network")
		w.retry(ctx, p, c)
		return false
	case status >= 200 && status <= 299 && messageID.MatchString(id):
		if w.accepted != nil && !w.accepted() {
			return false
		}
		if err := w.Store.MailQueued(ctx, p.ReceiptID, id); err != nil {
			w.Log.Error("spenden: recording a receipt mail failed", "err", err)
			return false
		}
		c.Queued++
		return true
	case status == http.StatusTooManyRequests || status >= 500 || status < 400:
		w.Log.Warn("spenden: receipt mail not taken", "status", status)
		w.retry(ctx, p, c)
		return false
	}
	w.Log.Warn("spenden: receipt mail refused", "status", status)
	return w.done(ctx, p, store.MailFailed, refusal(status), c)
}

// refusal is the code of a final 4xx of the core.
func refusal(status int) string {
	switch status {
	case http.StatusUnauthorized:
		return "unauthorized"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not_found"
	}
	return "invalid"
}

func (w *Worker) done(ctx context.Context, p store.PendingMail, state, code string, c *Counts) bool {
	if err := w.Store.MailDone(ctx, p.ReceiptID, state, code); err != nil {
		w.Log.Error("spenden: recording a receipt mail failed", "err", err)
		return false
	}
	if state == store.MailFailed {
		c.Failed++
	} else {
		c.Skipped++
	}
	return true
}

// retry counts a failed try of p: the next after Backoff, or FAILED
// unavailable after MaxAttempts.
func (w *Worker) retry(ctx context.Context, p store.PendingMail, c *Counts) {
	attempts := p.Attempts + 1
	if attempts >= MaxAttempts {
		w.done(ctx, p, store.MailFailed, store.MailUnavailable, c)
		return
	}
	if err := w.Store.MailRetry(ctx, p.ReceiptID, attempts, Backoff[min(attempts, len(Backoff))-1]); err != nil {
		w.Log.Error("spenden: recording a receipt mail failed", "err", err)
		return
	}
	c.Retried++
}
