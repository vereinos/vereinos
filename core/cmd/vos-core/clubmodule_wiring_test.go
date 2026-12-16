package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// Acceptance 2 and 3 through the real core: a module without any core.*
// permission reads the name over the back channel; the main handler does
// not mount the route; neither colour nor guests leave the core, and
// neither the name nor the secret reaches the log.
func TestClubModuleWiring(t *testing.T) {
	overBoth(t, testClubModuleWiring)
}

func testClubModuleWiring(t *testing.T, f *backFixture) {
	ctx := context.Background()
	m := moduleManifest("kasse")
	m.Permissions = nil
	secret, err := oidc.SetClient(ctx, f.c.st, f.c.audit, cliActor, m, []string{redirectOf("kasse")}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	const name = "Imkerverein Wabenfeld e. V."
	by := audit.Actor{Type: audit.ActorUser, ID: "acc-1"}
	if _, err := f.c.club.Update(ctx, by, club.Club{Name: name, Color: "#336699"}); err != nil {
		t.Fatal(err)
	}
	if err := f.c.club.SetGuestsEnabled(ctx, by, true); err != nil {
		t.Fatal(err)
	}

	r := f.over("kasse", "GET", club.ModulePath, nil, basic("kasse", secret))
	if r.status != http.StatusOK || r.body != `{"name":"`+name+`"}`+"\n" {
		t.Fatalf("back channel: %d %s", r.status, r.body)
	}
	if nm := f.over("kasse", "GET", club.ModulePath, nil, basic("kasse", secret), header("If-None-Match", r.header.Get("ETag"))); nm.status != http.StatusNotModified {
		t.Errorf("If-None-Match: %d", nm.status)
	}
	if r := f.over("imkerei", "GET", club.ModulePath, nil, basic("kasse", secret)); r.status != http.StatusUnauthorized {
		t.Errorf("kasse at the socket of imkerei: %d %s", r.status, r.body)
	}

	for label, mods := range map[string][]func(*http.Request){
		"module credentials": {basic("kasse", secret)},
		"admin session":      {f.withSession()},
	} {
		r := f.main("GET", club.ModulePath, nil, mods...)
		if r.status != http.StatusNotFound || strings.Contains(r.body, "Wabenfeld") {
			t.Errorf("main handler with %s: %d %s", label, r.status, r.body)
		}
	}
	if log := f.logs.String(); strings.Contains(log, "Wabenfeld") || strings.Contains(log, secret) {
		t.Errorf("log holds the name or the secret:\n%s", log)
	}
}
