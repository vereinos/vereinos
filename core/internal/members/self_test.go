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

// fakeLink binds an account once, like auth.Service.LinkMemberTx: a
// second call for the same account returns ErrAccountHasMember.
type fakeLink struct {
	linked map[string]string // account → member
	calls  []string
}

func (f *fakeLink) link(_ context.Context, tx *sql.Tx, by audit.Actor, accountID, memberID string) error {
	if tx == nil {
		return errors.New("no transaction")
	}
	f.calls = append(f.calls, by.ID+" "+accountID)
	if _, ok := f.linked[accountID]; ok {
		return fmt.Errorf("link: %w", ErrAccountHasMember)
	}
	f.linked[accountID] = memberID
	return nil
}

func memberCount(t *testing.T, svc *Service) int {
	t.Helper()
	var n int
	if err := svc.st.DB().QueryRow(`SELECT COUNT(*) FROM members`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateSelfAPI(t *testing.T) {
	a := newAPI(t)
	link := &fakeLink{linked: map[string]string{}}
	a.svc.SetLinkAccount(link.link)

	rec := a.do("POST", Prefix+"/self", `{"given_name":"Erika","family_name":"Mustermann","joined_on":"2020-01-01"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create self: %d %s", rec.Code, rec.Body)
	}
	created := decodeBody[map[string]any](t, rec)
	id, _ := created["id"].(string)
	if link.linked["p1"] != id || rec.Header().Get("Location") != Prefix+"/"+id {
		t.Fatalf("linked %v, id %q, Location %q", link.linked, id, rec.Header().Get("Location"))
	}
	if !slices.Equal(a.auth.rights, []access.Right{access.MembersWrite}) {
		t.Errorf("rights asked = %v", a.auth.rights)
	}
	if got := records(t, a.svc); len(got) != 1 || !strings.Contains(got[0], "user/p1 member.create member/"+id) {
		t.Errorf("records = %v", got)
	}

	// The account has a member now: the hook refuses, nothing stays.
	rec = a.do("POST", Prefix+"/self", `{"given_name":"Erika","family_name":"Mustermann","joined_on":"2020-01-01"}`)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `{"error":"account_has_member"}`) {
		t.Fatalf("second: %d %s", rec.Code, rec.Body)
	}
	if n := memberCount(t, a.svc); n != 1 {
		t.Errorf("members after the refused call = %d, want 1 (rollback)", n)
	}
	if got := records(t, a.svc); len(got) != 1 {
		t.Errorf("records after the refused call = %v", got)
	}

	for _, tc := range []struct {
		name, body, header string
		status             int
		want               string
	}{
		{"invalid date", `{"given_name":"Erika","family_name":"M","joined_on":"2020-02-30"}`, "", 400, `"fields":{"joined_on":"invalid_date"}`},
		{"no names", `{"given_name":"","family_name":"","joined_on":""}`, "", 400, `"given_name":"required"`},
		{"account from the body", `{"given_name":"E","family_name":"M","joined_on":"2020-01-01","account_id":"p2"}`, "", 400, `{"error":"invalid_body"}`},
		{"bearer token", `{"given_name":"E","family_name":"M","joined_on":"2020-01-01"}`, "Bearer abc", 403, `{"error":"session_required"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(link.calls)
			rec := a.doWith("POST", Prefix+"/self", tc.body, tc.header)
			if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.want)
			}
			if len(link.calls) != before {
				t.Errorf("hook called: %v", link.calls)
			}
		})
	}
	if n := memberCount(t, a.svc); n != 1 {
		t.Errorf("members = %d, want 1", n)
	}
}

func TestCreateSelfForbidden(t *testing.T) {
	a := newAPI(t)
	link := &fakeLink{linked: map[string]string{}}
	a.svc.SetLinkAccount(link.link)
	a.auth.err = access.Forbidden(access.MembersWrite)
	rec := a.do("POST", Prefix+"/self", `{"given_name":"E","family_name":"M","joined_on":"2020-01-01"}`)
	if rec.Code != http.StatusForbidden || len(link.calls) != 0 || memberCount(t, a.svc) != 0 {
		t.Fatalf("%d %s, calls %v", rec.Code, rec.Body, link.calls)
	}
}

func TestCreateSelfNeedsHook(t *testing.T) {
	svc, _, _ := newService(t, 3, "2026-05-01")
	nm := NewMember{GivenName: "E", FamilyName: "M", JoinedOn: "2020-01-01"}
	by := audit.Actor{Type: audit.ActorUser, ID: "p1"}
	if _, err := svc.CreateSelf(context.Background(), by, "p1", nm); err == nil {
		t.Fatal("CreateSelf without hook succeeded")
	}
	svc.SetLinkAccount((&fakeLink{linked: map[string]string{}}).link)
	if _, err := svc.CreateSelf(context.Background(), by, "", nm); err == nil {
		t.Fatal("CreateSelf without account succeeded")
	}
	if n := memberCount(t, svc); n != 0 {
		t.Errorf("members = %d", n)
	}
}
