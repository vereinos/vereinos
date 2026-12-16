package broadcast

import (
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// AC 6: the club records an objection within the scope and withdraws
// only its own, club-wide and freshly confirmed; a member with an
// objection of the club gets no club mail.
func TestHTTPAdminObjection(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	other := f.dept("Tennis", "")
	outside := f.member("Olga", "olga@example.net", "")
	f.join(outside, other)
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	writer := func(sc access.Scope, isFresh bool) api {
		return f.api(auth{p: access.Principal{ID: "acc-writer", Fresh: isFresh}, sc: sc})
	}

	id := f.create(everyone, Target{TargetDepartment, c.top})
	status, body := writer(scoped, false).do("PUT", ObjectionsPrefix+"/"+c.a, nil)
	if status != 200 || body["source"] != SourceAdmin || body["since"] == nil {
		t.Fatalf("PUT within the scope: %d %v", status, body)
	}
	if status, _ := writer(scoped, false).do("PUT", ObjectionsPrefix+"/"+outside, nil); status != 404 {
		t.Fatalf("PUT outside the scope: %d", status)
	}
	if status, body := f.api(auth{err: access.Forbidden(access.MembersWrite)}).do("PUT", ObjectionsPrefix+"/"+c.a, nil); status != 403 || body["error"] != "forbidden" {
		t.Fatalf("PUT without the right: %d %v", status, body)
	}
	if status, _ := writer(everyone, false).do("PUT", ObjectionsPrefix+"/00000000-0000-4000-8000-000000000000", nil); status != 404 {
		t.Fatalf("PUT unknown member: %d", status)
	}
	es := entries(t, f, ActionObjection)
	if len(es) != 2 || es[0].Target.ID != c.a || es[0].Details["source"] != SourceAdmin || es[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: "acc-writer"}) {
		t.Fatalf("audit = %+v", es)
	}
	// An objection of the member itself stays as it is.
	if _, err := f.svc.Object(f.ctx, unsubscriber, c.b, SourceLink); err != nil {
		t.Fatal(err)
	}
	if status, body := writer(scoped, false).do("PUT", ObjectionsPrefix+"/"+c.b, nil); status != 200 || body["source"] != SourceLink {
		t.Fatalf("PUT over link: %d %v", status, body)
	}

	// Anna gets no club mail any more.
	f.drain(f.svc)
	if n := sentTo(f, "anna@example.net"); n != 0 || f.run(id).SkippedObjection != 3 {
		t.Fatalf("anna got %d mails, run %+v", n, f.run(id))
	}

	if status, body := writer(scoped, true).do("DELETE", ObjectionsPrefix+"/"+c.a, nil); status != 403 || body["error"] != "forbidden" {
		t.Fatalf("DELETE with a scope: %d %v", status, body)
	}
	if status, body := writer(everyone, false).do("DELETE", ObjectionsPrefix+"/"+c.a, nil); status != 403 || body["error"] != "reauth_required" {
		t.Fatalf("DELETE not fresh: %d %v", status, body)
	}
	if status, body := writer(everyone, true).do("DELETE", ObjectionsPrefix+"/"+c.b, nil); status != 409 || body["error"] != "not_admin_source" {
		t.Fatalf("DELETE of link: %d %v", status, body)
	}
	if _, err := f.svc.Object(f.ctx, sender, outside, SourceSelf); err != nil {
		t.Fatal(err)
	}
	if status, body := writer(everyone, true).do("DELETE", ObjectionsPrefix+"/"+outside, nil); status != 409 || body["error"] != "not_admin_source" {
		t.Fatalf("DELETE of self: %d %v", status, body)
	}
	if len(entries(t, f, ActionObjectionWithdrawn)) != 0 {
		t.Fatal("a refused DELETE was recorded")
	}
	if status, _ := writer(everyone, true).do("DELETE", ObjectionsPrefix+"/"+c.a, nil); status != 204 {
		t.Fatalf("DELETE of admin: %d", status)
	}
	if o, err := f.svc.ObjectionOf(f.ctx, c.a); err != nil || o != nil {
		t.Fatalf("after DELETE: %v %v", o, err)
	}
	w := entries(t, f, ActionObjectionWithdrawn)
	if len(w) != 1 || w[0].Details["by"] != "admin" || w[0].Target != (audit.Target{Type: "member", ID: c.a}) {
		t.Fatalf("withdrawn = %+v", w)
	}
	if status, _ := writer(everyone, true).do("DELETE", ObjectionsPrefix+"/"+c.a, nil); status != 204 || len(entries(t, f, ActionObjectionWithdrawn)) != 1 {
		t.Fatalf("DELETE without objection: %d", status)
	}
	if o, _ := f.svc.ObjectionOf(f.ctx, c.b); o == nil || o.Source != SourceLink {
		t.Fatalf("objection by link changed: %+v", o)
	}
}
