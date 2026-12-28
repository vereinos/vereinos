package clubimport

import (
	"context"
	"errors"
	"fmt"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/sdk/vostable"
)

// SuggestStatus tells whether an AI suggestion of the mapping is
// available and, if so, who gets the request: the recipient (may be ""),
// the host and the country of processing ("local" in the club's own
// network) of the provider.
type SuggestStatus struct {
	Available    bool   `json:"available"`
	Recipient    string `json:"recipient"`
	Host         string `json:"host"`
	Country      string `json:"country"`
	ThirdCountry bool   `json:"third_country"`
}

// Suggester asks the AI gateway for a mapping (package ai, which imports
// this package and so cannot be imported here). Suggest gets the header,
// at most SampleRows rows, whether a person confirmed the header line and
// the known personal values that must not go out; it returns one of the
// ErrSuggest* errors when the AI cannot answer.
type Suggester interface {
	Status(ctx context.Context) (SuggestStatus, error)
	Suggest(ctx context.Context, by audit.Actor, header []string, rows [][]string, headerConfirmed bool, known []string) (Mapping, error)
}

// Errors of a Suggester.
var (
	// ErrSuggestUnavailable: no provider, the task is not allowed or the
	// key cannot be read. Nothing was sent.
	ErrSuggestUnavailable = errors.New("clubimport: AI suggestion unavailable")
	// ErrSuggestBusy: too many calls at once. Nothing was sent.
	ErrSuggestBusy = errors.New("clubimport: AI busy")
	// ErrSuggestTimeout: the provider did not answer in time.
	ErrSuggestTimeout = errors.New("clubimport: AI timeout")
	// ErrSuggestFailed: the provider failed or its answer was invalid or
	// too large.
	ErrSuggestFailed = errors.New("clubimport: AI suggestion failed")
)

// SuggestStatus is the status of the Suggester; without one the
// suggestion is unavailable. Only an available status names the provider.
func (s *Service) SuggestStatus(ctx context.Context) (SuggestStatus, error) {
	if s.suggester == nil {
		return SuggestStatus{}, nil
	}
	st, err := s.suggester.Status(ctx)
	if err != nil {
		return SuggestStatus{}, fmt.Errorf("clubimport: suggestion status: %w", err)
	}
	if !st.Available {
		return SuggestStatus{}, nil
	}
	return st, nil
}

// SuggestMapping asks the AI for a mapping of t. The names of members
// that occur in the header go along as known values, so they leave only as
// placeholders. Nothing is stored.
func (s *Service) SuggestMapping(ctx context.Context, by audit.Actor, t *vostable.Table, headerConfirmed bool) (Mapping, error) {
	st, err := s.SuggestStatus(ctx)
	if err != nil {
		return nil, err
	}
	if !st.Available {
		return nil, ErrSuggestUnavailable
	}
	known, err := s.members.NamesIn(ctx, t.Header)
	if err != nil {
		return nil, fmt.Errorf("clubimport: suggestion: %w", err)
	}
	rows := make([][]string, 0, SampleRows)
	for _, r := range t.Rows[:min(SampleRows, len(t.Rows))] {
		rows = append(rows, r.Cells)
	}
	return s.suggester.Suggest(ctx, by, t.Header, rows, headerConfirmed, known)
}
