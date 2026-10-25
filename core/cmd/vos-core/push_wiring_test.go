package main

import (
	"net/http"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/notify"
	"codeberg.org/oerm/vereinos/core/internal/push"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// The device API is mounted below the notifications with the session of
// the core, without taking their paths; notify hands on to push.
func TestPushWiring(t *testing.T) {
	st := storetest.New(t)
	c, h, code := newWiredCore(t, st)
	t.Cleanup(c.ingress.Close)
	admin := newBrowser(t, h)
	admin.setup(code)

	r := admin.want(admin.do("GET", push.KeyPath, nil), http.StatusOK)
	if r.str("key") != c.push.PublicKey() || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("key: %v %v", r.body, r.header)
	}
	r = admin.want(admin.do("GET", push.DevicesPath, nil), http.StatusOK)
	if devs, ok := r.body["devices"].([]any); !ok || len(devs) != 0 {
		t.Fatalf("devices: %v", r.body)
	}
	admin.want(admin.do("POST", push.DevicesPath, map[string]any{"endpoint": "http://fcm.googleapis.com/x"}), http.StatusBadRequest)
	admin.want(admin.do("GET", notify.Prefix, nil), http.StatusOK)
	admin.want(admin.do("GET", notify.SettingsPath, nil), http.StatusOK)

	anon := newBrowser(t, h)
	anon.want(anon.do("GET", push.KeyPath, nil), http.StatusUnauthorized)
	anon.want(anon.do("GET", push.DevicesPath, nil), http.StatusUnauthorized)
}
