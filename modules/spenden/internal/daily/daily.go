// Package daily is the daily run of the module: at the start and every
// Every after it checks the notices of the tax office and notifies the
// role settings.notify_role once per state and last valid day, deletes
// receipts (with their items, prints and number floors), simplified
// proofs, donations and donors
// past their period, the imports no donation names any longer and the
// entries of the feed for the cash book past theirs, and purges the
// audit log. The log gets counts and
// status codes only.
package daily

import (
	"context"
	"log/slog"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/notify"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// Every is how often the run repeats.
const Every = 24 * time.Hour

// Kind is the kind of notification of provides.notifications.
const Kind = "spenden.exemption"

// Store is what the run needs of the database (*store.Store).
type Store interface {
	ExemptionStatus(ctx context.Context) (exemption.Result, error)
	Settings(ctx context.Context) (store.Settings, error)
	NoticeKey(ctx context.Context) (string, error)
	SetNoticeKey(ctx context.Context, key string) error
	PurgeAudit(ctx context.Context) (int, error)
	PurgeReceipts(ctx context.Context) (receipts, floors int, err error)
	PurgeSimpleProofs(ctx context.Context) (int, error)
	PurgeDonations(ctx context.Context) (donations, donors int, err error)
	PurgeImports(ctx context.Context) (int, error)
	PurgeLedger(ctx context.Context) (int, error)
}

// Notifier sends a notification and returns the status of the core
// (*notify.Sender).
type Notifier interface {
	Send(ctx context.Context, n notify.Notification) (int, error)
}

// Loop runs Run at once and at every tick until ctx ends.
func Loop(ctx context.Context, st Store, n Notifier, log *slog.Logger, tick <-chan time.Time) {
	for {
		Run(ctx, st, n, log)
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

// Run is one daily run. n nil sends nothing (sign-in not configured).
func Run(ctx context.Context, st Store, n Notifier, log *slog.Logger) {
	if err := checkExemption(ctx, st, n, log); err != nil && ctx.Err() == nil {
		log.Error("spenden: checking the exemption notices failed", "err", err)
	}
	// Receipts and proofs first: they name the donations.
	receipts, floors, err := st.PurgeReceipts(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("spenden: purging receipts failed", "err", err)
	case receipts > 0 || floors > 0:
		log.Info("spenden: receipts purged", "receipts", receipts, "number_floors", floors)
	}
	proofs, err := st.PurgeSimpleProofs(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("spenden: purging simplified proofs failed", "err", err)
	case proofs > 0:
		log.Info("spenden: simplified proofs purged", "simple_proofs", proofs)
	}
	donations, donors, err := st.PurgeDonations(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("spenden: purging donations failed", "err", err)
	case donations > 0 || donors > 0:
		log.Info("spenden: donations purged", "donations", donations, "donors", donors)
	}
	imports, err := st.PurgeImports(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("spenden: purging imports failed", "err", err)
	case imports > 0:
		log.Info("spenden: imports purged", "imports", imports)
	}
	// The feed for the cash book counts its own period and gets no
	// revision for donations purged above.
	entries, err := st.PurgeLedger(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("spenden: purging the ledger feed failed", "err", err)
	case entries > 0:
		log.Info("spenden: ledger feed purged", "entries", entries)
	}
	purged, err := st.PurgeAudit(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("spenden: purging the audit log failed", "err", err)
	case purged > 0:
		log.Info("spenden: audit log purged", "rows", purged)
	}
}

// NoticeKey is the key of the notification for r: the same state and
// last valid day give the same key, so the module and the core send it
// once. It holds no personal data.
func NoticeKey(r exemption.Result) string {
	return "spenden-exemption-" + r.State + "-" + r.ValidUntil.Format(time.DateOnly)
}

func checkExemption(ctx context.Context, st Store, n Notifier, log *slog.Logger) error {
	r, err := st.ExemptionStatus(ctx)
	if err != nil {
		return err
	}
	if r.State != exemption.Expiring && r.State != exemption.Expired {
		return nil
	}
	key := NoticeKey(r)
	last, err := st.NoticeKey(ctx)
	if err != nil {
		return err
	}
	if last == key {
		return nil
	}
	if n == nil {
		log.Warn("spenden: notifications are off, the exemption notice is not announced", "state", r.State)
		return nil
	}
	settings, err := st.Settings(ctx)
	if err != nil {
		return err
	}
	status, err := n.Send(ctx, notification(r, settings.NotifyRole, key))
	switch {
	case err != nil:
		log.Warn("spenden: exemption notification not sent", "state", r.State, "err", "network")
		return nil
	case status < 200 || status > 299:
		log.Warn("spenden: exemption notification not sent", "state", r.State, "status", status)
		return nil
	}
	if err := st.SetNoticeKey(ctx, key); err != nil {
		return err
	}
	log.Info("spenden: exemption notification sent", "state", r.State, "status", status)
	return nil
}

// notification is the notice of r for role.
func notification(r exemption.Result, role, key string) notify.Notification {
	de, en := r.ValidUntil.Format("02.01.2006"), r.ValidUntil.Format(time.DateOnly)
	n := notify.Notification{Role: role, Kind: Kind, Importance: "normal", Key: key,
		Title: notify.Text{
			"de": "Freistellungsbescheid läuft am " + de + " ab",
			"en": "Tax exemption notice expires on " + en,
		},
		Text: notify.Text{
			"de": "Zuwendungsbestätigungen gehen bis einschließlich " + de + ". Bitte rechtzeitig einen neuen Bescheid beantragen und eintragen.",
			"en": "Donation receipts can be issued up to and including " + en + ". Please apply for a new notice in time and enter it.",
		},
	}
	if r.State == exemption.Expired {
		n.Importance = "high"
		n.Title = notify.Text{
			"de": "Freistellungsbescheid abgelaufen",
			"en": "Tax exemption notice expired",
		}
		n.Text = notify.Text{
			"de": "Der Bescheid galt bis " + de + ". Bis ein neuer Bescheid eingetragen ist, stellt das Modul keine Zuwendungsbestätigungen aus.",
			"en": "The notice was valid until " + en + ". Until a new notice is entered, the module issues no donation receipts.",
		}
	}
	return n
}
