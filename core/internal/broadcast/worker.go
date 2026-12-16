package broadcast

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/mail"
)

// idleWait is how long the worker waits without a kick before it looks
// for open runs again.
const idleWait = time.Minute

// worker is the actor of the entries the worker writes.
var worker = audit.Actor{Type: audit.ActorSystem, ID: "mail.broadcast"}

// Kick wakes the worker. It never blocks.
func (s *Service) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Run sends the open runs one after the other, oldest first, until ctx
// ends. Runs left open by a stop go on where they were: every member is
// taken from the queue before the mail goes out, so none gets it twice. A
// member whose mail failed for a while waits in the queue (not_before);
// meanwhile the next run goes on.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		busy, err := s.safeStep(ctx)
		if err != nil && ctx.Err() == nil {
			s.logger.ErrorContext(ctx, "broadcast: step failed; the worker tries again later", "err", err)
		}
		if busy && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-s.kick:
		case <-time.After(idleWait):
		}
	}
}

func (s *Service) safeStep(ctx context.Context) (busy bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			// The type only: a value might carry an address.
			err = fmt.Errorf("broadcast: worker panicked: %T", p)
		}
	}()
	return s.Step(ctx)
}

// openRun is the run the worker is on.
type openRun struct {
	id, kind, target, lang, subject, text, status string
	mandatory                                     bool
}

// Step does one thing for the oldest open run that has a member ready or
// an empty queue: try the next member of its queue, or end the run. It
// reports false when no run has anything to do now.
func (s *Service) Step(ctx context.Context) (bool, error) {
	s.run.Lock()
	defer s.run.Unlock()
	db := s.st.DB()
	now := s.timestamp()
	var r openRun
	err := db.QueryRowContext(ctx, `SELECT id, target_kind, target_id, lang, subject, text, status, mandatory FROM mail_broadcasts b
		WHERE status IN ('queued', 'sending') AND paused_at IS NULL AND (
			NOT EXISTS (SELECT 1 FROM mail_broadcast_recipients q WHERE q.broadcast_id = b.id)
			OR EXISTS (SELECT 1 FROM mail_broadcast_recipients q WHERE q.broadcast_id = b.id AND (q.not_before IS NULL OR q.not_before <= ?)))
		ORDER BY created_at, id LIMIT 1`, now).Scan(&r.id, &r.kind, &r.target, &r.lang, &r.subject, &r.text, &r.status, &r.mandatory)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("broadcast: next run: %w", err)
	}
	if r.status == StatusQueued {
		if _, err := db.ExecContext(ctx, `UPDATE mail_broadcasts SET status = 'sending' WHERE id = ? AND status = 'queued'`, r.id); err != nil {
			return false, fmt.Errorf("broadcast: start run: %w", err)
		}
	}
	var member string
	err = db.QueryRowContext(ctx, `SELECT member_id FROM mail_broadcast_recipients WHERE broadcast_id = ? AND (not_before IS NULL OR not_before <= ?)
		ORDER BY member_id LIMIT 1`, r.id, now).Scan(&member)
	if errors.Is(err, sql.ErrNoRows) {
		var waiting bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mail_broadcast_recipients WHERE broadcast_id = ?)`, r.id).Scan(&waiting); err != nil {
			return false, fmt.Errorf("broadcast: queue: %w", err)
		}
		if waiting {
			return false, nil
		}
		return true, s.finish(ctx, r.id, StatusDone)
	}
	if err != nil {
		return false, fmt.Errorf("broadcast: next member: %w", err)
	}
	// A skipped member does not wait for the pace; one who gets a mail is
	// checked again after the wait, so objection and address count as they
	// are right before the mail.
	skip, to, err := s.check(ctx, member, r.mandatory)
	if err == nil && skip == "" {
		var waited bool
		if waited, err = s.pacer.Wait(ctx, s.sleep); err == nil && waited {
			// Paused or cancelled during the wait: the mail stays queued.
			var open bool
			if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mail_broadcasts WHERE id = ? AND paused_at IS NULL
				AND status IN ('queued', 'sending'))`, r.id).Scan(&open); err != nil {
				return false, fmt.Errorf("broadcast: run: %w", err)
			}
			if !open {
				return true, nil
			}
			skip, to, err = s.check(ctx, member, r.mandatory)
		}
	}
	if err != nil {
		return false, err
	}
	if skip != "" {
		_, _, err := s.take(ctx, r.id, member, skip)
		return true, err
	}
	msg, err := s.message(ctx, r, member)
	if err != nil {
		return false, err
	}
	msg.To = to
	// Counted as failed until the server took it: after a crash in
	// between the member counts as failed and gets no second mail.
	taken, attempts, err := s.take(ctx, r.id, member, "failed")
	if err != nil || !taken {
		return true, err
	}
	sendErr := s.mailbox.Send(ctx, msg)
	stopped := ctx.Err() != nil
	// The result counts even if ctx ended meanwhile.
	ctx = context.WithoutCancel(ctx)
	if sendErr == nil {
		delete(s.failsRow, r.id)
		_, err := db.ExecContext(ctx, `UPDATE mail_broadcasts SET failed = failed - 1, sent = sent + 1 WHERE id = ?`, r.id)
		if err != nil {
			return true, fmt.Errorf("broadcast: count: %w", err)
		}
		return true, nil
	}
	code := sendCode(sendErr)
	if mail.Retry(sendErr, attempts+1, stopped) {
		s.logger.WarnContext(ctx, "broadcast: a mail of a club mail failed for now; it is tried again later", "code", code, "attempt", attempts+1)
		return true, s.retry(ctx, r.id, member, attempts+1, mail.HoldFor(sendErr, attempts+1))
	}
	s.logger.WarnContext(ctx, "broadcast: a mail of a club mail failed", "code", code)
	s.failsRow[r.id]++
	if fatal(sendErr) || s.failsRow[r.id] >= MaxFailuresInRow {
		delete(s.failsRow, r.id)
		return true, s.finish(ctx, r.id, StatusAborted)
	}
	return true, nil
}

// retry puts member back into the queue of run after its attempts-th
// temporary failure, to wait mail.Backoff(attempts); the pacer holds every
// mail of the core for hold (mail.HoldFor). The member no longer counts as
// failed. A run that ended meanwhile, or a member erased meanwhile, gets
// nothing back.
func (s *Service) retry(ctx context.Context, run, member string, attempts int, hold time.Duration) error {
	now := s.now()
	until := now.Add(mail.Backoff(attempts))
	if hold > 0 {
		s.pacer.Hold(now.Add(hold))
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO mail_broadcast_recipients (broadcast_id, member_id, attempts, not_before)
			SELECT ?, ?, ?, ? WHERE EXISTS (SELECT 1 FROM mail_broadcasts WHERE id = ? AND status IN ('queued', 'sending'))
				AND EXISTS (SELECT 1 FROM members WHERE id = ?)`,
			run, member, attempts, until.UTC().Format(time.RFC3339), run, member)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		_, err = tx.ExecContext(ctx, `UPDATE mail_broadcasts SET failed = failed - 1 WHERE id = ?`, run)
		return err
	})
	if err != nil {
		return fmt.Errorf("broadcast: retry later: %w", err)
	}
	return nil
}

// check returns the column a member is skipped in (objection or no
// address), or the address to send to. A mandatory notice skips no one
// for an objection.
func (s *Service) check(ctx context.Context, member string, mandatory bool) (skip, to string, err error) {
	var objected bool
	if err := s.st.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM mail_objections WHERE member_id = ?)`, member).Scan(&objected); err != nil {
		return "", "", fmt.Errorf("broadcast: objection: %w", err)
	}
	if objected && !mandatory {
		return "skipped_objection", "", nil
	}
	to, err = s.addresses.EmailOf(ctx, member)
	if err != nil {
		return "", "", fmt.Errorf("broadcast: address: %w", err)
	}
	if to == "" {
		return "skipped_no_address", "", nil
	}
	return "", to, nil
}

// take removes member from the queue of run and counts it in column; it
// reports false if the member was no longer there (the run was cancelled),
// else the temporary failures the member had so far.
func (s *Service) take(ctx context.Context, run, member, column string) (bool, int, error) {
	taken, attempts := false, 0
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `DELETE FROM mail_broadcast_recipients WHERE broadcast_id = ? AND member_id = ? RETURNING attempts`,
			run, member).Scan(&attempts)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		taken = true
		// column is one of the counters, never input.
		_, err = tx.ExecContext(ctx, `UPDATE mail_broadcasts SET `+column+` = `+column+` + 1 WHERE id = ?`, run)
		return err
	})
	if err != nil {
		return false, 0, fmt.Errorf("broadcast: take from queue: %w", err)
	}
	return taken, attempts, nil
}

// finish ends run with status: what is left in the queue counts as failed,
// subject and text are deleted, and the counters go to the audit log.
func (s *Service) finish(ctx context.Context, run, status string) error {
	delete(s.names, run)
	delete(s.failsRow, run)
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM mail_broadcast_recipients WHERE broadcast_id = ?`, run)
		if err != nil {
			return fmt.Errorf("broadcast: finish: %w", err)
		}
		rest, _ := res.RowsAffected()
		res, err = tx.ExecContext(ctx, `UPDATE mail_broadcasts SET status = ?, failed = failed + ?, subject = '', text = '', finished_at = ?, paused_at = NULL
			WHERE id = ? AND status IN ('queued', 'sending')`, status, rest, s.timestamp(), run)
		if err != nil {
			return fmt.Errorf("broadcast: finish: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		var c [5]int
		if err := tx.QueryRowContext(ctx, `SELECT recipients, sent, failed, skipped_objection, skipped_no_address FROM mail_broadcasts WHERE id = ?`, run).
			Scan(&c[0], &c[1], &c[2], &c[3], &c[4]); err != nil {
			return fmt.Errorf("broadcast: finish: %w", err)
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: worker, Action: ActionDone, Target: runTarget(run), Details: map[string]string{
			"status": status, "recipients": strconv.Itoa(c[0]), "sent": strconv.Itoa(c[1]), "failed": strconv.Itoa(c[2]),
			"skipped_objection": strconv.Itoa(c[3]), "skipped_no_address": strconv.Itoa(c[4]),
		}})
		return err
	})
}

// fatal reports whether err stops the whole run: no mailbox, no usable
// password or a login the server refuses for good.
func fatal(err error) bool {
	var se *mail.SendError
	return errors.Is(err, mail.ErrNotConfigured) || errors.Is(err, mail.ErrPasswordMissing) ||
		(errors.As(err, &se) && se.Code == mail.CodeAuthFailed && !se.Temporary)
}

// sendCode is the code of a failed mail for the log, never its text.
func sendCode(err error) string {
	var se *mail.SendError
	switch {
	case errors.Is(err, mail.ErrNotConfigured):
		return "not_configured"
	case errors.Is(err, mail.ErrPasswordMissing):
		return "password_missing"
	case errors.As(err, &se):
		return se.Code
	case errors.Is(err, mail.ErrInvalidMessage):
		return mail.CodeRecipientRejected
	}
	return mail.CodeFailed
}

// message is the mail of run r for member, without recipient.
func (s *Service) message(ctx context.Context, r openRun, member string) (mail.Message, error) {
	name, ok := s.names[r.id]
	if !ok {
		names, err := s.targetNames(ctx)
		if err != nil {
			return mail.Message{}, err
		}
		name = names[Target{Kind: r.kind, ID: r.target}]
		s.names[r.id] = name
	}
	club, err := s.clubName(ctx)
	if err != nil {
		// The mail goes out without the name rather than not at all.
		s.logger.WarnContext(ctx, "broadcast: reading the club name failed", "err", err)
		club = ""
	}
	if r.mandatory {
		return ComposeMandatory(r.lang, club, r.kind, r.subject, r.text), nil
	}
	token := s.Token(member)
	page, api := s.publicURL+UnsubscribePagePath+"#"+token, s.publicURL+UnsubscribePath+"/"+token
	if !strings.HasPrefix(api, "https://") {
		// RFC 8058 wants https; the link in the text still works.
		api = ""
	}
	return Compose(r.lang, club, name, r.subject, r.text, page, api), nil
}

// UnsubscribePagePath is the page of the web app that asks before it
// records the objection.
const UnsubscribePagePath = "/abmelden"

// Compose returns the mail of a run in lang: subject and text as written,
// then the footer that names club and target and the page to unsubscribe.
// api is the one-click URL for List-Unsubscribe, "" for none.
func Compose(lang, club, target, subject, text, page, api string) mail.Message {
	club, target = oneLine(club), oneLine(target)
	if target == "" {
		target = i18n.T(lang, "mail.broadcast.unknownTarget", nil)
	}
	vars := map[string]string{"club": club, "target": target, "link": page}
	footer := "mail.broadcast.footer"
	if club == "" {
		footer = "mail.broadcast.footerNoClub"
	}
	body := strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + "\n\n-- \n" +
		i18n.T(lang, footer, vars) + "\n" + i18n.T(lang, "mail.broadcast.unsubscribe", vars) + "\n"
	return mail.Message{Subject: subject, Text: body, Unsubscribe: api}
}

// ComposeMandatory returns the mandatory notice of a run in lang: subject
// and text as written, then the footer that says why it comes despite an
// objection. It has no unsubscribe link and no List-Unsubscribe header.
// kind is the kind of target: to a department the duty may come from the
// statutes or the rules of the department, so the footer names both.
func ComposeMandatory(lang, club, kind, subject, text string) mail.Message {
	club = oneLine(club)
	footer := "mail.broadcast.mandatoryFooter"
	if kind == TargetDepartment {
		footer = "mail.broadcast.mandatoryFooterDepartment"
	}
	if club == "" {
		footer += "NoClub"
	}
	body := strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + "\n\n-- \n" +
		i18n.T(lang, footer, map[string]string{"club": club}) + "\n"
	return mail.Message{Subject: subject, Text: body}
}

// oneLine replaces control, line separator and invisible format characters
// by spaces and folds runs of white space.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
