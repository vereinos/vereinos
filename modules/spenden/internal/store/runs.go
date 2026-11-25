package store

import (
	"context"
	"fmt"
)

// MaxRunDonors bounds the donors of one run of collective receipts.
const MaxRunDonors = 500

// RunDonor is a donor with open donations in a year, as the run of
// receipts needs it: a member by pseudonym, an external donor by name and
// whether it has an address. The address itself is not read.
type RunDonor struct {
	DonorID    string
	Member     *string
	Name       *string
	HasAddress bool
	Blocked    bool
	Donations  int
	TotalCents int64
}

// RunDonors returns every donor with donations received in year that a
// receipt may name (receiptable, not in a valid receipt, without a
// simplified proof), by donor ID.
func (s *Store) RunDonors(ctx context.Context, year int) ([]RunDonor, error) {
	y := fmt.Sprintf("%04d", year)
	rows, err := s.db.QueryContext(ctx, `SELECT o.id, o.member, o.ext_name, o.ext_address_enc IS NOT NULL, o.blocked_at IS NOT NULL,
		count(*), sum(d.amount_cents)
		FROM donations d JOIN donors o ON o.id = d.donor_id WHERE `+openDonation+`
		GROUP BY o.id ORDER BY o.id`, y+"-01-01", y+"-12-31")
	if err != nil {
		return nil, fmt.Errorf("store: run donors: %w", err)
	}
	defer rows.Close()
	out := []RunDonor{}
	for rows.Next() {
		var d RunDonor
		if err := rows.Scan(&d.DonorID, &d.Member, &d.Name, &d.HasAddress, &d.Blocked, &d.Donations, &d.TotalCents); err != nil {
			return nil, fmt.Errorf("store: run donors: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
