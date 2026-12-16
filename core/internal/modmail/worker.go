package modmail

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/mail"
)

// idleWait is how long the worker waits without a kick before it looks
// for messages again.
const idleWait = time.Minute

// Kick wakes the worker. It never blocks.
func (s *Service) Kick() {
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// Run sends the queued messages, oldest first, until ctx ends. Like the
// club mail it takes a message out of the queue before the mail goes out,
// so after a crash in between it counts as failed and goes out no second
// time.
func (s *Service) Run(ctx context.Context) {
	for ctx.Err() == nil {
		busy, err := s.safeStep(ctx)
		if err != nil && ctx.Err() == nil {
			s.logger.ErrorContext(ctx, "modmail: step failed; the worker tries again later", "err", err)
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
			err = fmt.Errorf("modmail: worker panicked: %T", p)
		}
	}()
	return s.Step(ctx)
}

type queued struct {
	id, module, member, lang, subject, text string
	attempts                                int
}

// Step sends the oldest message that is due. It reports false when none
// is.
func (s *Service) Step(ctx context.Context) (bool, error) {
	s.run.Lock()
	defer s.run.Unlock()
	var q queued
	err := s.st.DB().QueryRowContext(ctx, `SELECT id, module_id, member_id, lang, subject, text, attempts FROM mail_module_messages
		WHERE status = 'queued' AND (not_before IS NULL OR not_before <= ?) ORDER BY created_at, id LIMIT 1`, s.stamp(s.now())).
		Scan(&q.id, &q.module, &q.member, &q.lang, &q.subject, &q.text, &q.attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("modmail: next message: %w", err)
	}
	// A module removed or updated without core.mail.send meanwhile sends
	// nothing more.
	permitted, err := s.maySend(ctx, q.module)
	if err != nil {
		return false, fmt.Errorf("modmail: right of the module: %w", err)
	}
	if !permitted {
		s.logger.WarnContext(ctx, "modmail: a mail of a module no longer allowed to send is dropped", "module", q.module)
		return true, s.finish(ctx, q, StatusFailed, CodeModuleRemoved)
	}
	// The address counts as it is right before the mail.
	to, err := s.addresses.EmailOf(ctx, q.member)
	if err == nil && to != "" {
		var waited bool
		if waited, err = s.pacer.Wait(ctx, s.sleep); err == nil && waited {
			to, err = s.addresses.EmailOf(ctx, q.member)
		}
	}
	if err != nil {
		return false, fmt.Errorf("modmail: address: %w", err)
	}
	if to == "" {
		return true, s.finish(ctx, q, StatusNoAddress, "")
	}
	msg := s.message(ctx, q)
	msg.To = to
	// Counted as failed until the server took it.
	taken, err := s.take(ctx, q.id)
	if err != nil || !taken {
		return true, err
	}
	sendErr := s.mailbox.Send(ctx, msg)
	stopped := ctx.Err() != nil
	// The result counts even if ctx ended meanwhile.
	ctx = context.WithoutCancel(ctx)
	if sendErr == nil {
		return true, s.finish(ctx, q, StatusSent, "")
	}
	code := sendCode(sendErr)
	if mail.Retry(sendErr, q.attempts+1, stopped) {
		s.logger.WarnContext(ctx, "modmail: a mail of a module failed for now; it is tried again later", "module", q.module, "code", code, "attempt", q.attempts+1)
		return true, s.retry(ctx, q, mail.HoldFor(sendErr, q.attempts+1))
	}
	s.logger.WarnContext(ctx, "modmail: a mail of a module failed", "module", q.module, "code", code)
	return true, s.finish(ctx, q, StatusFailed, code)
}

// message is the mail of q without recipient.
func (s *Service) message(ctx context.Context, q queued) mail.Message {
	club, err := s.clubName(ctx)
	if err != nil {
		// The mail goes out without the name rather than not at all.
		s.logger.WarnContext(ctx, "modmail: reading the club name failed", "err", err)
		club = ""
	}
	name := ""
	if s.moduleName != nil {
		name = s.moduleName(ctx, q.module, q.lang)
	}
	if name == "" {
		name = q.module
	}
	return Compose(q.lang, name, club, q.subject, q.text)
}

// take marks q as failed and drops its content before the mail goes out;
// it reports false if q is no longer queued (the member was erased).
func (s *Service) take(ctx context.Context, id string) (bool, error) {
	res, err := s.st.DB().ExecContext(ctx, `UPDATE mail_module_messages SET status = 'failed', code = 'failed', subject = '', text = '',
		finished_at = ? WHERE id = ? AND status = 'queued'`, s.stamp(s.now()), id)
	if err != nil {
		return false, fmt.Errorf("modmail: take: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// retry queues q again after a temporary failure, to wait mail.Backoff;
// the pacer holds every mail of the core for hold (mail.HoldFor).
func (s *Service) retry(ctx context.Context, q queued, hold time.Duration) error {
	attempts := q.attempts + 1
	now := s.now()
	until := now.Add(mail.Backoff(attempts))
	if hold > 0 {
		s.pacer.Hold(now.Add(hold))
	}
	if _, err := s.st.DB().ExecContext(ctx, `UPDATE mail_module_messages SET status = 'queued', code = '', subject = ?, text = ?,
		attempts = ?, not_before = ?, finished_at = NULL WHERE id = ?`, q.subject, q.text, attempts, s.stamp(until), q.id); err != nil {
		return fmt.Errorf("modmail: retry later: %w", err)
	}
	return nil
}

// finish ends q with status and code, drops its content and records the
// result in the audit log.
func (s *Service) finish(ctx context.Context, q queued, status, code string) error {
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE mail_module_messages SET status = ?, code = ?, subject = '', text = '',
			finished_at = COALESCE(finished_at, ?) WHERE id = ?`, status, code, s.stamp(s.now()), q.id)
		if err != nil {
			return fmt.Errorf("modmail: finish: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		details := map[string]string{"module": q.module, "result": status}
		if code != "" {
			details["code"] = code
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: audit.Actor{Type: audit.ActorModule, ID: q.module}, Action: ActionSend,
			Target: audit.Target{Type: "member", ID: q.member}, Details: details})
		return err
	})
}

// sendCode is the code of a failed mail, never its text.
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
