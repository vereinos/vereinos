// Package daily is the daily run of the module: at the start and every
// Every after it lets requests to reopen a year expire, deletes drafts, entries with their lines, number floors
// and rows of the audit log past their period, and once a month sends
// the head of the hash chain of every year with entries to the role
// settings.notify_role (the monthly anchor). The log gets counts and
// status codes only: no text, amount, document number or hash.
package daily

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/notify"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// Every is how often the run repeats.
const Every = 24 * time.Hour

// Kind is the kind of notification of provides.notifications.
const Kind = "finanzen.anchor"

// maxText is the limit of the core for the text of a notification per
// language (sdk/notifications.md).
const maxText = 300

// Store is what the run needs of the database (*store.Store).
type Store interface {
	Today() time.Time
	Settings(ctx context.Context) (store.Settings, error)
	Years(ctx context.Context) ([]store.Year, error)
	VerifyChain(ctx context.Context, year int) (store.ChainResult, error)
	AnchorMonth(ctx context.Context) (string, error)
	SetAnchorMonth(ctx context.Context, month string, sent bool) error
	PurgeDrafts(ctx context.Context) (int, error)
	PurgeRecords(ctx context.Context) (store.PurgeResult, error)
	PurgeAudit(ctx context.Context) (int, error)
	ExpireReopenings(ctx context.Context) (int, error)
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

// Run is one daily run. n nil sends no anchor (sign-in not configured).
func Run(ctx context.Context, st Store, n Notifier, log *slog.Logger) {
	expired, err := st.ExpireReopenings(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: expiring reopenings failed", "err", err)
	case expired > 0:
		log.Info("finanzen: reopenings expired", "reopenings", expired)
	}
	drafts, err := st.PurgeDrafts(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: purging drafts failed", "err", err)
	case drafts > 0:
		log.Info("finanzen: drafts purged", "drafts", drafts)
	}
	res, err := st.PurgeRecords(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: purging records failed", "err", err)
	case res.Years > 0:
		log.Info("finanzen: records purged", "years", res.Years, "entries", res.Entries, "lines", res.Lines, "number_floors", res.Floors, "cash_counts", res.Counts, "year_closings", res.Closings,
			"audits", res.Audits, "audit_drafts", res.AuditDrafts, "audit_signatures", res.AuditSignatures, "year_reopenings", res.Reopenings,
			"carry_corrections", res.CarryCorrections)
	}
	rows, err := st.PurgeAudit(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: purging the audit log failed", "err", err)
	case rows > 0:
		log.Info("finanzen: audit log purged", "rows", rows)
	}
	if err := anchor(ctx, st, n, log); err != nil && ctx.Err() == nil {
		log.Error("finanzen: monthly anchor failed", "err", err)
	}
}

// AnchorKey is the key of the anchor of month (YYYY-MM): no personal
// data, and the same month gives the same key.
func AnchorKey(month string) string { return "finanzen-anchor-" + month }

// anchor sends the anchor of the month before today once: after the core
// took it (202) the month is remembered with ANCHOR_SENT; otherwise the
// next run tries again. Without entries nothing is sent, the month is
// remembered all the same.
func anchor(ctx context.Context, st Store, n Notifier, log *slog.Logger) error {
	if n == nil {
		return nil
	}
	today := st.Today()
	month := today.AddDate(0, 0, -today.Day()).Format("2006-01")
	last, err := st.AnchorMonth(ctx)
	if err != nil {
		return err
	}
	if last == month {
		return nil
	}
	years, err := st.Years(ctx)
	if err != nil {
		return err
	}
	var chains []store.ChainResult
	for _, y := range years {
		res, err := st.VerifyChain(ctx, y.Year)
		if err != nil {
			return err
		}
		if res.Count > 0 {
			chains = append(chains, res)
		}
	}
	if len(chains) == 0 {
		return st.SetAnchorMonth(ctx, month, false)
	}
	settings, err := st.Settings(ctx)
	if err != nil {
		return err
	}
	status, err := n.Send(ctx, notification(month, chains, settings.NotifyRole))
	switch {
	case err != nil:
		log.Warn("finanzen: monthly anchor not sent", "err", "network")
		return nil
	case status != http.StatusAccepted:
		log.Warn("finanzen: monthly anchor not sent", "status", status)
		return nil
	}
	if err := st.SetAnchorMonth(ctx, month, true); err != nil {
		return err
	}
	log.Info("finanzen: monthly anchor sent", "years", len(chains), "status", status)
	return nil
}

// notification is the anchor of month (YYYY-MM) with the chains for
// role. Broken chains come first, then the newest years, as many as fit
// into the text of the core; a broken chain makes it important.
func notification(month string, chains []store.ChainResult, role string) notify.Notification {
	ordered := make([]store.ChainResult, 0, len(chains))
	for _, broken := range []bool{true, false} {
		for i := len(chains) - 1; i >= 0; i-- {
			if (chains[i].State == store.ChainBroken) == broken {
				ordered = append(ordered, chains[i])
			}
		}
	}
	m, _ := time.Parse("2006-01", month)
	n := notify.Notification{Role: role, Kind: Kind, Importance: "normal", Key: AnchorKey(month),
		Title: notify.Text{"de": "Monatsanker der Kasse " + m.Format("01/2006"), "en": "Monthly anchor of the books " + month},
	}
	var de, en []string
	for _, c := range ordered {
		lineDe := fmt.Sprintf("%d: %d Buchungen, Kopf %s", c.Year, c.Count, c.Head)
		lineEn := fmt.Sprintf("%d: %d entries, head %s", c.Year, c.Count, c.Head)
		if c.State == store.ChainBroken && c.BrokenAt != nil {
			n.Importance = "high"
			lineDe += fmt.Sprintf(" – Kette unterbrochen ab Nr. %d", *c.BrokenAt)
			lineEn += fmt.Sprintf(" – chain broken from no. %d", *c.BrokenAt)
		}
		if fits(de, lineDe) && fits(en, lineEn) {
			de, en = append(de, lineDe), append(en, lineEn)
		}
	}
	n.Text = notify.Text{"de": strings.Join(de, "\n"), "en": strings.Join(en, "\n")}
	return n
}

// fits reports whether line still fits after lines into maxText.
func fits(lines []string, line string) bool {
	n := utf8.RuneCountInString(line)
	for _, l := range lines {
		n += utf8.RuneCountInString(l) + 1
	}
	return n <= maxText
}
