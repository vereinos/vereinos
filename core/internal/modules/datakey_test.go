package modules

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/oidc"
)

// The wire format: data_key base64url without padding, only for install
// and update, never in the log.
func TestClientStartJobDataKey(t *testing.T) {
	var got []map[string]any
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": func(body []byte) (int, string) {
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		got = append(got, m)
		return 202, `{"job":` + fmt.Sprintf(runningJob, m["action"], m["module"], false) + `}`
	}})), logger)
	key := bytes.Repeat([]byte{0xfb}, 32)
	want := base64.RawURLEncoding.EncodeToString(key)
	for _, tc := range []struct {
		in   JobRequest
		sent bool
	}{
		{JobRequest{Action: ActionInstall, Module: "imkerei", DataKey: key}, true},
		{JobRequest{Action: ActionUpdate, Module: "imkerei", DataKey: key}, true},
		{JobRequest{Action: ActionInstall, Module: "imkerei"}, false},
		{JobRequest{Action: ActionRemove, Module: "imkerei", DataKey: key}, false},
		{JobRequest{Action: ActionBackup, Module: "imkerei", DataKey: key}, false},
		{JobRequest{Action: ActionStart, Module: "imkerei", DataKey: key}, false},
	} {
		got = nil
		if _, err := c.StartJob(context.Background(), tc.in); err != nil {
			t.Fatalf("%s: %v", tc.in.Action, err)
		}
		v, ok := got[0]["data_key"]
		switch {
		case ok != tc.sent:
			t.Errorf("%s with key %v: data_key sent %v", tc.in.Action, tc.in.DataKey != nil, ok)
		case ok && (v != want || len(want) != 43):
			t.Errorf("%s: data_key %v, want %s", tc.in.Action, v, want)
		}
	}
	if strings.Contains(logs.String(), want) {
		t.Fatal("log holds the data key")
	}
}

// Acceptance 3: the handler sends ModuleDataKey(core.key, id) with install
// and update of a module with "data_key": true, and never otherwise.
func TestStartJobDataKey(t *testing.T) {
	coreKey := bytes.Repeat([]byte{3}, 32)
	derive := func(id string) ([]byte, error) { return oidc.ModuleDataKey(coreKey, id) }
	want, err := derive("imkerei")
	if err != nil {
		t.Fatal(err)
	}
	withKey := strings.Replace(testManifest, `"egress":false`, `"egress":false,"data_key":true`, 1)
	newer := strings.Replace(withKey, `"version":"2026.10.0"`, `"version":"2026.11.0"`, 1)
	for _, tc := range []struct {
		name, manifest, path, body string
		derive                     func(string) ([]byte, error)
		want                       []byte
	}{
		{"install", withKey, "install", sha(withKey, "2026.10.0"), derive, want},
		{"update", newer, "update", sha(newer, "2026.11.0"), derive, want},
		{"install without data_key", testManifest, "install", installBody, derive, nil},
		{"install without derivation", withKey, "install", sha(withKey, "2026.10.0"), nil, nil},
		{"remove", withKey, "remove", `{"purge":false}`, derive, nil},
		{"stop", withKey, "stop", ``, derive, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t)
			e.sup.manifests = map[string]string{"imkerei": tc.manifest}
			logger, logs := newLogger()
			e.h = newTestHandler(t, Options{Supervisor: e.sup, Provisioner: e.prov, Audit: e.aud, Store: e.st, Now: e.clock.now,
				DataKey: tc.derive, Logger: logger})
			rec := do(t, e.h, "admin", http.MethodPost, Prefix+"/imkerei/"+tc.path, tc.body)
			if rec.Code != http.StatusAccepted || len(e.sup.started) != 1 {
				t.Fatalf("%d %s, started %d", rec.Code, rec.Body, len(e.sup.started))
			}
			if got := e.sup.started[0].DataKey; !bytes.Equal(got, tc.want) {
				t.Fatalf("data key %x, want %x", got, tc.want)
			}
			if tc.want != nil && (strings.Contains(logs.String(), base64.RawURLEncoding.EncodeToString(tc.want)) || strings.Contains(logs.String(), fmt.Sprintf("%x", tc.want))) {
				t.Fatal("log holds the data key")
			}
		})
	}
}

// sha is the body of an install or update of manifest raw at version.
func sha(raw, version string) string {
	return `{"version":"` + version + `","manifest_sha256":"` + ManifestSHA256([]byte(raw)) + `","publisher":"vereinos"}`
}
