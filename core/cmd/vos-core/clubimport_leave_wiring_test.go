package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/clubimport"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/roles"
)

// importAs previews file as b and imports it with the digest of the
// preview; it returns the answer of the import.
func (e *leaveEnv) importAs(b *browser, file string) reply {
	e.t.Helper()
	post := func(path string, fields map[string]string) reply {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		for k, v := range fields {
			_ = mw.WriteField(k, v)
		}
		fw, _ := mw.CreateFormFile("file", "mitglieder.csv")
		_, _ = fw.Write([]byte(file))
		_ = mw.Close()
		req := httptest.NewRequest("POST", path, &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("Origin", b.origin)
		b.addr++
		req.RemoteAddr = fmt.Sprintf("192.0.2.%d:50000", b.addr%250+1)
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
		rec := httptest.NewRecorder()
		e.h.ServeHTTP(rec, req)
		r := reply{status: rec.Code}
		_ = json.Unmarshal(rec.Body.Bytes(), &r.body)
		return r
	}
	p := post(clubimport.Prefix+"/members/preview", nil)
	if p.status != http.StatusOK {
		e.t.Fatalf("preview: %d %v", p.status, p.body)
	}
	return post(clubimport.Prefix+"/members", map[string]string{"digest": p.str("digest")})
}

func (e *leaveEnv) importEntries() int {
	e.t.Helper()
	recs, err := e.c.audit.List(context.Background(), audit.Filter{Action: clubimport.ActionMembers, Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	return len(recs)
}

// A leaving date in an import passes the real leave guard: someone who
// may not withdraw the roles of the member's account gets 403, the last
// effective administrator 409 last_admin, and nothing of the file is
// imported; who may, records the leaving and the account is locked
// (acceptance 6, 7).
func TestClubImportLeaveGuard(t *testing.T) {
	e := newLeaveEnv(t)
	e.role("mitglieder", access.MembersRead, access.MembersWrite)
	mgr, _, _ := e.account("Mara", "mitglieder")
	anna, annaID, annaMember := e.account("Anna", roles.AdminRole)
	_, paulID, paulMember := e.account("Paul")
	if err := e.c.roles.UnassignAs(context.Background(), audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	// Anna is the last effective administrator now; the setup account
	// holds no role.
	leaveOf := func(memberID, given string) string {
		return "id;Vorname;Nachname;Eintritt;Austritt\n" + memberID + ";" + given + ";X;2020-01-01;" + day(0) + "\n;Neu;Muster;2024-01-01;\n"
	}
	unchanged := func() {
		t.Helper()
		list, err := e.c.members.List(context.Background(), members.ListOptions{Status: members.StatusAll})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range list {
			if m.GivenName == "Neu" || m.LeftOn != "" {
				t.Fatalf("refused import changed the register: %+v", m)
			}
		}
		if e.leaveEntries() != 0 || e.importEntries() != 0 {
			t.Fatal("refused import recorded entries")
		}
	}

	if r := e.importAs(mgr, leaveOf(annaMember, "Anna")); r.status != http.StatusForbidden || r.str("error") != "forbidden" {
		t.Fatalf("leave of an admin by a member manager: %d %v", r.status, r.body)
	}
	unchanged()
	if r := e.importAs(anna, leaveOf(annaMember, "Anna")); r.status != http.StatusConflict || r.str("error") != "last_admin" {
		t.Fatalf("leave of the last admin: %d %v", r.status, r.body)
	}
	unchanged()
	if !e.active(annaID) || !slices.Equal(e.rolesOf(annaID), []string{roles.AdminRole}) {
		t.Fatal("last admin lost access")
	}

	r := e.importAs(mgr, leaveOf(paulMember, "Paul"))
	if r.status != http.StatusOK || r.body["created"] != float64(1) || r.body["updated"] != float64(1) {
		t.Fatalf("leave of an account without roles: %d %v", r.status, r.body)
	}
	if e.leftOn(paulMember) != day(0) || e.active(paulID) {
		t.Fatalf("after the import: left_on %q, account active %v", e.leftOn(paulMember), e.active(paulID))
	}
}
