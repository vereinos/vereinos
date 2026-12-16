package broadcast

import (
	"errors"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/groups"
)

// AC 5: a mandatory notice goes with core.mail.broadcast club-wide to any
// target, else only to a department that core.mail.broadcast and
// core.mail.mandatory both cover, with a basis.
func TestMandatoryRule(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	other := f.dept("Tennis", "")
	g, err := f.groups.Create(f.ctx, sender, groups.NewGroup{Name: "Vorstand", Kind: groups.KindManual})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.groups.AddMember(f.ctx, sender, g.ID, c.a); err != nil {
		t.Fatal(err)
	}
	both := access.Scope{Departments: []string{c.top, c.sub}}
	sub := access.Scope{Departments: []string{c.sub}}
	none := access.Scope{}
	const basis = "§ 9 Abteilungsordnung"
	for _, tc := range []struct {
		name    string
		sc, msc access.Scope
		t       Target
		basis   string
		err     error
		field   string
	}{
		{"club-wide to the club", everyone, none, Target{TargetClub, ""}, "", nil, ""},
		{"club-wide to a group", everyone, none, Target{TargetGroup, g.ID}, "", nil, ""},
		{"club-wide to a department", everyone, none, Target{TargetDepartment, c.top}, "", nil, ""},
		{"both rights to the department", both, both, Target{TargetDepartment, c.top}, basis, nil, ""},
		{"both rights to the sub-department", both, sub, Target{TargetDepartment, c.sub}, basis, nil, ""},
		{"both rights without basis", both, both, Target{TargetDepartment, c.top}, "  ", nil, "basis"},
		{"both rights to a group", both, both, Target{TargetGroup, g.ID}, basis, ErrMandatoryScoped, ""},
		{"both rights to the club", both, both, Target{TargetClub, ""}, basis, ErrMandatoryScoped, ""},
		{"both rights to a department outside", both, both, Target{TargetDepartment, other}, basis, ErrMandatoryScoped, ""},
		{"mandatory covers only the sub-department", both, sub, Target{TargetDepartment, c.top}, basis, ErrMandatoryScoped, ""},
		{"broadcast covers only the sub-department", sub, both, Target{TargetDepartment, c.top}, basis, ErrMandatoryScoped, ""},
		{"without core.mail.mandatory", both, none, Target{TargetDepartment, c.top}, basis, ErrMandatoryScoped, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := MandatoryAllowed(tc.sc, tc.msc, tc.t); got != (tc.err == nil) {
				t.Fatalf("MandatoryAllowed = %v", got)
			}
			_, err := f.svc.Preview(f.ctx, tc.sc, tc.msc, tc.t, true)
			if !errors.Is(err, tc.err) {
				t.Fatalf("preview: %v", err)
			}
			// Each case its own sender: five runs per account and day.
			by := sender
			by.ID = "acc-" + tc.name
			id, err := f.svc.Create(f.ctx, by, tc.sc, tc.msc, NewRun{Target: tc.t, Subject: "Einladung", Text: "Hallo", Lang: "de", Mandatory: true, Basis: tc.basis})
			switch {
			case tc.field != "":
				var verr *ValidationError
				if !errors.As(err, &verr) || verr.Fields[tc.field] != CodeRequired {
					t.Fatalf("create: %v", err)
				}
				return
			case !errors.Is(err, tc.err):
				t.Fatalf("create: %v", err)
			case err != nil:
				return
			}
			f.drain(f.svc)
			if r := f.run(id); !r.Mandatory || r.SkippedObjection != 0 || r.Status != StatusDone {
				t.Fatalf("run = %+v", r)
			}
			var rec map[string]string
			for _, e := range entries(t, f, ActionBroadcast) {
				if e.Target.ID == id {
					rec = e.Details
				}
			}
			if rec["mandatory"] != "true" || rec["basis"] != tc.basis {
				t.Fatalf("audit = %v", rec)
			}
		})
	}
	// Within the scope the objection of Dora (Jugend) does not count.
	if n := sentTo(f, "dora@example.net"); n == 0 {
		t.Fatal("the member who objected got no mandatory notice within the scope")
	}
	// Sent to a department, the footer names the department rules too.
	department := false
	for _, m := range f.box.mails() {
		department = department || (m.msg.To == "dora@example.net" && strings.Contains(m.msg.Text, "nach Satzung oder Abteilungsordnung"))
	}
	if !department {
		t.Error("no mandatory notice to a department with the footer of a department")
	}
}

// AC 5 and 6 over HTTP: targets say where a mandatory notice may go; a
// failed check of core.mail.mandatory counts as none (403).
func TestHTTPMandatoryScoped(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	f.dept("Tennis", "")
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	sub := access.Scope{Departments: []string{c.sub}}
	caller := func(per map[access.Right]access.Scope, errs map[access.Right]error) api {
		return f.api(auth{p: access.Principal{ID: sender.ID, Fresh: true}, per: per, errs: errs})
	}
	for _, tc := range []struct {
		name string
		a    api
		want string
		// mandatory of Fußball and Fußball / Jugend.
		top, sub bool
	}{
		{"club-wide", caller(map[access.Right]access.Scope{access.MailBroadcast: everyone}, nil), "club", true, true},
		{"both rights", caller(map[access.Right]access.Scope{access.MailBroadcast: scoped, access.MailMandatory: scoped}, nil), "departments", true, true},
		{"mandatory for the sub-department", caller(map[access.Right]access.Scope{access.MailBroadcast: scoped, access.MailMandatory: sub}, nil), "departments", false, true},
		{"broadcast only", caller(map[access.Right]access.Scope{access.MailBroadcast: scoped}, nil), "none", false, false},
		{"check fails", caller(map[access.Right]access.Scope{access.MailBroadcast: scoped, access.MailMandatory: scoped},
			map[access.Right]error{access.MailMandatory: errors.New("db down")}), "none", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, body := tc.a.do("GET", Prefix+"/targets", nil)
			if status != 200 || body["mandatory"] != tc.want {
				t.Fatalf("targets: %d %v", status, body)
			}
			got := map[string]bool{}
			for _, d := range body["departments"].([]any) {
				d := d.(map[string]any)
				got[d["name"].(string)] = d["mandatory"].(bool)
			}
			if got["Fußball"] != tc.top || got["Fußball / Jugend"] != tc.sub {
				t.Fatalf("departments: %v", body["departments"])
			}
			run := map[string]any{"target": map[string]string{"kind": "department", "id": c.top}, "subject": "s", "text": "t", "lang": "de",
				"mandatory": true, "basis": "§ 9 Abteilungsordnung"}
			status, body = tc.a.do("POST", Prefix+"/preview", map[string]any{"target": run["target"], "mandatory": true})
			if (status == 200) != tc.top {
				t.Fatalf("preview: %d %v", status, body)
			}
			if !tc.top {
				rights, _ := body["rights"].([]any)
				if status != 403 || body["error"] != "forbidden" || len(rights) != 1 || rights[0] != string(access.MailMandatory) {
					t.Fatalf("preview: %d %v", status, body)
				}
			}
		})
	}
	// Without basis within the scope: 400 fields.basis.
	a := caller(map[access.Right]access.Scope{access.MailBroadcast: scoped, access.MailMandatory: scoped}, nil)
	status, body := a.do("POST", Prefix, map[string]any{"target": map[string]string{"kind": "department", "id": c.top}, "subject": "s", "text": "t", "lang": "de", "mandatory": true})
	if fields, _ := body["fields"].(map[string]any); status != 400 || fields["basis"] != CodeRequired {
		t.Fatalf("without basis: %d %v", status, body)
	}
	status, body = a.do("POST", Prefix, map[string]any{"target": map[string]string{"kind": "department", "id": c.top}, "subject": "s", "text": "t", "lang": "de",
		"mandatory": true, "basis": "§ 9 Abteilungsordnung"})
	if status != 202 {
		t.Fatalf("with basis: %d %v", status, body)
	}
	es := entries(t, f, ActionBroadcast)
	if len(es) != 1 || es[0].Details["basis"] != "§ 9 Abteilungsordnung" || es[0].Details["mandatory"] != "true" {
		t.Fatalf("audit = %+v", es)
	}
}

// AC 3: the register says what the caller may do with the objection of a
// member: set it with core.members.write covering the member (with or
// without account), withdraw it club-wide and only if the club recorded it.
func TestHTTPObjectionAbilities(t *testing.T) {
	f := newFixture(t)
	c := f.club()
	other := f.dept("Tennis", "")
	outside := f.member("Olga", "olga@example.net", "")
	f.join(outside, other)
	if _, err := f.st.DB().Exec(`INSERT INTO accounts (id, display_name, member_id, created_at) VALUES ('00000000-0000-4000-8000-0000000000aa', 'Anna', ?, '2026-01-01T00:00:00Z')`, c.a); err != nil {
		t.Fatal(err)
	}
	scoped := access.Scope{Departments: []string{c.top, c.sub}}
	as := func(read, write *access.Scope) api {
		per := map[access.Right]access.Scope{}
		if read != nil {
			per[access.MembersRead] = *read
		}
		if write != nil {
			per[access.MembersWrite] = *write
		}
		return f.api(auth{p: access.Principal{ID: "acc-reader"}, per: per})
	}
	f.object(c.b)
	if _, err := f.svc.Object(f.ctx, unsubscriber, outside, SourceLink); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name                      string
		a                         api
		member                    string
		set, withdraw, hasAccount bool
	}{
		{"scoped writer, member with account", as(&scoped, &scoped), c.a, true, false, true},
		{"scoped writer, objection of the club", as(&scoped, &scoped), c.b, true, false, false},
		{"reader only", as(&scoped, nil), c.a, false, false, false},
		{"club-wide reader, scoped writer, member outside", as(&everyone, &scoped), outside, false, false, false},
		{"club-wide writer, objection of the club", as(&everyone, &everyone), c.b, true, true, false},
		{"club-wide writer, objection by link", as(&everyone, &everyone), outside, true, false, false},
		{"club-wide writer, no objection", as(&everyone, &everyone), c.a, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, body := tc.a.do("GET", ObjectionsPrefix+"/"+tc.member, nil)
			if status != 200 || body["can_set"] != tc.set || body["can_withdraw"] != tc.withdraw || body["has_account"] != tc.hasAccount {
				t.Fatalf("%d %v", status, body)
			}
		})
	}
	// A failed check of core.members.write offers nothing.
	a := f.api(auth{p: access.Principal{ID: "acc-reader"}, per: map[access.Right]access.Scope{access.MembersRead: everyone, access.MembersWrite: everyone},
		errs: map[access.Right]error{access.MembersWrite: errors.New("db down")}})
	if status, body := a.do("GET", ObjectionsPrefix+"/"+c.b, nil); status != 200 || body["can_set"] != false || body["can_withdraw"] != false {
		t.Fatalf("failed check: %d %v", status, body)
	}
}
