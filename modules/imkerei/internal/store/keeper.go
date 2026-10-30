package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// KeeperProfile is the keeper data of a person for the head of its
// medicine record. Every value is optional; a profile has at least one.
type KeeperProfile struct {
	Name               *string
	Address            *string
	RegistrationNumber *string
	UpdatedAt          time.Time
}

func (p KeeperProfile) empty() bool {
	return p.Name == nil && p.Address == nil && p.RegistrationNumber == nil
}

// KeeperProfile returns the keeper data of sub, nil if it has none.
func (s *Store) KeeperProfile(ctx context.Context, sub string) (*KeeperProfile, error) {
	return keeperProfile(ctx, s.db, sub)
}

func keeperProfile(ctx context.Context, q querier, sub string) (*KeeperProfile, error) {
	var p KeeperProfile
	var name, address, number sql.NullString
	var updated string
	err := q.QueryRowContext(ctx, `SELECT name, address, registration_number, updated_at FROM keeper_profiles WHERE owner_sub = ?`, sub).
		Scan(&name, &address, &number, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: keeper profile: %w", err)
	}
	p.Name, p.Address, p.RegistrationNumber = optString(name), optString(address), optString(number)
	if p.UpdatedAt, err = parseTime(updated); err != nil {
		return nil, err
	}
	return &p, nil
}

// PutKeeperProfile replaces the keeper data of sub with p (UpdatedAt is
// set here) and returns it. Without any value the row is deleted and the
// result is nil. The values are checked by the caller.
func (s *Store) PutKeeperProfile(ctx context.Context, sub string, p KeeperProfile) (*KeeperProfile, error) {
	if p.empty() {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM keeper_profiles WHERE owner_sub = ?`, sub); err != nil {
			return nil, fmt.Errorf("store: keeper profile: %w", err)
		}
		return nil, nil
	}
	p.UpdatedAt = s.now().UTC().Truncate(time.Millisecond)
	_, err := s.db.ExecContext(ctx, `INSERT INTO keeper_profiles (owner_sub, name, address, registration_number, updated_at)
		VALUES (:sub, :name, :address, :number, :updated)
		ON CONFLICT (owner_sub) DO UPDATE SET name = excluded.name, address = excluded.address,
			registration_number = excluded.registration_number, updated_at = excluded.updated_at`,
		sql.Named("sub", sub), sql.Named("name", p.Name), sql.Named("address", p.Address), sql.Named("number", p.RegistrationNumber),
		sql.Named("updated", FormatTime(p.UpdatedAt)))
	if err != nil {
		return nil, fmt.Errorf("store: keeper profile: %w", err)
	}
	return &p, nil
}
