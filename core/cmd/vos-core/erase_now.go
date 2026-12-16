package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/erasure"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/members"
)

// Erasing a member at once, on request or again after a restore
// (docs/datenschutz/loeschung.md): members.Service.EraseNow with these
// hooks deletes the member and its account and queues both erasures.

// replayActor erases again what a restore brought back.
var replayActor = audit.Actor{Type: audit.ActorSystem, ID: erasure.ActorID}

// prepareEraseNow checks before the transaction of EraseNow that by may
// delete the member's account, as auth.Service.DeleteAccount does, and
// withdraws its roles (members.Service.SetPrepareEraseNow).
func prepareEraseNow(a *auth.Service) func(ctx context.Context, by audit.Actor, memberID string) error {
	return func(ctx context.Context, by audit.Actor, memberID string) error {
		err := a.WithdrawMemberAccount(ctx, by, memberID)
		switch {
		case errors.Is(err, auth.ErrSelf):
			return fmt.Errorf("%w: %w", members.ErrSelf, err)
		case errors.Is(err, auth.ErrLastAdmin):
			return fmt.Errorf("%w: %w", members.ErrLastAdmin, err)
		}
		return err
	}
}

// eraseNowHook deletes the member's account (whose hook queues its
// erasure in the modules), the member's consent in the inbox and queues
// the erasure of the member, all in the transaction of EraseNow
// (members.Service.SetBeforeEraseNow). It returns the id of the member's
// erasure.
func eraseNowHook(a *auth.Service, ib *inbox.Service, er *erasure.Service) func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) (string, error) {
	return func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) (string, error) {
		if err := a.DeleteMemberAccountTx(ctx, tx, by, memberID, reason); err != nil {
			return "", err
		}
		if err := ib.MemberErasedTx(ctx, tx, memberID); err != nil {
			return "", err
		}
		return er.EnqueueTx(ctx, tx, erasure.Target{Type: erasure.TargetMember, ID: memberID}, reason)
	}
}

// erasePreview tells whether the member has an account and the modules
// that would erase its data (members.Service.SetErasePreview): those
// that know members without an account (erasure.Service.MemberModules)
// and, with an account, those that may hold data of the account
// (erasure.Service.ModulesWithData), sorted, each once.
func erasePreview(a *auth.Service, er *erasure.Service) func(ctx context.Context, memberID string) (members.ErasePreview, error) {
	return func(ctx context.Context, memberID string) (members.ErasePreview, error) {
		mods, err := er.MemberModules(ctx)
		if err != nil {
			return members.ErasePreview{}, err
		}
		p := members.ErasePreview{Modules: append([]string{}, mods...)}
		_, err = a.AccountOfMember(ctx, memberID)
		switch {
		case errors.Is(err, auth.ErrNotFound):
			return p, nil
		case err != nil:
			return members.ErasePreview{}, err
		}
		acc, err := er.ModulesWithData(ctx)
		if err != nil {
			return members.ErasePreview{}, err
		}
		p.Account, p.Modules = true, append(p.Modules, acc...)
		slices.Sort(p.Modules)
		p.Modules = slices.Compact(p.Modules)
		return p, nil
	}
}

// replayErasures erases again what a restore brought back
// (erasure_replays, filled by vos-core backup restore), as system/erasure
// with reason restore, before the worker runs. An account still there is
// deleted and its erasure queued; one gone is only queued, so the modules
// erase it. A member still there is erased with its account; one gone is
// only queued as well, so the modules that know members erase it under
// its pseudonym, which needs no row of the member. A row goes with its
// erasure; the last account holding admin stays, with its member, until a
// later start. Errors are joined; the other rows go on.
func replayErasures(ctx context.Context, m *members.Service, a *auth.Service, er *erasure.Service) error {
	targets, err := er.Replays(ctx)
	if err != nil || len(targets) == 0 {
		return err
	}
	var done, skipped int
	var errs []error
	for _, t := range targets {
		var err error
		switch t.Type {
		case erasure.TargetAccount:
			err = a.DeleteAccountAs(ctx, replayActor, t.ID, members.EraseReasonRestore)
			if errors.Is(err, auth.ErrNotFound) {
				_, err = er.Enqueue(ctx, t, members.EraseReasonRestore)
			}
		case erasure.TargetMember:
			_, err = m.EraseNow(ctx, replayActor, t.ID, members.EraseReasonRestore)
			if errors.Is(err, members.ErrNotFound) {
				_, err = er.Enqueue(ctx, t, members.EraseReasonRestore)
			}
		}
		switch {
		case err == nil:
			done++
		case errors.Is(err, auth.ErrLastAdmin), errors.Is(err, members.ErrLastAdmin):
			skipped++
		default:
			errs = append(errs, fmt.Errorf("replay erasure of %s: %w", t.Type, err))
		}
	}
	if skipped > 0 {
		// No id: the log is no place for who was erased.
		slog.WarnContext(ctx, "vos-core: an erasure made before the restore deletes the last account holding admin; it stays until another account holds admin and runs again at the next start", "skipped", skipped)
	}
	slog.InfoContext(ctx, "vos-core: erasures since the backup carried out again", "done", done, "skipped", skipped, "failed", len(errs))
	return errors.Join(errs...)
}
