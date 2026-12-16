package departments

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

func TestStatusOn(t *testing.T) {
	for _, c := range []struct {
		day, started, ended, left string
		want                      Status
	}{
		{"2026-11-16", "2026-01-01", "", "", StatusCurrent},
		{"2026-11-16", "2026-11-16", "2026-11-16", "", StatusCurrent},
		{"2026-11-16", "2026-11-17", "", "", StatusFuture},
		{"2026-11-16", "2020-01-01", "2026-11-15", "", StatusPast},
		{"2026-11-16", "2020-01-01", "", "2026-11-16", StatusPast},
		{"2026-11-16", "2020-01-01", "", "2026-11-17", StatusCurrent},
		{"2026-11-16", "2027-01-01", "", "2027-01-01", StatusPast},
		{"2026-11-16", "2027-01-01", "", "2027-06-01", StatusFuture},
	} {
		if got := statusOn(c.day, c.started, c.ended, c.left); got != c.want {
			t.Errorf("statusOn(%s, %s–%s, left %s) = %s, want %s", c.day, c.started, c.ended, c.left, got, c.want)
		}
	}
}

func TestAddMembership(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	tennis := f.dept("Tennis", "")
	adults := f.fee(foot.ID, "Erwachsene")
	tennisFee := f.fee(tennis.ID, "Erwachsene")
	m := f.member("2020-01-01", "")
	leaving := f.member("2020-01-01", "2027-06-30")

	first, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, FeeTypeID: adults.ID, StartedOn: "2021-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	if !uuidV4.MatchString(first.ID) || first.Status != StatusCurrent || first.FeeTypeID != adults.ID || first.EndedOn != "" {
		t.Fatalf("added %+v", first)
	}
	// A second department at the same time.
	if _, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: tennis.ID, StartedOn: "2027-01-01"}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		member string
		in     NewMembership
		field  string
		code   string
	}{
		{"no department", m, NewMembership{StartedOn: "2021-01-01"}, "department_id", CodeRequired},
		{"malformed department", m, NewMembership{DepartmentID: "x", StartedOn: "2021-01-01"}, "department_id", CodeUnknown},
		{"unknown department", m, NewMembership{DepartmentID: NewID(), StartedOn: "2021-01-01"}, "department_id", CodeUnknown},
		{"no start", m, NewMembership{DepartmentID: foot.ID}, "started_on", CodeRequired},
		{"bad start", m, NewMembership{DepartmentID: foot.ID, StartedOn: "2021-02-30"}, "started_on", CodeInvalidDate},
		{"fee type of another department", m, NewMembership{DepartmentID: foot.ID, FeeTypeID: tennisFee.ID, StartedOn: "2019-01-01"}, "fee_type_id", CodeOtherDepartment},
		{"unknown fee type", m, NewMembership{DepartmentID: foot.ID, FeeTypeID: NewID(), StartedOn: "2019-01-01"}, "fee_type_id", CodeUnknown},
		{"before joining", m, NewMembership{DepartmentID: foot.ID, StartedOn: "2019-12-31"}, "started_on", CodeBeforeJoined},
		{"overlap", m, NewMembership{DepartmentID: foot.ID, StartedOn: "2025-01-01"}, "started_on", CodeOverlap},
		{"after leaving", leaving, NewMembership{DepartmentID: foot.ID, StartedOn: "2027-06-30"}, "started_on", CodeAfterLeft},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := f.countRecords()
			_, err := f.svc.Add(f.ctx, testActor, everywhere, c.member, c.in)
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("err = %v, %s = %q, want %q", err, c.field, got, c.code)
			}
			if f.countRecords() != before {
				t.Fatal("a refused add wrote an audit entry")
			}
		})
	}
	for _, id := range []string{NewID(), "x"} {
		if _, err := f.svc.Add(f.ctx, testActor, everywhere, id, NewMembership{DepartmentID: foot.ID, StartedOn: "2021-01-01"}); !errors.Is(err, ErrMemberNotFound) {
			t.Errorf("unknown member %s: %v", id, err)
		}
	}

	ms, err := f.svc.Memberships(f.ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 || ms[0].ID != first.ID || ms[1].Status != StatusFuture {
		t.Fatalf("memberships %+v", ms)
	}
	r := f.records()
	add := r[len(r)-2]
	if add.Action != ActionMembershipAdd || add.Target != (audit.Target{Type: TargetMember, ID: m}) ||
		add.Details["department"] != foot.ID || add.Details["membership"] != first.ID || add.Details["fields"] != "department_id,fee_type_id,started_on" {
		t.Fatalf("entry %+v", add)
	}
}

func TestMembershipLimit(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	m := f.member("1900-01-01", "")
	for i := range MaxMemberships {
		day := strings.Replace("19YY-01-01", "YY", string(rune('0'+i/10))+string(rune('0'+i%10)), 1)
		ms, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, StartedOn: day})
		if err != nil {
			t.Fatalf("membership %d: %v", i, err)
		}
		end := strings.Replace(day, "-01-01", "-06-30", 1)
		if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, ms.ID, MembershipChanges{EndedOn: &end}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, StartedOn: "2000-01-01"}); fieldCode(err, "memberships") != CodeTooMany {
		t.Fatalf("membership %d: %v", MaxMemberships+1, err)
	}
	if ms, _ := f.svc.Memberships(f.ctx, m); len(ms) != MaxMemberships {
		t.Fatalf("memberships = %d", len(ms))
	}
}

func TestUpdateAndRemoveMembership(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	adults := f.fee(foot.ID, "Erwachsene")
	tennis := f.dept("Tennis", "")
	tennisFee := f.fee(tennis.ID, "Erwachsene")
	m := f.member("2020-01-01", "2028-01-01")
	old, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, StartedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, old.ID, MembershipChanges{EndedOn: ptr("2022-12-31")}); err != nil {
		t.Fatal(err)
	}
	cur, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, StartedOn: "2024-01-01"})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name  string
		c     MembershipChanges
		field string
		code  string
	}{
		{"end before start", MembershipChanges{EndedOn: ptr("2023-12-31")}, "ended_on", CodeBeforeStart},
		{"bad end", MembershipChanges{EndedOn: ptr("31.12.2026")}, "ended_on", CodeInvalidDate},
		{"start into the earlier period", MembershipChanges{StartedOn: ptr("2022-06-01")}, "started_on", CodeOverlap},
		{"start before joining", MembershipChanges{StartedOn: ptr("2019-01-01")}, "started_on", CodeBeforeJoined},
		{"start after leaving", MembershipChanges{StartedOn: ptr("2028-01-01")}, "started_on", CodeAfterLeft},
		{"fee type of another department", MembershipChanges{FeeTypeID: ptr(tennisFee.ID)}, "fee_type_id", CodeOtherDepartment},
		{"malformed fee type", MembershipChanges{FeeTypeID: ptr("x")}, "fee_type_id", CodeUnknown},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			before := f.countRecords()
			_, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, cur.ID, c.c)
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("err = %v, %s = %q, want %q", err, c.field, got, c.code)
			}
			if f.countRecords() != before {
				t.Fatal("a refused correction wrote an audit entry")
			}
		})
	}
	// Opening the earlier period again overlaps the current one.
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, old.ID, MembershipChanges{EndedOn: ptr("")}); fieldCode(err, "ended_on") != CodeOverlap {
		t.Fatalf("reopen: %v", err)
	}

	before := f.countRecords()
	got, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, cur.ID, MembershipChanges{FeeTypeID: ptr(adults.ID), StartedOn: ptr("2023-01-01"), EndedOn: ptr("2026-12-31")})
	if err != nil {
		t.Fatal(err)
	}
	if got.FeeTypeID != adults.ID || got.StartedOn != "2023-01-01" || got.EndedOn != "2026-12-31" || got.Status != StatusCurrent {
		t.Fatalf("corrected %+v", got)
	}
	r := f.records()
	if len(r) != before+1 || r[before].Action != ActionMembershipUpdate || r[before].Details["fields"] != "fee_type_id,started_on,ended_on" || r[before].Details["membership"] != cur.ID {
		t.Fatalf("entry %+v", r[before])
	}
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, cur.ID, MembershipChanges{StartedOn: ptr("2023-01-01")}); err != nil || f.countRecords() != before+1 {
		t.Fatalf("unchanged correction: %v, %d entries", err, f.countRecords())
	}

	if err := f.svc.RemoveMembership(f.ctx, testActor, everywhere, m, cur.ID); err != nil {
		t.Fatal(err)
	}
	r = f.records()
	if a := r[len(r)-1]; a.Action != ActionMembershipRemove || a.Details["membership"] != cur.ID || a.Details["department"] != foot.ID || a.Details["reason"] != "" {
		t.Fatalf("entry %+v", a)
	}
	if err := f.svc.RemoveMembership(f.ctx, testActor, everywhere, m, cur.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("remove again: %v", err)
	}
}

// Criterion 3: two departments; the fee change from 2027-01-01 ends the
// old period on 2026-12-31 and starts a new one, with one audit entry.
func TestChangeFee(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	adults := f.fee(foot.ID, "Erwachsene")
	seniors := f.fee(foot.ID, "Senioren")
	tennis := f.dept("Tennis", "")
	tennisFee := f.fee(tennis.ID, "Erwachsene")
	m := f.member("2020-01-01", "")
	ms, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, FeeTypeID: adults.ID, StartedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: tennis.ID, FeeTypeID: tennisFee.ID, StartedOn: "2022-04-01"}); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name, fee, on, field, code string
	}{
		{"no fee type", "", "2027-01-01", "fee_type_id", CodeRequired},
		{"fee type of another department", tennisFee.ID, "2027-01-01", "fee_type_id", CodeOtherDepartment},
		{"on the start", seniors.ID, "2020-01-01", "on", CodeBeforeStart},
		{"bad date", seniors.ID, "2027-13-01", "on", CodeInvalidDate},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := f.countRecords()
			_, err := f.svc.ChangeFee(f.ctx, testActor, everywhere, m, ms.ID, c.fee, c.on)
			if got := fieldCode(err, c.field); got != c.code {
				t.Fatalf("err = %v, %s = %q, want %q", err, c.field, got, c.code)
			}
			if f.countRecords() != before {
				t.Fatal("a refused fee change wrote an audit entry")
			}
		})
	}

	before := f.countRecords()
	next, err := f.svc.ChangeFee(f.ctx, testActor, everywhere, m, ms.ID, seniors.ID, "2027-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if !uuidV4.MatchString(next.ID) || next.StartedOn != "2027-01-01" || next.EndedOn != "" || next.FeeTypeID != seniors.ID || next.Status != StatusFuture {
		t.Fatalf("new membership %+v", next)
	}
	all, err := f.svc.Memberships(f.ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	var foots []Membership
	for _, x := range all {
		if x.DepartmentID == foot.ID {
			foots = append(foots, x)
		}
	}
	if len(all) != 3 || len(foots) != 2 || foots[0].EndedOn != "2026-12-31" || foots[0].FeeTypeID != adults.ID || foots[1].ID != next.ID {
		t.Fatalf("memberships %+v", all)
	}
	r := f.records()
	if len(r) != before+1 {
		t.Fatalf("%d entries, want one", len(r)-before)
	}
	if a := r[before]; a.Action != ActionFeeChange || a.Target.ID != m || a.Details["membership"] != ms.ID || a.Details["successor"] != next.ID || a.Details["department"] != foot.ID {
		t.Fatalf("entry %+v", a)
	}
	// The old period ends before the change; another change after its end
	// is refused.
	if _, err := f.svc.ChangeFee(f.ctx, testActor, everywhere, m, ms.ID, seniors.ID, "2027-06-01"); fieldCode(err, "on") != CodeAfterEnd {
		t.Fatalf("change after the end: %v", err)
	}
}

// Criterion 9: memberships are bound to their member; through member A
// nobody reaches the membership of B.
func TestMembershipBoundToMember(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	fee := f.fee(foot.ID, "Erwachsene")
	a := f.member("2020-01-01", "")
	b := f.member("2020-01-01", "")
	msB, err := f.svc.Add(f.ctx, testActor, everywhere, b, NewMembership{DepartmentID: foot.ID, StartedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	before := f.countRecords()
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, a, msB.ID, MembershipChanges{EndedOn: ptr("2025-12-31")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("update: %v", err)
	}
	if err := f.svc.RemoveMembership(f.ctx, testActor, everywhere, a, msB.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("remove: %v", err)
	}
	if _, err := f.svc.ChangeFee(f.ctx, testActor, everywhere, a, msB.ID, fee.ID, "2027-01-01"); !errors.Is(err, ErrNotFound) {
		t.Errorf("fee change: %v", err)
	}
	if f.countRecords() != before {
		t.Fatal("refused calls wrote audit entries")
	}
	ms, _ := f.svc.Memberships(f.ctx, b)
	if len(ms) != 1 || ms[0] != msB {
		t.Fatalf("B changed: %+v", ms)
	}
}

// Criterion 4: leaving makes the memberships past from the leaving day on
// without touching a row; cancelling the leaving makes them current again.
func TestLeavingMakesMembershipsPast(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	m := f.member("2020-01-01", "")
	ms, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, StartedOn: "2020-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	status := func() Status {
		t.Helper()
		got, err := f.svc.Memberships(f.ctx, m)
		if err != nil || len(got) != 1 {
			t.Fatalf("memberships %+v, %v", got, err)
		}
		if got[0].UpdatedAt != ms.UpdatedAt || got[0].EndedOn != "" {
			t.Fatalf("the row changed: %+v", got[0])
		}
		return got[0].Status
	}
	if _, err := f.st.DB().Exec(`UPDATE members SET left_on = '2026-12-31' WHERE id = ?`, m); err != nil {
		t.Fatal(err)
	}
	if s := status(); s != StatusCurrent {
		t.Fatalf("before the leaving day: %s", s)
	}
	f.clk.set(t, "2026-12-31")
	if s := status(); s != StatusPast {
		t.Fatalf("on the leaving day: %s", s)
	}
	if ids, _ := f.svc.MemberIDs(f.ctx, foot.ID, false); len(ids) != 0 {
		t.Fatalf("filter after leaving: %v", ids)
	}
	if _, err := f.st.DB().Exec(`UPDATE members SET left_on = NULL WHERE id = ?`, m); err != nil {
		t.Fatal(err)
	}
	if s := status(); s != StatusCurrent {
		t.Fatalf("after cancelling the leaving: %s", s)
	}
}

// Criterion 10: the membership guard sees all memberships of the member
// before and after every write, a future start included; its error rolls
// back everything.
func TestMembershipGuard(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	adults := f.fee(foot.ID, "Erwachsene")
	seniors := f.fee(foot.ID, "Senioren")
	m := f.member("2020-01-01", "")

	type call struct {
		by, member    string
		before, after []Membership
	}
	var calls []call
	var fail error
	f.svc.SetMembershipGuard(func(ctx context.Context, tx *sql.Tx, by, memberID string, before, after []Membership) error {
		// The guard reads in the transaction what it is about to commit.
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM department_memberships WHERE member_id = ?`, memberID).Scan(&n); err != nil || n != len(after) {
			t.Errorf("rows in the transaction = %d, %v; after has %d", n, err, len(after))
		}
		calls = append(calls, call{by, memberID, before, after})
		return fail
	})

	ms, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, FeeTypeID: adults.ID, StartedOn: "2027-03-01"})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].by != testActor.ID || calls[0].member != m || len(calls[0].before) != 0 ||
		len(calls[0].after) != 1 || calls[0].after[0].StartedOn != "2027-03-01" || calls[0].after[0].Status != StatusFuture {
		t.Fatalf("add: %+v", calls)
	}
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, ms.ID, MembershipChanges{StartedOn: ptr("2021-01-01")}); err != nil {
		t.Fatal(err)
	}
	if c := calls[1]; c.before[0].StartedOn != "2027-03-01" || c.after[0].StartedOn != "2021-01-01" {
		t.Fatalf("update: %+v", c)
	}
	next, err := f.svc.ChangeFee(f.ctx, testActor, everywhere, m, ms.ID, seniors.ID, "2027-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if c := calls[2]; len(c.before) != 1 || len(c.after) != 2 || c.after[1].ID != next.ID || c.after[0].EndedOn != "2026-12-31" {
		t.Fatalf("fee change: %+v", c)
	}
	if err := f.svc.RemoveMembership(f.ctx, testActor, everywhere, m, next.ID); err != nil {
		t.Fatal(err)
	}
	if c := calls[3]; len(c.before) != 2 || len(c.after) != 1 {
		t.Fatalf("remove: %+v", c)
	}
	// Nothing changes: no call.
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, ms.ID, MembershipChanges{StartedOn: ptr("2021-01-01")}); err != nil || len(calls) != 4 {
		t.Fatalf("unchanged: %v, %d calls", err, len(calls))
	}

	fail = errors.New("refused")
	before := f.countRecords()
	snapshot, _ := f.svc.Memberships(f.ctx, m)
	for name, run := range map[string]func() error{
		"add": func() error {
			_, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, StartedOn: "2030-01-01"})
			return err
		},
		"update": func() error {
			_, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, ms.ID, MembershipChanges{EndedOn: ptr("2029-12-31")})
			return err
		},
		"fee change": func() error {
			_, err := f.svc.ChangeFee(f.ctx, testActor, everywhere, m, ms.ID, seniors.ID, "2025-01-01")
			return err
		},
		"remove": func() error { return f.svc.RemoveMembership(f.ctx, testActor, everywhere, m, ms.ID) },
	} {
		if err := run(); !errors.Is(err, fail) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got, _ := f.svc.Memberships(f.ctx, m); !slices.Equal(got, snapshot) {
		t.Fatalf("refused writes stayed: %+v", got)
	}
	if f.countRecords() != before {
		t.Fatal("refused writes were audited")
	}
}

// Criterion 7: erasing the member removes its memberships (cascade).
func TestMemberErasureCascades(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	m := f.member("2020-01-01", "")
	other := f.member("2020-01-01", "")
	for _, id := range []string{m, other} {
		if _, err := f.svc.Add(f.ctx, testActor, everywhere, id, NewMembership{DepartmentID: foot.ID, StartedOn: "2020-01-01"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.st.DB().Exec(`DELETE FROM members WHERE id = ?`, m); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT count(*) FROM department_memberships WHERE member_id = ?`, m).Scan(&n); err != nil || n != 0 {
		t.Fatalf("memberships of the erased member = %d, %v", n, err)
	}
	if ms, err := f.svc.Memberships(f.ctx, other); err != nil || len(ms) != 1 {
		t.Fatalf("other member: %+v, %v", ms, err)
	}
	if _, err := f.svc.Memberships(f.ctx, m); !errors.Is(err, ErrMemberNotFound) {
		t.Fatalf("erased member: %v", err)
	}
}

// Criterion 8: the purge deletes ended memberships of active members after
// the retention period, not before, and records it.
func TestPurgeExpired(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	active := f.member("2010-01-01", "")
	left := f.member("2010-01-01", "2025-06-30")
	ids := map[string]string{}
	for _, r := range []struct{ name, member, start, end string }{
		{"ended 2022", active, "2010-01-01", "2022-12-31"},
		{"ended 2023", active, "2023-01-01", "2023-01-01"},
		{"open", active, "2023-01-02", ""},
		{"left member, ended", left, "2010-01-01", "2015-12-31"},
	} {
		ms, err := f.svc.Add(f.ctx, testActor, everywhere, r.member, NewMembership{DepartmentID: foot.ID, StartedOn: r.start})
		if err != nil {
			t.Fatal(err)
		}
		if r.end != "" {
			if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, r.member, ms.ID, MembershipChanges{EndedOn: &r.end}); err != nil {
				t.Fatal(err)
			}
		}
		ids[r.name] = ms.ID
	}
	remaining := func() []string {
		var out []string
		for name, id := range ids {
			var n int
			if err := f.st.DB().QueryRow(`SELECT count(*) FROM department_memberships WHERE id = ?`, id).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n == 1 {
				out = append(out, name)
			}
		}
		slices.Sort(out)
		return out
	}
	for _, c := range []struct {
		today string
		n     int
		want  []string
	}{
		// 3 full years after 2022: kept in 2025, gone from 2026-01-01.
		{"2025-12-31", 0, []string{"ended 2022", "ended 2023", "left member, ended", "open"}},
		{"2026-01-01", 1, []string{"ended 2023", "left member, ended", "open"}},
		{"2026-12-31", 0, []string{"ended 2023", "left member, ended", "open"}},
		{"2027-01-01", 1, []string{"left member, ended", "open"}},
	} {
		f.clk.set(t, c.today)
		n, err := f.svc.PurgeExpired(f.ctx)
		if err != nil || n != c.n {
			t.Fatalf("%s: purged %d, %v; want %d", c.today, n, err, c.n)
		}
		if got := remaining(); !slices.Equal(got, c.want) {
			t.Fatalf("%s: remaining %v, want %v", c.today, got, c.want)
		}
	}
	var purged []audit.Record
	for _, r := range f.records() {
		if r.Actor.Type == audit.ActorSystem {
			purged = append(purged, r)
		}
	}
	if len(purged) != 2 {
		t.Fatalf("purge entries %+v", purged)
	}
	for i, name := range []string{"ended 2022", "ended 2023"} {
		p := purged[i]
		if p.Actor.ID != "departments" || p.Action != ActionMembershipRemove || p.Target != (audit.Target{Type: TargetMember, ID: active}) ||
			p.Details["reason"] != ReasonRetention || p.Details["membership"] != ids[name] || p.Details["department"] != foot.ID {
			t.Errorf("entry %d = %+v", i, p)
		}
	}
}

func TestHelpers(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	youth := f.dept("Jugend", foot.ID)
	u17 := f.dept("U17", youth.ID)
	tennis := f.dept("Tennis", "")
	kids := f.fee(u17.ID, "Kinder")
	a := f.member("2020-01-01", "")
	b := f.member("2020-01-01", "")
	gone := f.member("2020-01-01", "2026-06-30")
	ended := f.member("2020-01-01", "")
	future := f.member("2020-01-01", "")
	add := func(member, dept, fee, start string) Membership {
		t.Helper()
		ms, err := f.svc.Add(f.ctx, testActor, everywhere, member, NewMembership{DepartmentID: dept, FeeTypeID: fee, StartedOn: start})
		if err != nil {
			t.Fatalf("add %s: %v %v", start, err, fieldCode(err, "started_on")+fieldCode(err, "department_id")+fieldCode(err, "fee_type_id"))
		}
		return ms
	}
	add(a, u17.ID, kids.ID, "2021-01-01")
	add(a, tennis.ID, "", "2021-01-01")
	add(b, foot.ID, "", "2021-01-01")
	add(gone, youth.ID, "", "2021-01-01")
	e := add(ended, youth.ID, "", "2021-01-01")
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, ended, e.ID, MembershipChanges{EndedOn: ptr("2026-11-15")}); err != nil {
		t.Fatal(err)
	}
	add(future, youth.ID, "", "2026-11-17")

	db := f.st.DB()
	sub, err := Subtree(f.ctx, db, foot.ID)
	if want := sorted(foot.ID, youth.ID, u17.ID); err != nil || !slices.Equal(sub, want) {
		t.Fatalf("Subtree = %v, %v; want %v", sub, err, want)
	}
	if _, err := Subtree(f.ctx, db, NewID()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Subtree of an unknown department: %v", err)
	}
	today := "2026-11-16"
	for _, c := range []struct {
		name        string
		depts, fees []string
		day         string
		want        []string
	}{
		{"subtree", sub, nil, today, sorted(a, b)},
		{"one department", []string{youth.ID}, nil, today, []string{}},
		{"fee type", sub, []string{kids.ID}, today, []string{a}},
		{"before the leaving", []string{youth.ID}, nil, "2026-06-29", sorted(gone, ended)},
		{"future start", []string{youth.ID}, nil, "2026-11-17", []string{future}},
		{"none", nil, nil, today, []string{}},
	} {
		got, err := MembersIn(f.ctx, db, c.depts, c.fees, c.day)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("MembersIn %s = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
	if got, err := DepartmentsOf(f.ctx, db, a, today); err != nil || !slices.Equal(got, sorted(u17.ID, tennis.ID)) {
		t.Fatalf("DepartmentsOf = %v, %v", got, err)
	}
	// Ended, future and left memberships are not today's; members without one are left out.
	byMember, err := DepartmentsOfMembers(f.ctx, db, []string{a, b, gone, ended, future, NewID()}, today)
	if want := map[string][]string{a: sorted(u17.ID, tennis.ID), b: {foot.ID}}; err != nil || !reflect.DeepEqual(byMember, want) {
		t.Fatalf("DepartmentsOfMembers = %v, %v; want %v", byMember, err, want)
	}
	if got, err := DepartmentsOfMembers(f.ctx, db, nil, today); err != nil || len(got) != 0 {
		t.Fatalf("DepartmentsOfMembers without members = %v, %v", got, err)
	}
	if got, err := f.svc.MemberIDs(f.ctx, foot.ID, true); err != nil || !slices.Equal(got, sorted(a, b)) {
		t.Fatalf("MemberIDs subtree = %v, %v", got, err)
	}
	if got, err := f.svc.MemberIDs(f.ctx, foot.ID, false); err != nil || !slices.Equal(got, []string{b}) {
		t.Fatalf("MemberIDs = %v, %v", got, err)
	}
	for _, id := range []string{NewID(), "x"} {
		for _, subtree := range []bool{false, true} {
			if _, err := f.svc.MemberIDs(f.ctx, id, subtree); !errors.Is(err, ErrNotFound) {
				t.Errorf("MemberIDs(%s, %v): %v", id, subtree, err)
			}
		}
	}
	counts, err := f.svc.CurrentMembers(f.ctx)
	if err != nil || counts[u17.ID] != 1 || counts[tennis.ID] != 1 || counts[foot.ID] != 1 || counts[youth.ID] != 0 {
		t.Fatalf("CurrentMembers = %v, %v", counts, err)
	}
}

func sorted(ids ...string) []string {
	slices.Sort(ids)
	return ids
}

func TestExportOf(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	reha := f.dept("Rehasport", "")
	heart := f.dept("Herzgruppe", reha.ID)
	fee := f.fee(heart.ID, "Ermäßigt")
	m := f.member("2020-01-01", "")
	if _, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: heart.ID, FeeTypeID: fee.ID, StartedOn: "2021-01-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: reha.ID, StartedOn: "2027-01-01"}); err != nil {
		t.Fatal(err)
	}
	e, err := f.svc.ExportOf(f.ctx, m)
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Memberships) != 2 || e.Counts()["department_memberships"] != 2 {
		t.Fatalf("export %+v", e)
	}
	if got := e.Memberships[0]; got.Department != "Rehasport / Herzgruppe" || got.FeeType != "Ermäßigt" || got.StartedOn != "2021-01-01" || got.Status != StatusCurrent {
		t.Fatalf("first %+v", got)
	}
	if got := e.Memberships[1]; got.Department != "Rehasport" || got.FeeType != "" || got.Status != StatusFuture {
		t.Fatalf("second %+v", got)
	}
	for _, id := range []string{f.member("2020-01-01", ""), NewID()} {
		if e, err := f.svc.ExportOf(f.ctx, id); err != nil || e == nil || len(e.Memberships) != 0 {
			t.Fatalf("export without memberships: %+v, %v", e, err)
		}
	}
}

// Criterion 12: neither logs nor audit entries name members, departments
// or fee types; they hold ids and field names only.
func TestNoNamesInLogsAndAudit(t *testing.T) {
	var logs bytes.Buffer
	saved := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(saved) })

	f := newFixture(t, "2026-11-16")
	reha := f.dept("Rehasport", "")
	heart := f.dept("Herzgruppe", reha.ID)
	fee := f.fee(heart.ID, "Ermäßigt")
	m := f.member("2020-01-01", "")
	ms, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: heart.ID, FeeTypeID: fee.ID, StartedOn: "2021-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	other := f.fee(heart.ID, "Vollzahler")
	if _, err := f.svc.ChangeFee(f.ctx, testActor, everywhere, m, ms.ID, other.ID, "2027-01-01"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Update(f.ctx, testActor, heart.ID, DepartmentChanges{Name: ptr("Herzsport"), ParentID: ptr("")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateFeeType(f.ctx, testActor, other.ID, FeeTypeChanges{Name: ptr("Voll")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, ms.ID, MembershipChanges{StartedOn: ptr("2020-06-01")}); err != nil {
		t.Fatal(err)
	}
	_, _ = f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: heart.ID, StartedOn: "2019-01-01"})
	f.clk.set(t, "2031-01-01")
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, m, ms.ID, MembershipChanges{EndedOn: ptr("2026-12-31")}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.PurgeExpired(f.ctx); err != nil {
		t.Fatal(err)
	}

	names := []string{"Rehasport", "Herzgruppe", "Herzsport", "Ermäßigt", "Vollzahler", "Voll", "Erika", "Mustermann", "2021-01-01", "2020-06-01", "2027-01-01"}
	recs := f.records()
	if len(recs) < 8 {
		t.Fatalf("only %d entries", len(recs))
	}
	for _, r := range recs {
		text := r.Action + " " + r.Target.Type + "/" + r.Target.ID
		for k, v := range r.Details {
			text += " " + k + "=" + v
		}
		for _, n := range names {
			if strings.Contains(text, n) {
				t.Errorf("entry %q holds %q", text, n)
			}
		}
	}
	for _, n := range names {
		if strings.Contains(logs.String(), n) {
			t.Errorf("log holds %q", n)
		}
	}
}

// everywhere is the club-wide scope of the tests that do not test scopes.
var everywhere = access.Scope{All: true}
