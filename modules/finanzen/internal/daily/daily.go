// Package daily is the daily run of the module: at the start and every
// Every after it lets requests to reopen a year and approvals expire, deletes approvals, drafts, entries with their lines, number floors,
// rows of the audit log and reminders to count past their period, once a month sends
// the head of the hash chain of every year with entries to the role
// settings.notify_role (the monthly anchor), and reminds the roles of a
// cash box to count it (R3-h); at the end it fetches the ledger inbox and
// purges it (Inbox, F8-i). The log gets counts and
// status codes only: no text, amount, document number, hash or account.
package daily

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/finanzen/internal/approvalnotice"
	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
	"github.com/vereinos/vereinos/modules/finanzen/internal/notify"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// Every is how often the run repeats.
const Every = 24 * time.Hour

// Kind is the kind of notification of provides.notifications.
const Kind = "finanzen.anchor"

// CountKind is the kind of notification of a reminder to count a cash
// box (F3a-ii).
const CountKind = "finanzen.count"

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
	ExpireApprovals(ctx context.Context) (int, error)
	Approvals(ctx context.Context, state string) ([]store.Approval, error)
	PurgeApprovals(ctx context.Context) (int, error)
	DueCountReminders(ctx context.Context) ([]store.CountReminder, error)
	MarkCountReminder(ctx context.Context, accountID, occasion, dueOn string) error
	PurgeCountReminders(ctx context.Context) (int, error)
	PurgeInbox(ctx context.Context) (int, error)
}

// Notifier sends a notification and returns the status of the core
// (*notify.Sender).
type Notifier interface {
	Send(ctx context.Context, n notify.Notification) (int, error)
}

// Loop runs Run and then Inbox at once and at every tick until ctx ends.
// in nil fetches nothing (sign-in not configured).
func Loop(ctx context.Context, st Store, n Notifier, ap *approvalnotice.Notice, in InboxFetcher, log *slog.Logger, tick <-chan time.Time) {
	for {
		Run(ctx, st, n, ap, log)
		Inbox(ctx, st, in, log)
		select {
		case <-ctx.Done():
			return
		case <-tick:
		}
	}
}

// Run is one daily run. n nil sends no anchor (sign-in not configured),
// ap nil or without sender no notification of an approval.
func Run(ctx context.Context, st Store, n Notifier, ap *approvalnotice.Notice, log *slog.Logger) {
	expired, err := st.ExpireReopenings(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: expiring reopenings failed", "err", err)
	case expired > 0:
		log.Info("finanzen: reopenings expired", "reopenings", expired)
	}
	approvals, err := st.ExpireApprovals(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: expiring approvals failed", "err", err)
	case approvals > 0:
		log.Info("finanzen: approvals expired", "approvals", approvals)
	}
	if err := notifyApprovals(ctx, st, ap, log); err != nil && ctx.Err() == nil {
		log.Error("finanzen: approval notifications failed", "err", err)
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
			"audits", res.Audits, "audit_drafts", res.AuditDrafts, "audit_signatures", res.AuditSignatures, "audit_reconciliations", res.AuditReconciliations, "year_reopenings", res.Reopenings,
			"carry_corrections", res.CarryCorrections, "cash_box_closings", res.CashBoxClosings, "budgets", res.Budgets, "budget_lines", res.BudgetLines,
			"reserves", res.Reserves, "reserve_moves", res.ReserveMoves, "reserve_subs_cleared", res.ReserveSubsCleared, "imports", res.Imports)
	}
	purged, err := st.PurgeApprovals(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: purging approvals failed", "err", err)
	case purged > 0:
		log.Info("finanzen: approvals purged", "rows", purged)
	}
	rows, err := st.PurgeAudit(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: purging the audit log failed", "err", err)
	case rows > 0:
		log.Info("finanzen: audit log purged", "rows", rows)
	}
	reminders, err := st.PurgeCountReminders(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: purging count reminders failed", "err", err)
	case reminders > 0:
		log.Info("finanzen: count reminders purged", "rows", reminders)
	}
	if err := anchor(ctx, st, n, log); err != nil && ctx.Err() == nil {
		log.Error("finanzen: monthly anchor failed", "err", err)
	}
	if err := remind(ctx, st, n, log); err != nil && ctx.Err() == nil {
		log.Error("finanzen: count reminders failed", "err", err)
	}
}

// notifyApprovals sends every PENDING approval again under its key
// (approvalnotice.Key): the core stores nothing it took under that key
// within 7 days, so only a notification that failed at the request
// arrives now. Counts only in the log.
func notifyApprovals(ctx context.Context, st Store, ap *approvalnotice.Notice, log *slog.Logger) error {
	if !ap.Sends() {
		return nil
	}
	pending, err := st.Approvals(ctx, store.ApprovalPending)
	if err != nil || len(pending) == 0 {
		return err
	}
	settings, err := st.Settings(ctx)
	if err != nil {
		return err
	}
	sent, failed := 0, 0
	for i, a := range pending {
		status, err := ap.Send(ctx, a, settings.NotifyRole)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// Without an answer of the core the rest would wait for the
			// time limit one by one; the next run sends them all.
			failed += len(pending) - i
			break
		}
		if status != http.StatusAccepted {
			failed++
			continue
		}
		sent++
	}
	log.Info("finanzen: approval notifications", "sent", sent, "failed", failed)
	return nil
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

// CountKey is the key of a reminder to count for one role: account,
// occasion, day and role, no person. The core forgets nothing it took
// under a key for 7 days, and a key per role keeps the roles apart (the
// core dedups by key alone).
func CountKey(r store.CountReminder, role string) string {
	return "finanzen-count-" + r.AccountID + "-" + strings.ToLower(r.Occasion) + "-" + r.DueOn + "-" + role
}

// recipients are notify_role and the roles of the sub cash box, each once.
func recipients(notifyRole string, roles []string) []string {
	out := []string{notifyRole}
	for _, r := range roles {
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// remind sends every reminder to count that is due to all its roles and
// remembers it only after every role was taken (202); otherwise the next
// run sends it again under the same keys.
func remind(ctx context.Context, st Store, n Notifier, log *slog.Logger) error {
	if n == nil {
		return nil
	}
	due, err := st.DueCountReminders(ctx)
	if err != nil || len(due) == 0 {
		return err
	}
	settings, err := st.Settings(ctx)
	if err != nil {
		return err
	}
	sent, failed := 0, 0
	for i, r := range due {
		taken, down := true, false
		for _, role := range recipients(settings.NotifyRole, r.RoleIDs) {
			status, err := n.Send(ctx, countNotification(r, role))
			switch {
			case err != nil:
				if ctx.Err() != nil {
					return ctx.Err()
				}
				log.Warn("finanzen: count reminder not sent", "err", "network")
				taken, down = false, true
			case status != http.StatusAccepted:
				log.Warn("finanzen: count reminder not sent", "status", status)
				taken = false
			}
			if !taken {
				break
			}
		}
		if down {
			// Without an answer of the core the rest would wait for the
			// time limit one by one; the next run sends them all.
			failed += len(due) - i
			break
		}
		if !taken {
			failed++
			continue
		}
		if err := st.MarkCountReminder(ctx, r.AccountID, r.Occasion, r.DueOn); err != nil {
			return err
		}
		sent++
	}
	log.Info("finanzen: count reminders", "sent", sent, "failed", failed)
	return nil
}

// countNotification is the reminder r for role: the title names code and
// name of the account, the text the days or the day; no amount, no
// person.
func countNotification(r store.CountReminder, role string) notify.Notification {
	box := r.Code + " " + r.Name
	n := notify.Notification{Role: role, Kind: CountKind, Importance: "normal", Key: CountKey(r, role),
		Title: notify.Text{"de": "Barkasse zählen: " + box, "en": "Count cash box: " + box},
	}
	day, _ := time.Parse(time.DateOnly, r.DueOn)
	switch r.Occasion {
	case store.ReminderLedger:
		n.Text = notify.Text{
			"de": fmt.Sprintf("Die Kasse wurde seit %d Tagen nicht gezählt. Bitte zählen und die Zählung in der Vereinskasse speichern.", r.Days),
			"en": fmt.Sprintf("The cash box has not been counted for %d days. Please count it and save the count in the club treasury.", r.Days),
		}
	case store.ReminderTill:
		n.Text = notify.Text{
			"de": "Am " + day.Format("02.01.2006") + " wurde in der Kasse gebucht, aber nicht gezählt. Bitte die Zählung für diesen Tag in der Vereinskasse nachholen.",
			"en": "There are entries in the cash box on " + r.DueOn + ", but no count. Please catch up the count for that day in the club treasury.",
		}
	default:
		n.Text = notify.Text{
			"de": "Bitte bis 31.12. zählen: Für den Jahresabschluss muss jede Kasse mit Bestand am " + day.Format("02.01.2006") + " gezählt sein.",
			"en": "Please count by December 31st: for the closing of the year every cash box with a balance must be counted on " + r.DueOn + ".",
		}
	}
	return n
}

// InboxFetcher fetches every connected source of the ledger inbox within
// the limits of the daily run (*inbox.Fetcher); it logs itself.
type InboxFetcher interface {
	FetchDaily(ctx context.Context) []inbox.Result
}

// InboxStore is what Inbox needs of the database (*store.Store).
type InboxStore interface {
	PurgeInbox(ctx context.Context) (int, error)
}

// Inbox is the end of the daily run (F8-i): it fetches every connected
// source of the ledger inbox (in nil: none), then deletes the rows of
// ledger_inbox past their period.
func Inbox(ctx context.Context, st InboxStore, in InboxFetcher, log *slog.Logger) {
	if in != nil {
		in.FetchDaily(ctx)
	}
	rows, err := st.PurgeInbox(ctx)
	switch {
	case err != nil && ctx.Err() == nil:
		log.Error("finanzen: purging the ledger inbox failed", "err", err)
	case rows > 0:
		log.Info("finanzen: ledger inbox purged", "rows", rows)
	}
}
