package main

import (
	"net"
	"net/http"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/mail"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// Invitations by mail through the real handler: the advance query and
// the result follow mailbox and address of the member, and a failed
// delivery keeps the invitation.
func TestInviteMailThroughHandler(t *testing.T) {
	_, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	newMember := func(given string) string {
		return admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": given, "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	}
	status := func(id string) string {
		r := admin.want(admin.do("GET", auth.AccountsPrefix+"/invites/mail?member_id="+id, nil), http.StatusOK)
		reason, _ := r.body["reason"].(string)
		if (reason == "") != (r.body["available"] == true) {
			t.Fatalf("status %v", r.body)
		}
		return reason
	}
	withAddress, without := newMember("Erika"), newMember("Max")

	if got := status(withAddress); got != auth.InviteMailNotConfigured {
		t.Fatalf("without mailbox: %q", got)
	}
	// A closed port on this host: the delivery fails at once.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	admin.want(admin.do("PUT", mail.Prefix, map[string]any{"host": "127.0.0.1", "port": port, "security": "tls",
		"sender_address": "vorstand@verein.example"}), http.StatusOK)
	if got := status(withAddress); got != auth.InviteMailNoAddress {
		t.Fatalf("field email off: %q", got)
	}
	admin.want(admin.do("PUT", members.Prefix+"/fields", map[string]any{"fields": []string{"email"}}), http.StatusOK)
	admin.want(admin.do("PATCH", members.Prefix+"/"+withAddress, map[string]string{"email": "erika.test@example.net"}), http.StatusOK)
	if got := status(withAddress); got != "" {
		t.Fatalf("with address: %q", got)
	}
	if got := status(without); got != auth.InviteMailNoAddress {
		t.Fatalf("without address: %q", got)
	}

	r := admin.want(admin.do("POST", auth.AccountsPrefix+"/invites", map[string]any{"member_id": withAddress, "send_mail": true, "lang": "de"}), http.StatusCreated)
	if r.str("mail") != mail.CodeUnreachable || r.str("link") == "" {
		t.Fatalf("invite = %v", r.body)
	}
	list := admin.want(admin.do("GET", auth.AccountsPrefix+"/invites", nil), http.StatusOK)
	if invites, _ := list.body["invites"].([]any); len(invites) != 1 {
		t.Fatalf("invites %v", list.body)
	}
}
