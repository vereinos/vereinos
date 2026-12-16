package main

import (
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/broadcast"
	"github.com/vereinos/vereinos/core/internal/groups"
)

// A role with core.mail.broadcast can be assigned for a department; its
// holder reaches that department and its sub-departments, nothing else
// and no group. Without the right the API answers 403, the unsubscribe
// link needs no session (K5-ii-a, AC 2).
func TestBroadcastWiring(t *testing.T) {
	e := newScopeEnv(t)
	e.role("rundmail", access.MailBroadcast)
	e.admin.want(e.admin.do("PUT", e.scopedPath("rundmail", e.leadID, e.fb), nil), http.StatusNoContent)
	e.role("gruppen", access.MembersRead, access.GroupsRead)
	e.admin.want(e.admin.do("PUT", e.scopedPath("gruppen", e.leadID, e.fb), nil), http.StatusBadRequest)
	g := e.admin.want(e.admin.do("POST", groups.Prefix, map[string]any{"name": "Vorstand", "kind": "manual"}), http.StatusCreated).str("id")
	lead := e.lead

	r := lead.want(lead.do("GET", broadcast.Prefix+"/targets", nil), http.StatusOK)
	if got, want := ids(r, "departments"), sorted(e.fb, e.jugend); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("targets of the lead = %v", r.body)
	}
	if got := ids(r, "groups"); len(got) != 0 {
		t.Fatalf("groups for a scope: %v", got)
	}
	r = lead.want(lead.do("POST", broadcast.Prefix+"/preview", map[string]any{"target": map[string]string{"kind": "department", "id": e.fb}}), http.StatusOK)
	if r.body["recipients"] != 0.0 || r.body["no_address"] != 3.0 {
		t.Fatalf("preview of Fußball = %v", r.body)
	}
	for _, target := range []map[string]string{{"kind": "department", "id": e.tennis}, {"kind": "group", "id": g}, {"kind": "department", "id": "00000000-0000-4000-8000-0000000000ff"}} {
		lead.want(lead.do("POST", broadcast.Prefix+"/preview", map[string]any{"target": target}), http.StatusNotFound)
	}
	e.admin.want(e.admin.do("POST", broadcast.Prefix+"/preview", map[string]any{"target": map[string]string{"kind": "group", "id": g}}), http.StatusOK)
	r = e.admin.want(e.admin.do("GET", broadcast.Prefix+"/targets", nil), http.StatusOK)
	if len(ids(r, "departments")) != 3 || len(ids(r, "groups")) != 1 {
		t.Fatalf("targets of the admin = %v", r.body)
	}
	// Without a mailbox nothing is queued.
	r = lead.do("POST", broadcast.Prefix, map[string]any{"target": map[string]string{"kind": "department", "id": e.fb}, "subject": "s", "text": "t", "lang": "de"})
	if r.status != http.StatusConflict || r.body["error"] != "not_configured" {
		t.Fatalf("create without mailbox = %d %v", r.status, r.body)
	}
	lead.want(lead.do("GET", broadcast.Prefix, nil), http.StatusOK)

	other, _, _ := e.account("Otto")
	other.want(other.do("GET", broadcast.Prefix, nil), http.StatusForbidden)
	anon := newBrowser(t, e.h)
	anon.want(anon.do("GET", broadcast.Prefix, nil), http.StatusUnauthorized)
	anon.want(anon.do("POST", broadcast.UnsubscribePath, map[string]string{"token": "x"}), http.StatusNoContent)
	anon.want(anon.do("POST", broadcast.UnsubscribePath+"/"+e.c.broadcast.Token(e.mFB), nil), http.StatusNoContent)
	if o, err := e.c.broadcast.ObjectionOf(t.Context(), e.mFB); err != nil || o == nil {
		t.Fatalf("objection = %v, %v", o, err)
	}
	// K5-ii-b: a mandatory notice needs the right club-wide; the objection
	// shows at the member with core.members.read; the own objection needs
	// a session.
	r = lead.do("POST", broadcast.Prefix+"/preview", map[string]any{"target": map[string]string{"kind": "department", "id": e.fb}, "mandatory": true})
	if r.status != http.StatusForbidden {
		t.Fatalf("mandatory with a scope = %d %v", r.status, r.body)
	}
	e.admin.want(e.admin.do("POST", broadcast.Prefix+"/preview", map[string]any{"target": map[string]string{"kind": "club"}, "mandatory": true}), http.StatusOK)
	if r := e.admin.want(e.admin.do("GET", broadcast.ObjectionsPrefix+"/"+e.mFB, nil), http.StatusOK); r.body["objection"].(map[string]any)["source"] != "link" {
		t.Fatalf("objection at the member = %v", r.body)
	}
	// K5-ii-d: with core.mail.mandatory for the same department the lead
	// may preview a mandatory notice to it, never to the club.
	r = lead.want(lead.do("GET", broadcast.Prefix+"/targets", nil), http.StatusOK)
	if r.body["mandatory"] != "none" {
		t.Fatalf("mandatory without the right = %v", r.body["mandatory"])
	}
	e.role("pflicht", access.MailMandatory)
	e.admin.want(e.admin.do("PUT", e.scopedPath("pflicht", e.leadID, e.fb), nil), http.StatusNoContent)
	r = lead.want(lead.do("GET", broadcast.Prefix+"/targets", nil), http.StatusOK)
	if r.body["mandatory"] != "departments" {
		t.Fatalf("mandatory with the right = %v", r.body["mandatory"])
	}
	lead.want(lead.do("POST", broadcast.Prefix+"/preview", map[string]any{"target": map[string]string{"kind": "department", "id": e.fb}, "mandatory": true}), http.StatusOK)
	lead.want(lead.do("POST", broadcast.Prefix+"/preview", map[string]any{"target": map[string]string{"kind": "club"}, "mandatory": true}), http.StatusForbidden)
	// The lead reads members within the scope only.
	lead.want(lead.do("GET", broadcast.ObjectionsPrefix+"/"+e.mFB, nil), http.StatusOK)
	lead.want(lead.do("GET", broadcast.ObjectionsPrefix+"/"+e.mTennis, nil), http.StatusNotFound)
	other.want(other.do("GET", broadcast.ObjectionsPrefix+"/"+e.mFB, nil), http.StatusForbidden)
	anon.want(anon.do("GET", broadcast.MyObjectionPath, nil), http.StatusUnauthorized)
}
