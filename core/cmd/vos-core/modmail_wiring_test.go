package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modmail"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// Through the real core: the back channel takes module mail with
// core.mail.send and answers its status; the main handler serves neither.
func TestModmailWiring(t *testing.T) {
	overBoth(t, testModmailWiring)
}

func testModmailWiring(t *testing.T, f *backFixture) {
	ctx := context.Background()
	m := moduleManifest("imkerei")
	m.Permissions = append(m.Permissions, manifest.MailSend)
	m.Provides.Mail = []manifest.MailKind{{Kind: "swarm-alert", Name: map[string]string{"de": "Schwarmmeldung", "en": "Swarm alert"}}}
	secret, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf("imkerei")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	f.secrets["imkerei"] = secret
	const member = "00000000-0000-4000-8000-0000000000a1"
	if _, err := f.c.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
		VALUES (?, 'Anna', 'Muster', '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, member); err != nil {
		t.Fatal(err)
	}
	to := `{"to":{"member":"` + f.c.oidc.MemberPseudonym("imkerei", member) + `"},"subject":{"de":"Betreff"},"text":{"de":"Text"},`
	if r := f.over("imkerei", "POST", modmail.ModulePath, strings.NewReader(to+`"key":"k0","kind":"newsletter"}`), basic("imkerei", secret), header("Content-Type", "application/json")); r.status != http.StatusBadRequest || !strings.Contains(r.body, `"kind":"unknown"`) {
		t.Fatalf("undeclared kind: %d %s", r.status, r.body)
	}
	body := to + `"key":"k1","kind":"swarm-alert"}`
	r := f.over("imkerei", "POST", modmail.ModulePath, strings.NewReader(body), basic("imkerei", secret), header("Content-Type", "application/json"))
	if r.status != http.StatusAccepted || !strings.Contains(r.body, `"id"`) {
		t.Fatalf("back channel: %d %s", r.status, r.body)
	}
	var id string
	if err := f.c.st.DB().QueryRow(`SELECT id FROM mail_module_messages WHERE kind = 'swarm-alert'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if r := f.over("imkerei", "GET", modmail.ModulePath+"/"+id, nil, basic("imkerei", secret)); r.status != http.StatusOK || !strings.Contains(r.body, `"status":"queued"`) {
		t.Fatalf("status: %d %s", r.status, r.body)
	}
	for _, p := range []string{modmail.ModulePath, modmail.ModulePath + "/" + id} {
		if r := f.main("GET", p, nil, basic("imkerei", secret)); r.status != http.StatusNotFound {
			t.Errorf("main handler %s: %d %s", p, r.status, r.body)
		}
	}
	// Removed before the worker came by: the message goes nowhere.
	if err := oidc.RemoveClient(ctx, f.c.st, f.c.audit, cliActor, "imkerei"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.c.modmail.Step(ctx); err != nil {
		t.Fatal(err)
	}
	if st, err := f.c.modmail.StatusOf(ctx, "imkerei", id); err != nil || st != (modmail.Status{Status: modmail.StatusFailed, Code: modmail.CodeModuleRemoved}) {
		t.Fatalf("after removal: %+v %v", st, err)
	}
}

// The record of processing activities names the kinds of mail of the
// modules with core.mail.send, and those without kinds with the general
// text; modules without the permission are left out.
func TestMailModules(t *testing.T) {
	fees := &manifest.Manifest{ID: "beitraege", Name: map[string]string{"de": "Beiträge", "en": "Fees"}, Permissions: []string{manifest.MailSend},
		Provides: manifest.Provides{Mail: []manifest.MailKind{{Kind: "payment-reminder", Name: map[string]string{"de": "Zahlungserinnerung", "en": "Payment reminder"}}}}}
	bees := &manifest.Manifest{ID: "imkerei", Name: map[string]string{"en": "Beekeeping"}, Permissions: []string{manifest.MailSend}}
	chat := &manifest.Manifest{ID: "chat", Name: map[string]string{"en": "Chat"}, Permissions: []string{manifest.NotificationsSend}}
	got := mailModules([]*manifest.Manifest{fees, chat, bees})
	if len(got) != 2 || got[0].Name.De != "Beiträge" || len(got[0].Kinds) != 1 || got[0].Kinds[0].En != "Payment reminder" ||
		got[1].Name.De != "Beekeeping" || len(got[1].Kinds) != 0 {
		t.Fatalf("mailModules = %+v", got)
	}
}
