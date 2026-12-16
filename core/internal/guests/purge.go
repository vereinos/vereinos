package guests

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/auth"
)

// PurgeResult says what Purge did, in numbers only.
type PurgeResult struct {
	// Repaired guests had no host but were not locked yet.
	Repaired int
	// HostsLeft relations ended because their host has left.
	HostsLeft int
	// Deleted guests were without host for EndedRetention.
	Deleted int
	// Links and Issues are expired links and counts of the daily limit.
	Links, Issues int
}

// Purge is the daily run (vos-core purgeLoop): (a) it locks every guest
// without relation that is not locked yet (detail repair), (b) ends the
// relations of hosts who have left by today, (c) deletes the guests
// without host for EndedRetention like DELETE /api/v1/accounts/{id} (the
// modules erase their data) and (d) deletes expired links and the counts
// of the daily limit after LinkWindow.
func (s *Service) Purge(ctx context.Context) (PurgeResult, error) {
	var res PurgeResult
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		lonely, err := ids(ctx, tx, `SELECT id FROM accounts a WHERE kind = 'guest' AND guest_ended_at IS NULL
			AND NOT EXISTS (SELECT 1 FROM helper_relations r WHERE r.helper_account_id = a.id) ORDER BY id`)
		if err != nil {
			return err
		}
		for _, id := range lonely {
			if err := s.lockEndedTx(ctx, tx, systemActor, id, "repair"); err != nil {
				return err
			}
		}
		res.Repaired = len(lonely)
		rels, err := relationsWhere(ctx, tx, `host_member_id IN (SELECT id FROM members WHERE left_on <= ?)`, s.now().Format(time.DateOnly))
		if err != nil {
			return err
		}
		for _, rel := range rels {
			if err := s.endRelationTx(ctx, tx, systemActor, rel, ReasonHostLeft, false); err != nil {
				return err
			}
		}
		res.HostsLeft = len(rels)
		r, err := tx.ExecContext(ctx, `DELETE FROM guest_links WHERE expires_at <= ?`, formatTime(s.now()))
		if err != nil {
			return err
		}
		n, err := r.RowsAffected()
		if err != nil {
			return err
		}
		res.Links = int(n)
		if r, err = tx.ExecContext(ctx, `DELETE FROM guest_link_issues WHERE issued_at <= ?`, formatTime(s.now().Add(-LinkWindow))); err != nil {
			return err
		}
		n, err = r.RowsAffected()
		res.Issues = int(n)
		return err
	})
	if err != nil {
		return PurgeResult{}, fmt.Errorf("guests: purge: %w", err)
	}
	// The deletion withdraws roles and runs the erasure hook in its own
	// transaction (auth.Service.DeleteAccountAs); none of these guests has
	// a relation, as checked again here.
	ended, err := ids(ctx, s.db, `SELECT id FROM accounts a WHERE kind = 'guest' AND guest_ended_at <= ?
		AND NOT EXISTS (SELECT 1 FROM helper_relations r WHERE r.helper_account_id = a.id) ORDER BY id`,
		formatTime(s.now().Add(-EndedRetention)))
	if err != nil {
		return res, fmt.Errorf("guests: purge: %w", err)
	}
	var errs []error
	for _, id := range ended {
		switch err := s.auth.DeleteAccountAs(ctx, systemActor, id, ReasonGuestEnded); {
		case err == nil:
			res.Deleted++
		case errors.Is(err, auth.ErrNotFound):
		default:
			errs = append(errs, fmt.Errorf("guests: purge: delete guest: %w", err))
		}
	}
	s.logger.InfoContext(ctx, "guests: purge", "repaired", res.Repaired, "hosts_left", res.HostsLeft, "deleted", res.Deleted,
		"links", res.Links, "failed", len(errs))
	return res, errors.Join(errs...)
}

// ids returns the first column of query.
func ids(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
