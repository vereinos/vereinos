package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

var userActor = audit.Actor{Type: audit.ActorUser, ID: "acc-1"}

// EraseNow erases active and left members alike: the prepare hook runs
// first, the hook in the transaction while the row still exists, and
// member.erase records reason and actor.
func TestEraseNow(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	active := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	left := mustCreate(t, svc, "Max", "Mustermann", "2020-01-01")
	mustLeave(t, svc, left.ID, "2026-03-01")
	var steps []string
	svc.SetPrepareEraseNow(func(_ context.Context, by audit.Actor, id string) error {
		steps = append(steps, "prepare "+by.ID+" "+id)
		return nil
	})
	svc.SetBeforeEraseNow(func(ctx context.Context, tx *sql.Tx, by audit.Actor, id, reason string) (string, error) {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM members WHERE id = ?`, id).Scan(&n); err != nil || n != 1 {
			t.Errorf("hook for %s: %d rows, %v", id, n, err)
		}
		steps = append(steps, "tx "+by.ID+" "+id+" "+reason)
		return "ref-" + id, nil
	})
	for _, tc := range []struct {
		m      Member
		by     audit.Actor
		reason string
	}{
		{active, userActor, EraseReasonRequest},
		{left, audit.Actor{Type: audit.ActorSystem, ID: "erasure"}, EraseReasonRestore},
	} {
		steps = nil
		ref, err := svc.EraseNow(ctx, tc.by, tc.m.ID, tc.reason)
		if err != nil || ref != "ref-"+tc.m.ID {
			t.Fatalf("EraseNow(%s) = %q, %v", tc.m.ID, ref, err)
		}
		if want := []string{"prepare " + tc.by.ID + " " + tc.m.ID, "tx " + tc.by.ID + " " + tc.m.ID + " " + tc.reason}; !slices.Equal(steps, want) {
			t.Fatalf("steps = %q, want %q", steps, want)
		}
		if _, err := svc.Get(ctx, tc.m.ID); !errors.Is(err, ErrNotFound) {
			t.Fatalf("member after EraseNow: %v", err)
		}
	}
	got := records(t, svc)
	want := []string{
		"user/acc-1 member.erase member/" + active.ID + " map[reason:request]",
		"system/erasure member.erase member/" + left.ID + " map[reason:restore]",
	}
	if !slices.Equal(got[len(got)-2:], want) {
		t.Fatalf("entries = %q, want %q at the end", got, want)
	}
}

// A refusing prepare hook or a failing hook in the transaction keeps the
// member and records nothing; unknown members and reasons are refused
// before any hook.
func TestEraseNowRefused(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	before := records(t, svc)
	ran := 0
	prepareErr, txErr := error(nil), error(nil)
	svc.SetPrepareEraseNow(func(context.Context, audit.Actor, string) error { ran++; return prepareErr })
	svc.SetBeforeEraseNow(func(ctx context.Context, tx *sql.Tx, _ audit.Actor, id, _ string) (string, error) {
		if _, err := tx.ExecContext(ctx, `UPDATE members SET given_name = 'Changed' WHERE id = ?`, id); err != nil {
			return "", err
		}
		return "", txErr
	})
	for _, tc := range []struct {
		name    string
		id      string
		reason  string
		prepare error
		tx      error
		want    error
		ran     int
	}{
		{"self", m.ID, EraseReasonRequest, fmt.Errorf("%w: own account", ErrSelf), nil, ErrSelf, 1},
		{"last admin", m.ID, EraseReasonRequest, ErrLastAdmin, nil, ErrLastAdmin, 1},
		{"forbidden", m.ID, EraseReasonRequest, access.ErrForbidden, nil, access.ErrForbidden, 1},
		{"enqueue fails", m.ID, EraseReasonRequest, nil, errors.New("enqueue failed"), nil, 1},
		{"unknown", newID(), EraseReasonRequest, nil, nil, ErrNotFound, 0},
		{"malformed id", "x", EraseReasonRequest, nil, nil, ErrNotFound, 0},
		{"unknown reason", m.ID, "retention", nil, nil, nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ran, prepareErr, txErr = 0, tc.prepare, tc.tx
			_, err := svc.EraseNow(ctx, userActor, tc.id, tc.reason)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("EraseNow = %v, want %v", err, tc.want)
			}
			if ran != tc.ran {
				t.Fatalf("prepare ran %d times, want %d", ran, tc.ran)
			}
			got, err := svc.Get(ctx, m.ID)
			if err != nil || got.GivenName != "Erika" {
				t.Fatalf("member after refused EraseNow: %+v, %v", got, err)
			}
			if after := records(t, svc); !slices.Equal(after, before) {
				t.Fatalf("refused EraseNow recorded %q", after[len(before):])
			}
		})
	}
}

func TestErasePreview(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-05-01")
	m := mustCreate(t, svc, "Erika", "Mustermann", "2020-01-01")
	if p, err := svc.ErasePreview(ctx, m.ID); err != nil || p.Account || p.Modules == nil || len(p.Modules) != 0 {
		t.Fatalf("preview without hook = %+v, %v", p, err)
	}
	svc.SetErasePreview(func(_ context.Context, id string) (ErasePreview, error) {
		return ErasePreview{Account: true, Modules: []string{"chat", "imkerei"}}, nil
	})
	if p, err := svc.ErasePreview(ctx, m.ID); err != nil || !p.Account || !slices.Equal(p.Modules, []string{"chat", "imkerei"}) {
		t.Fatalf("preview = %+v, %v", p, err)
	}
	if _, err := svc.ErasePreview(ctx, newID()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("preview of an unknown member: %v", err)
	}
}

// The API: privacy.manage only (TestAPIAsksForTheRightRight), a fresh
// session for erasing, the errors of the prepare hook as 409 and 403.
func TestAPIErase(t *testing.T) {
	a := newAPI(t)
	m := mustCreate(t, a.svc, "Erika", "Mustermann", "2020-01-01")
	var prepareErr error
	a.svc.SetPrepareEraseNow(func(context.Context, audit.Actor, string) error { return prepareErr })
	a.svc.SetBeforeEraseNow(func(context.Context, *sql.Tx, audit.Actor, string, string) (string, error) { return "e-1", nil })
	a.svc.SetErasePreview(func(context.Context, string) (ErasePreview, error) {
		return ErasePreview{Account: true, Modules: []string{"imkerei"}}, nil
	})
	path := Prefix + "/" + m.ID + "/erase"

	rec := a.do("GET", path+"-preview", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"account":true,"modules":["imkerei"]}` {
		t.Fatalf("preview = %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "Erika") {
		t.Fatal("the preview names the member")
	}
	if rec := a.do("POST", path, ""); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `"reauth_required"`) {
		t.Fatalf("erase without a fresh session = %d %s", rec.Code, rec.Body)
	}
	a.auth.principal.Fresh = true
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("%w: x", ErrSelf), http.StatusConflict, "self"},
		{fmt.Errorf("%w: x", ErrLastAdmin), http.StatusConflict, "last_admin"},
		{fmt.Errorf("guard: %w", access.ErrForbidden), http.StatusForbidden, "forbidden"},
	} {
		prepareErr = tc.err
		if rec := a.do("POST", path, ""); rec.Code != tc.status || !strings.Contains(rec.Body.String(), `"`+tc.code+`"`) {
			t.Fatalf("erase with %v = %d %s", tc.err, rec.Code, rec.Body)
		}
	}
	if _, err := a.svc.Get(t.Context(), m.ID); err != nil {
		t.Fatalf("member after refused erasures: %v", err)
	}
	prepareErr = nil
	if rec := a.do("POST", Prefix+"/"+newID()+"/erase", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("erase of an unknown member = %d", rec.Code)
	}
	if rec := a.do("POST", path, ""); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != `{"erasure":"e-1"}` {
		t.Fatalf("erase = %d %s", rec.Code, rec.Body)
	}
	if _, err := a.svc.Get(t.Context(), m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("member after erase: %v", err)
	}
	wantRecords(t, a.svc,
		"user/test-admin member.create member/"+m.ID+" map[]",
		"user/p1 member.erase member/"+m.ID+" map[reason:request]")
}
