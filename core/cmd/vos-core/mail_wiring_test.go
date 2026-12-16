package main

import (
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// The mail API through the real handler and roles: core.club.write, which
// the first account has as admin and an invited account without a role
// does not.
func TestMailThroughHandler(t *testing.T) {
	_, h, code := newWiredCore(t, storetest.New(t))
	settings := map[string]any{"host": "smtp.verein.example", "port": 587, "security": "starttls",
		"username": "verein", "sender_address": "vorstand@verein.example", "password": "test-only-value"}

	anon := newBrowser(t, h)
	anon.want(anon.do("GET", mail.Prefix, nil), http.StatusUnauthorized)
	anon.want(anon.do("PUT", mail.Prefix, settings), http.StatusUnauthorized)

	admin := newBrowser(t, h)
	admin.setup(code)
	if r := admin.want(admin.do("GET", mail.Prefix, nil), http.StatusOK); r.body["configured"] != false {
		t.Fatalf("GET = %v", r.body)
	}
	if r := admin.want(admin.do("PUT", mail.Prefix, settings), http.StatusOK); r.body["password_set"] != true || r.body["password"] != nil {
		t.Fatalf("PUT = %v", r.body)
	}

	member, _, _ := invited(t, h, admin, "Klaus")
	member.want(member.do("GET", mail.Prefix, nil), http.StatusForbidden)
	member.want(member.do("DELETE", mail.Prefix, nil), http.StatusForbidden)
	member.want(member.do("POST", mail.TestPath, map[string]any{"to": "a@example.org"}), http.StatusForbidden)
}
