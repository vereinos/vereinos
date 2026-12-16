package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/stand"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/transport"
)

// The transport API plans against the stand of this core and is only for
// core.transport.apply, which the role admin holds; without a supervisor
// the core knows no modules, so every plan is blocked and nothing is
// applied.
func TestTransportWiring(t *testing.T) {
	c, h, code := newWiredCore(t, storetest.New(t))
	t.Cleanup(c.ingress.Close)
	t.Cleanup(c.stopTransport)
	admin := newBrowser(t, h)
	admin.setup(code)
	status, body, _ := standGet(t, h, admin)
	if status != http.StatusOK {
		t.Fatalf("stand: %d", status)
	}
	own, err := stand.Decode([]byte(body))
	if err != nil {
		t.Fatal(err)
	}

	r := admin.want(admin.do("POST", transport.PlanPath, json.RawMessage(stand.Encode(own))), http.StatusOK)
	if r.body["refusal"] != transport.RefusalBlocked || r.body["applicable"] != false || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("plan: %v", r.body)
	}
	// A development build is no release, and the core knows no modules.
	codes := map[any]bool{}
	blockers, _ := r.body["blockers"].([]any)
	for _, b := range blockers {
		codes[b.(map[string]any)["code"]] = true
	}
	if !codes[stand.BlockModulesUnknown] {
		t.Fatalf("blockers %v", blockers)
	}
	r = admin.want(admin.do("POST", transport.ApplyPath, map[string]any{"stand": json.RawMessage(stand.Encode(own)), "plan_id": r.str("plan_id")}),
		http.StatusConflict)
	if r.body["error"] != transport.RefusalBlocked {
		t.Fatalf("apply: %v", r.body)
	}

	member, _, _ := invited(t, h, admin, "Klausdieter")
	r = member.want(member.do("POST", transport.PlanPath, json.RawMessage(stand.Encode(own))), http.StatusForbidden)
	if rights, _ := r.body["rights"].([]any); len(rights) != 1 || rights[0] != "core.transport.apply" {
		t.Fatalf("forbidden: %v", r.body)
	}
}
