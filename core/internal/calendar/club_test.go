package calendar

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
)

// clubTitles returns the German titles ClubEvents hands out with pageSize.
func (e *env) clubTitles(accountID string, pageSize int) []string {
	e.t.Helper()
	out := []string{}
	if err := e.s.ClubEvents(context.Background(), accountID, pageSize, func(ev Event) error {
		out = append(out, ev.Title["de"])
		return nil
	}); err != nil {
		e.t.Fatal(err)
	}
	n, err := e.s.CountClubEvents(context.Background(), accountID)
	if err != nil {
		e.t.Fatal(err)
	}
	if n != len(out) {
		e.t.Fatalf("CountClubEvents = %d, ClubEvents gave %d", n, len(out))
	}
	return out
}

func (e *env) putInput(in Input) {
	e.t.Helper()
	if err := e.s.Put(context.Background(), in); err != nil {
		e.t.Fatalf("put %s: %v", in.Key, err)
	}
}

func TestClubEvents(t *testing.T) {
	e := newEnv(t)
	acc, stranger := e.account(), e.account()
	e.role("imker", acc)
	berlin, _ := time.LoadLocation(DefaultZone)
	timed := func(source, key, title string, to Recipient, start time.Time) Input {
		return Input{Source: source, Key: key, To: to, Title: map[string]string{"de": title}, Start: start, End: start.Add(time.Hour)}
	}
	all := Recipient{All: true}
	// 2026-11-09 00:00 in Berlin is 2026-11-08 23:00 UTC.
	e.putInput(timed("brett", "late", "Spät", all, time.Date(2026, 11, 9, 18, 30, 0, 0, berlin)))
	e.putInput(timed("brett", "night", "Nacht", all, time.Date(2026, 11, 9, 0, 30, 0, 0, berlin)))
	e.putInput(timed("brett", "midnight", "Mitternacht", all, time.Date(2026, 11, 9, 0, 0, 0, 0, berlin)))
	e.putInput(Input{Source: "brett", Key: "day", To: all, Title: map[string]string{"de": "Ganztags"}, AllDay: true,
		StartDate: "2026-11-09", EndDate: "2026-11-10", URL: "/kalender?datum=2026-11-09"})
	e.putInput(timed("brett", "before", "Vorabend", all, time.Date(2026, 11, 8, 22, 0, 0, 0, berlin)))
	e.putInput(timed("imkerei", "hive", "Imker offen", all, time.Date(2026, 11, 10, 9, 0, 0, 0, berlin)))
	// Never in the club events: for a role of the account, for the account
	// itself and for another account.
	e.putInput(timed("brett", "role", "Vorstand", Recipient{Role: "imker"}, time.Date(2026, 11, 9, 12, 0, 0, 0, berlin)))
	e.putInput(timed("brett", "own", "Eigener", Recipient{AccountID: acc}, time.Date(2026, 11, 9, 12, 0, 0, 0, berlin)))
	e.putInput(timed("brett", "foreign", "Fremder", Recipient{AccountID: stranger}, time.Date(2026, 11, 9, 12, 0, 0, 0, berlin)))

	want := []string{"Vorabend", "Ganztags", "Mitternacht", "Nacht", "Spät"}
	for _, size := range []int{1, 2, 0} {
		if got := e.clubTitles(acc, size); !slices.Equal(got, want) {
			t.Fatalf("page size %d: %v, want %v", size, got, want)
		}
	}
	// The module with provides.rights shows up with one of its rights.
	e.rights[acc] = []access.Right{"imkerei.staende.lesen"}
	if got := e.clubTitles(acc, 2); !slices.Equal(got, append(want, "Imker offen")) {
		t.Fatalf("with the module right: %v", got)
	}
	// A path of the core comes back absolute.
	var urls []string
	_ = e.s.ClubEvents(context.Background(), acc, 0, func(ev Event) error {
		urls = append(urls, ev.URL)
		return nil
	})
	if !slices.Contains(urls, publicURL+"/kalender?datum=2026-11-09") {
		t.Fatalf("urls = %v", urls)
	}
	// An error of fn stops and comes back as it is.
	stop := errors.New("stop")
	calls := 0
	if err := e.s.ClubEvents(context.Background(), acc, 2, func(Event) error { calls++; return stop }); err != stop || calls != 1 {
		t.Fatalf("err = %v after %d calls", err, calls)
	}
	// A disabled account gets nothing.
	e.lock(acc)
	if got := e.clubTitles(acc, 2); len(got) != 0 {
		t.Fatalf("disabled account: %v", got)
	}
}
