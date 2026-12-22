package modules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func fixedTime() time.Time { return time.Date(2026, 10, 26, 9, 0, 0, 0, time.UTC) }

// route answers each "METHOD path" with status and body; others 418.
func route(routes map[string]func(body []byte) (int, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		f, ok := routes[r.Method+" "+r.URL.Path]
		if !ok {
			http.Error(w, "unexpected request", http.StatusTeapot)
			return
		}
		body, _ := io.ReadAll(r.Body)
		status, out := f(body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, out)
	}
}

func fixed(status int, body string) func([]byte) (int, string) {
	return func([]byte) (int, string) { return status, body }
}

const testSHA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

const catalogEntry = `{"id":"imkerei","name":{"de":"Imkerei","en":"Beekeeping"},"version":"2026.10.0","database":"postgres",
	"egress":false,"ingress":true,"resources":{"memory_mb":384,"cpu":1},"permissions":["core.members.read","core.ai.use"],"installed":false,
	"publisher":"vereinos","manifest_sha256":"` + testSHA + `","installed_version":"","update_available":false,"consent":[],
	"image":"ghcr.io/vereinos/vereinos-imkerei","ingress_path":"/","unsupported":[],"previous":null}`

// previousOf is the "previous" of an installed catalog entry in 2026.9.0.
const previousOf = `"previous":{"version":"2026.9.0","image":"ghcr.io/vereinos/vereinos-imkerei","egress":true,"ingress_path":"/old","permissions":["core.members.read"]}`

// Guest rights of the catalog version and of the installed one come
// through checked; an entry with guest rights of another module, twice,
// or names of other rights is left out.
func TestClientCatalogGuestRights(t *testing.T) {
	with := func(id, fields string) string {
		return strings.Replace(strings.Replace(catalogEntry, `"imkerei"`, `"`+id+`"`, 1), `"previous":null`, `"previous":null,`+fields, 1)
	}
	names := `"guest_right_names":{"imkerei.helfen":{"de":"Helfen","en":"Help"}}`
	body := `{"modules":[` + strings.Join([]string{
		with("imkerei", `"guest_rights":["imkerei.helfen"],`+names),
		with("kasse", `"guest_rights":["imkerei.helfen"]`),
		with("chat", `"guest_rights":["chat.a","chat.a"]`),
		with("funk", `"guest_rights":[],`+strings.Replace(names, "imkerei.", "funk.", 1)),
		with("foto", `"guest_rights":["foto.helfen"],"guest_right_names":{"foto.helfen":{"de":"Helfen"}}`),
		strings.Replace(strings.Replace(strings.Replace(catalogEntry, `"imkerei"`, `"alt"`, 1), `"installed":false`, `"installed":true`, 1),
			`"installed_version":"","update_available":false,"consent":[]`, `"installed_version":"2026.9.0","update_available":false,"consent":[]`, 1),
	}, ",") + `]}`
	// alt is installed, from an older supervisor: guest rights only under previous.
	body = strings.Replace(body, `"previous":null}]}`,
		`"previous":{"version":"2026.9.0","image":"","egress":false,"ingress_path":"","permissions":[],"guest_rights":["alt.helfen"]}}]}`, 1)
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog": fixed(200, body)})), logger)
	mods, err := c.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 2 || mods[0].ID != "imkerei" || mods[1].ID != "alt" {
		t.Fatalf("catalog: %+v; log:\n%s", mods, logs)
	}
	if !reflect.DeepEqual(mods[0].GuestRights, []string{"imkerei.helfen"}) ||
		!reflect.DeepEqual(mods[0].GuestRightNames, map[string]map[string]string{"imkerei.helfen": {"de": "Helfen", "en": "Help"}}) {
		t.Fatalf("guest rights %v %v", mods[0].GuestRights, mods[0].GuestRightNames)
	}
	if mods[1].GuestRights == nil || len(mods[1].GuestRights) != 0 || mods[1].GuestRightNames == nil ||
		!reflect.DeepEqual(mods[1].Previous.GuestRights, []string{"alt.helfen"}) {
		t.Fatalf("older supervisor: %v %v", mods[1].GuestRights, mods[1].GuestRightNames)
	}
	for _, id := range []string{"kasse", "chat", "funk", "foto"} {
		if !strings.Contains(logs.String(), "module="+id+" problem=guest_rights") {
			t.Errorf("log lacks %s:\n%s", id, logs)
		}
	}
}

// Kinds of provides.ledger come through when they pass the rules of the
// manifest (manifest.ValidLedgerKinds); else the entry is left out with
// problem=ledger. An older supervisor sends none: [].
func TestClientCatalogLedger(t *testing.T) {
	const donation = `{"kind":"donations.single","name":{"de":"Einzelspende","en":"Single donation"},"personal":true}`
	const fee = `{"kind":"fees.collection","name":{"de":"Einzug","en":"Collection"},"personal":false}`
	kinds := func(n int) string {
		var ks []string
		for i := range n {
			ks = append(ks, fmt.Sprintf(`{"kind":"fees.k%d","name":{"de":"A","en":"A"},"personal":false}`, i))
		}
		return strings.Join(ks, ",")
	}
	var ten []CatalogLedgerKind
	for i := range 10 {
		ten = append(ten, CatalogLedgerKind{Kind: fmt.Sprintf("fees.k%d", i), Name: map[string]string{"de": "A", "en": "A"}})
	}
	installed := func(entry, previous string) string {
		entry = strings.Replace(entry, `"installed":false`, `"installed":true`, 1)
		entry = strings.Replace(entry, `"installed_version":""`, `"installed_version":"2026.9.0"`, 1)
		return strings.Replace(entry, `"previous":null`, `"previous":{"version":"2026.9.0","image":"","egress":false,"ingress_path":"","permissions":[],"guest_rights":[]`+previous+`}`, 1)
	}
	donationKind := CatalogLedgerKind{Kind: "donations.single", Name: map[string]string{"de": "Einzelspende", "en": "Single donation"}, Personal: true}
	feeKind := CatalogLedgerKind{Kind: "fees.collection", Name: map[string]string{"de": "Einzug", "en": "Collection"}}
	cases := []struct {
		name  string
		entry string
		// want are the kinds of the catalog version and of the installed
		// one; nil wantPrevious: not installed.
		want, wantPrevious []CatalogLedgerKind
		problem            bool
	}{
		{name: "two kinds in their order", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+donation+`,`+fee+`]`, 1),
			want: []CatalogLedgerKind{donationKind, feeKind}},
		{name: "ten kinds", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+kinds(10)+`]`, 1), want: ten},
		{name: "older supervisor", entry: catalogEntry, want: []CatalogLedgerKind{}},
		{name: "empty", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[]`, 1), want: []CatalogLedgerKind{}},
		{name: "installed", entry: installed(strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+donation+`,`+fee+`]`, 1), `,"ledger":[`+fee+`]`),
			want: []CatalogLedgerKind{donationKind, feeKind}, wantPrevious: []CatalogLedgerKind{feeKind}},
		{name: "installed by an older supervisor", entry: installed(catalogEntry, ""), want: []CatalogLedgerKind{}, wantPrevious: []CatalogLedgerKind{}},
		{name: "eleven kinds", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+kinds(11)+`]`, 1), problem: true},
		{name: "kind twice", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+fee+`,`+fee+`]`, 1), problem: true},
		{name: "kind of another pattern", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+strings.Replace(fee, "fees.collection", "Fees_Collection", 1)+`]`, 1), problem: true},
		{name: "without a German name", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+strings.Replace(fee, `"de":"Einzug",`, ``, 1)+`]`, 1), problem: true},
		{name: "without an English name", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+strings.Replace(fee, `,"en":"Collection"`, ``, 1)+`]`, 1), problem: true},
		{name: "without personal", entry: strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"ledger":[`+strings.Replace(fee, `,"personal":false`, ``, 1)+`]`, 1), problem: true},
		{name: "invalid under previous", entry: installed(catalogEntry, `,"ledger":[`+fee+`,`+fee+`]`), problem: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			logger, logs := newLogger()
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog": fixed(200, `{"modules":[`+tc.entry+`]}`)})), logger)
			mods, err := c.Catalog(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if tc.problem {
				if len(mods) != 0 || !strings.Contains(logs.String(), "module=imkerei problem=ledger") {
					t.Fatalf("catalog %+v; log:\n%s", mods, logs)
				}
				return
			}
			if len(mods) != 1 {
				t.Fatalf("catalog %+v; log:\n%s", mods, logs)
			}
			m := mods[0]
			if !reflect.DeepEqual(m.Ledger, tc.want) {
				t.Fatalf("ledger %+v, want %+v", m.Ledger, tc.want)
			}
			if tc.wantPrevious == nil {
				if m.Previous != nil {
					t.Fatalf("previous %+v", m.Previous)
				}
				return
			}
			if m.Previous == nil || !reflect.DeepEqual(m.Previous.Ledger, tc.wantPrevious) {
				t.Fatalf("previous %+v, want ledger %+v", m.Previous, tc.wantPrevious)
			}
		})
	}
}

func TestClientCatalog(t *testing.T) {
	bad := func(field, value string) string {
		var m map[string]any
		_ = json.Unmarshal([]byte(catalogEntry), &m)
		var v any
		_ = json.Unmarshal([]byte(value), &v)
		m[field] = v
		b, _ := json.Marshal(m)
		return string(b)
	}
	installed := func(fields string) string {
		return strings.Replace(strings.Replace(strings.Replace(strings.Replace(catalogEntry, `"imkerei"`, `"chat"`, 1), `"installed":false`, `"installed":true`, 1),
			`"installed_version":"","update_available":false,"consent":[]`, fields, 1), `"unsupported":[],"previous":null`, `"unsupported":[]`, 1)
	}
	valid := `"installed_version":"2026.9.0","update_available":true,"consent":["permissions","egress"],` + previousOf
	withPrevious := func(change string) string {
		return `"installed_version":"2026.9.0","update_available":true,"consent":[],` +
			strings.Replace(previousOf, `"egress":true`, change, 1)
	}
	body := `{"modules":[` + strings.Join([]string{
		catalogEntry,
		strings.Replace(catalogEntry, `"imkerei"`, `"kasse"`, 1),
		installed(valid),
		strings.Replace(strings.Replace(installed(`"installed_version":"2026.9.0","update_available":true,"consent":["database","ingress"],`+previousOf),
			`"chat"`, `"funk"`, 1), `"unsupported":[]`, `"unsupported":["database","ingress"]`, 1),
		catalogEntry, // duplicate
		bad("id", `"../etc"`),
		bad("version", `"latest"`),
		bad("name", `{"de":"ohne en"}`),
		bad("database", `"mysql"`),
		bad("resources", `{"memory_mb":-1,"cpu":1}`),
		bad("resources", `null`),
		bad("permissions", `["core.members.read; rm -rf"]`),
		bad("permissions", `"core.members.read"`),
		bad("publisher", `""`),
		bad("publisher", `"Acme"`),
		bad("publisher", `"vereinos-x"`),
		bad("publisher", `"../acme"`),
		bad("publisher", `null`),
		strings.Replace(strings.Replace(catalogEntry, `"imkerei"`, `"foo"`, 1), `"publisher":"vereinos"`, `"publisher":"acme"`, 1),
		bad("manifest_sha256", `""`),
		bad("manifest_sha256", `"`+strings.ToUpper(testSHA)+`"`),
		bad("installed_version", `"2026.9.0"`),
		bad("update_available", `true`),
		bad("consent", `["permissions"]`),
		installed(`"installed_version":"","update_available":false,"consent":[],` + previousOf),
		installed(`"installed_version":"2026.9.0","update_available":true,"consent":["rights"],` + previousOf),
		installed(`"installed_version":"2026.9.0","update_available":true,"consent":["egress","egress"],` + previousOf),
		bad("image", `""`),
		bad("image", `"ghcr.io/vereinos/vereinos-imkerei@sha256:`+testSHA+`"`),
		bad("ingress_path", `""`),
		bad("ingress_path", `"//evil.example"`),
		strings.Replace(bad("ingress", `false`), `"ingress_path":"/"`, `"ingress_path":"/x"`, 1),
		bad("unsupported", `["database"]`),
		bad("previous", `{"version":"2026.10.0","image":"","egress":false,"ingress_path":"","permissions":[]}`),
		installed(`"installed_version":"2026.9.0","update_available":true,"consent":["database"],"previous":null`),
		installed(`"installed_version":"2026.9.0","update_available":true,"consent":["database"]`),
		strings.Replace(installed(valid), `"unsupported":[]`, `"unsupported":["egress"]`, 1),
		strings.Replace(installed(valid), `"unsupported":[]`, `"unsupported":["database","database"]`, 1),
		installed(withPrevious(`"version":"2026.8.0","egress":true`)),
		installed(withPrevious(`"egress":true,"image":"Bad Image"`)),
		installed(withPrevious(`"egress":true,"ingress_path":"//x"`)),
		installed(withPrevious(`"egress":true,"permissions":["bad perm"]`)),
		bad("browser_origins", `["http://tiles.example.org"]`),
		bad("browser_origins", `["https://a.example; script-src *"]`),
		installed(withPrevious(`"egress":true,"browser_origins":["https://*.example.org"]`)),
		`null`, `7`, `{"id":"x"}`,
	}, ",") + `]}`
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog": fixed(200, body)})), logger)
	mods, err := c.Catalog(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 5 || mods[0].ID != "imkerei" || mods[1].ID != "kasse" || mods[2].ID != "chat" || mods[3].ID != "funk" || mods[4].ID != "foo" {
		t.Fatalf("catalog: %+v", mods)
	}
	if mods[0].Publisher != PublisherVereinOS || mods[4].Publisher != "acme" {
		t.Fatalf("publishers: %q %q", mods[0].Publisher, mods[4].Publisher)
	}
	m := mods[0]
	if m.Name["en"] != "Beekeeping" || m.Database != "postgres" || !m.Ingress || m.Egress || m.MemoryMB != 384 || m.CPU != 1 ||
		strings.Join(m.Permissions, ",") != "core.members.read,core.ai.use" || m.Installed || m.ManifestSHA256 != testSHA ||
		m.InstalledVersion != "" || m.UpdateAvailable || m.Consent == nil || len(m.Consent) != 0 {
		t.Fatalf("entry: %+v", m)
	}
	if m.Image != "ghcr.io/vereinos/vereinos-imkerei" || m.IngressPath != "/" || m.Unsupported == nil || len(m.Unsupported) != 0 || m.Previous != nil {
		t.Fatalf("entry: %+v", m)
	}
	u := mods[2]
	if !u.Installed || u.InstalledVersion != "2026.9.0" || !u.UpdateAvailable || strings.Join(u.Consent, ",") != "permissions,egress" ||
		!reflect.DeepEqual(u.Previous, &CatalogPrevious{Version: "2026.9.0", Image: "ghcr.io/vereinos/vereinos-imkerei", Egress: true,
			IngressPath: "/old", Permissions: []string{"core.members.read"}, GuestRights: []string{}, Ledger: []CatalogLedgerKind{}, BrowserOrigins: []string{}, Capabilities: []string{}}) {
		t.Fatalf("installed entry: %+v (previous %+v)", u, u.Previous)
	}
	if f := mods[3]; strings.Join(f.Unsupported, ",") != "database,ingress" || f.Previous == nil {
		t.Fatalf("entry with unsupported changes: %+v", f)
	}
	for _, problem := range []string{"duplicate", "id", "version", "name", "database", "resources", "permissions", "publisher", "manifest_sha256", "installed_version",
		"consent", "image", "ingress_path", "unsupported", "previous", "browser_origins", "malformed"} {
		if !strings.Contains(logs.String(), "problem="+problem) {
			t.Errorf("log lacks %s: %s", problem, logs.String())
		}
	}
	if strings.Contains(logs.String(), "rm -rf") || strings.Contains(logs.String(), "../etc") {
		t.Fatalf("log shows content: %s", logs.String())
	}
}

func TestClientCatalogBroken(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"error status": {500, `{"error":"internal"}`, ErrStatus},
		"no modules":   {200, `{}`, ErrInvalid},
		"no JSON":      {200, `<html>`, ErrInvalid},
		"too large":    {200, `{"modules":[` + strings.Repeat(`{"id":"x"},`, MaxAnswer/10) + `{}]}`, ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			logger, _ := newLogger()
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog": fixed(tc.status, tc.body)})), logger)
			if _, err := c.Catalog(context.Background()); !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
		})
	}
}

const runningJob = `{"id":"0123456789abcdef0123456789abcdef","action":"%s","module":"%s","purge":%t,"state":"running","code":"","started_at":"2026-10-26T09:00:00Z","finished_at":null}`

func TestClientStartJob(t *testing.T) {
	var got []map[string]any
	logger, _ := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": func(body []byte) (int, string) {
		var m map[string]any
		_ = json.Unmarshal(body, &m)
		got = append(got, m)
		purge, _ := m["purge"].(bool)
		return 202, `{"job":` + fmt.Sprintf(runningJob, m["action"], m["module"], purge) + `}`
	}})), logger)
	j, err := c.StartJob(context.Background(), JobRequest{Action: ActionInstall, Module: "imkerei", Confirm: "ignored", Version: "2026.10.0", ManifestSHA256: testSHA, Publisher: "acme"})
	if err != nil || j.ID != "0123456789abcdef0123456789abcdef" || j.State != JobRunning || j.FinishedAt != nil || !j.StartedAt.Equal(fixedTime()) {
		t.Fatalf("install: %+v %v", j, err)
	}
	if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionRemove, Module: "imkerei", Purge: true, Confirm: "imkerei"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionRemove, Module: "imkerei", Version: "2026.10.0", ManifestSHA256: testSHA, Publisher: "acme"}); err != nil {
		t.Fatal(err)
	}
	if j, err := c.StartJob(context.Background(), JobRequest{Action: ActionUpdate, Module: "imkerei", Version: "2026.11.0", ManifestSHA256: testSHA, Publisher: "vereinos"}); err != nil || j.Action != ActionUpdate {
		t.Fatalf("update: %+v %v", j, err)
	}
	if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionUpdate, Module: "imkerei", Version: "2026.11.0", ManifestSHA256: testSHA, Publisher: "vereinos",
		Consent: []string{"permissions", "egress"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionInstall, Module: "imkerei", Version: "2026.10.0", ManifestSHA256: testSHA, Publisher: "vereinos",
		Consent: []string{"permissions"}}); err != nil {
		t.Fatal(err)
	}
	// install never sends purge or confirm; confirm only goes with purge;
	// version, hash and publisher only go with install and update, consent
	// only with update.
	want := []string{
		`{"action":"install","manifest_sha256":"` + testSHA + `","module":"imkerei","publisher":"acme","version":"2026.10.0"}`,
		`{"action":"remove","confirm":"imkerei","module":"imkerei","purge":true}`,
		`{"action":"remove","module":"imkerei","purge":false}`,
		`{"action":"update","manifest_sha256":"` + testSHA + `","module":"imkerei","publisher":"vereinos","version":"2026.11.0"}`,
		`{"action":"update","consent":["permissions","egress"],"manifest_sha256":"` + testSHA + `","module":"imkerei","publisher":"vereinos","version":"2026.11.0"}`,
		`{"action":"install","manifest_sha256":"` + testSHA + `","module":"imkerei","publisher":"vereinos","version":"2026.10.0"}`,
	}
	for i, w := range want {
		b, _ := json.Marshal(got[i])
		if string(b) != w {
			t.Errorf("request %d: %s, want %s", i, b, w)
		}
	}
}

func TestClientStartJobAnswers(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"busy":             {409, `{"error":"busy"}`, ErrBusy},
		"catalog differs":  {409, `{"error":"catalog_differs"}`, ErrCatalogDiffers},
		"not in catalog":   {404, `{"error":"not_in_catalog"}`, ErrNotInCatalog},
		"other 404":        {404, `{"error":"not_found"}`, ErrStatus},
		"confirm":          {400, `{"error":"confirm_mismatch"}`, ErrConfirmMismatch},
		"peer":             {403, `{"error":"peer_not_allowed"}`, ErrStatus},
		"no job":           {202, `{}`, ErrInvalid},
		"wrong module":     {202, `{"job":` + fmt.Sprintf(runningJob, "install", "kasse", false) + `}`, ErrInvalid},
		"bad id":           {202, `{"job":` + strings.Replace(fmt.Sprintf(runningJob, "install", "imkerei", false), "0123", "XYZ!", 1) + `}`, ErrInvalid},
		"finished running": {202, `{"job":` + strings.Replace(fmt.Sprintf(runningJob, "install", "imkerei", false), `null`, `"2026-10-26T09:01:00Z"`, 1) + `}`, ErrInvalid},
		"too large":        {202, strings.Repeat(" ", MaxAnswer+1), ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			logger, _ := newLogger()
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": fixed(tc.status, tc.body)})), logger)
			if _, err := c.StartJob(context.Background(), JobRequest{Action: ActionInstall, Module: "imkerei"}); !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
		})
	}
}

func TestClientJobs(t *testing.T) {
	job := func(state, code, finished string) string {
		return `{"id":"0123456789abcdef0123456789abcdef","action":"remove","module":"imkerei","purge":true,"state":"` + state +
			`","code":"` + code + `","started_at":"2026-10-26T09:00:00Z","finished_at":` + finished + `}`
	}
	body := `{"jobs":[` + strings.Join([]string{
		job("running", "", "null"),
		job("failed", "pull_failed", `"2026-10-26T09:01:00Z"`),
		job("failed", "image_not_found", `"2026-10-26T09:01:00Z"`),
		job("failed", "no_recipients", `"2026-10-26T09:01:00Z"`),
		job("failed", "publisher_differs", `"2026-10-26T09:01:00Z"`),
		job("failed", "recipients_unreadable", `"2026-10-26T09:01:00Z"`),
		job("succeeded", "", `"2026-10-26T09:01:00Z"`),
		job("failed", "open /var/lib/x: permission denied", `"2026-10-26T09:01:00Z"`),
		job("failed", "manifest_unknown", `"2026-10-26T09:01:00Z"`),
		job("succeeded", "failed", `"2026-10-26T09:01:00Z"`),
		job("exploded", "", `"2026-10-26T09:01:00Z"`),
		job("running", "", `"2026-10-26T09:01:00Z"`),
		strings.Replace(job("running", "", "null"), `"remove"`, `"start"`, 1),
		strings.Replace(strings.Replace(job("running", "", "null"), `"remove"`, `"install"`, 1), `"imkerei"`, `"../x"`, 1),
		strings.Replace(job("running", "", "null"), `"remove"`, `"install"`, 1), // install with purge
		`null`, `"x"`, `{"started_at":"gestern"}`,
	}, ",") + `]}`
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/jobs": fixed(200, body)})), logger)
	jobs, err := c.Jobs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 7 || jobs[0].State != JobRunning || jobs[1].Code != "pull_failed" || jobs[1].FinishedAt == nil ||
		jobs[2].Code != "image_not_found" || jobs[3].Code != "no_recipients" || jobs[4].Code != "publisher_differs" ||
		jobs[5].Code != "recipients_unreadable" || jobs[6].State != JobSucceeded || !jobs[6].Purge {
		t.Fatalf("jobs: %+v", jobs)
	}
	if strings.Contains(logs.String(), "permission denied") || strings.Contains(logs.String(), "/var/lib") {
		t.Fatalf("log shows content: %s", logs.String())
	}
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"error status": {500, `{}`, ErrStatus},
		"no jobs":      {200, `{"jobs":null}`, ErrInvalid},
		"too large":    {200, `{"jobs":[` + strings.Repeat(`1,`, MaxAnswer/2) + `1]}`, ErrTooLarge},
	} {
		t.Run(name, func(t *testing.T) {
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/jobs": fixed(tc.status, tc.body)})), logger)
			if _, err := c.Jobs(context.Background()); !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
		})
	}
}

// A supervisor that does not answer: the call ends within Timeout.
func TestClientJobsTimeout(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	logger, _ := newLogger()
	c := NewClient(fakeSupervisor(t, func(http.ResponseWriter, *http.Request) { <-release }), logger)
	start := time.Now()
	if _, err := c.Jobs(context.Background()); !errors.Is(err, ErrUnreachable) || time.Since(start) > Timeout+time.Second {
		t.Fatalf("%v after %s", err, time.Since(start))
	}
}

// start, stop and backup go to the supervisor as they are; a backup of
// every module has "all" and no module, in the request and in the job.
func TestClientModuleActions(t *testing.T) {
	var got []string
	logger, _ := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": func(body []byte) (int, string) {
		got = append(got, string(body))
		var m struct {
			Action, Module string
			All            bool
		}
		_ = json.Unmarshal(body, &m)
		return 202, fmt.Sprintf(`{"job":{"id":"0123456789abcdef0123456789abcdef","action":%q,"module":%q,"all":%t,"purge":false,"state":"running","code":"","started_at":"2026-10-26T09:00:00Z","finished_at":null}}`, m.Action, m.Module, m.All)
	}})), logger)
	for _, in := range []JobRequest{
		{Action: ActionStart, Module: "imkerei"}, {Action: ActionStop, Module: "imkerei"},
		{Action: ActionBackup, Module: "imkerei"}, {Action: ActionBackup, All: true},
	} {
		j, err := c.StartJob(context.Background(), in)
		if err != nil || j.Action != in.Action || j.Module != in.Module || j.All != in.All {
			t.Fatalf("%+v: %+v %v", in, j, err)
		}
	}
	want := []string{`{"action":"start","module":"imkerei"}`, `{"action":"stop","module":"imkerei"}`, `{"action":"backup","module":"imkerei"}`, `{"action":"backup","all":true}`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("requests:\n%s", strings.Join(got, "\n"))
	}
}

func TestClientJobsAll(t *testing.T) {
	job := func(action, module string, all bool) string {
		return fmt.Sprintf(`{"id":"0123456789abcdef0123456789abcdef","action":%q,"module":%q,"all":%t,"purge":false,"state":"failed","code":"updating","started_at":"2026-10-26T09:00:00Z","finished_at":"2026-10-26T09:01:00Z"}`, action, module, all)
	}
	body := `{"jobs":[` + strings.Join([]string{job("backup", "", true), job("stop", "imkerei", false), job("backup", "imkerei", true), job("stop", "", true), job("backup", "", false)}, ",") + `]}`
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/jobs": fixed(200, body)})), logger)
	jobs, err := c.Jobs(context.Background())
	if err != nil || len(jobs) != 2 || !jobs[0].All || jobs[0].Module != "" || jobs[1].Action != ActionStop || jobs[1].Code != "updating" {
		t.Fatalf("%+v %v", jobs, err)
	}
	if strings.Count(logs.String(), "problem=\"job all\"") != 2 || !strings.Contains(logs.String(), "problem=\"job module\"") {
		t.Fatalf("log: %s", logs.String())
	}
}

// A transport goes with its updates and no module; the job must come back
// with exactly these updates as steps.
func TestClientTransport(t *testing.T) {
	var got []string
	answer := `{"job":{"id":"0123456789abcdef0123456789abcdef","action":"transport","module":"","all":false,"purge":false,"state":"running","code":"",` +
		`"started_at":"2026-10-26T09:00:00Z","finished_at":null,"steps":%s}}`
	steps := `[{"module":"imkerei","from":"","to":"2026.11.0","state":"pending","code":""},{"module":"kasse","from":"","to":"2026.11.1","state":"pending","code":""}]`
	reply := fmt.Sprintf(answer, steps)
	logger, _ := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"POST /v1/jobs": func(body []byte) (int, string) {
		got = append(got, string(body))
		return 202, reply
	}})), logger)
	in := JobRequest{Action: ActionTransport, Updates: []Update{{Module: "imkerei", Version: "2026.11.0"}, {Module: "kasse", Version: "2026.11.1"}}}
	j, err := c.StartJob(context.Background(), in)
	if err != nil || j.Action != ActionTransport || len(j.Steps) != 2 || j.Steps[1] != (JobStep{Module: "kasse", To: "2026.11.1", State: StepPending}) {
		t.Fatalf("%+v %v", j, err)
	}
	if want := `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0"},{"module":"kasse","version":"2026.11.1"}]}`; got[0] != want {
		t.Fatalf("request %s", got[0])
	}
	// Other steps than asked for: the answer is not the job.
	for _, other := range []string{
		`[{"module":"imkerei","from":"","to":"2026.11.0","state":"pending","code":""}]`,
		`[{"module":"kasse","from":"","to":"2026.11.1","state":"pending","code":""},{"module":"imkerei","from":"","to":"2026.11.0","state":"pending","code":""}]`,
		`[{"module":"imkerei","from":"","to":"2026.11.0","state":"pending","code":""},{"module":"kasse","from":"","to":"2026.11.2","state":"pending","code":""}]`,
	} {
		reply = fmt.Sprintf(answer, other)
		if _, err := c.StartJob(context.Background(), in); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: %v", other, err)
		}
	}
}

func TestClientJobsTransportSteps(t *testing.T) {
	job := func(module, state, code, steps string) string {
		return fmt.Sprintf(`{"id":"0123456789abcdef0123456789abcdef","action":"transport","module":%q,"all":false,"purge":false,"state":%q,"code":%q,"started_at":"2026-10-26T09:00:00Z","finished_at":"2026-10-26T09:01:00Z","steps":%s}`,
			module, state, code, steps)
	}
	step := func(module, from, to, state, code string) string {
		return fmt.Sprintf(`{"module":%q,"from":%q,"to":%q,"state":%q,"code":%q}`, module, from, to, state, code)
	}
	ok := "[" + step("imkerei", "2026.10.0", "2026.11.0", "failed", "start_timeout") + "," + step("kasse", "", "2026.11.0", "skipped", "") + "]"
	body := `{"jobs":[` + strings.Join([]string{
		job("", "failed", "start_timeout", ok),
		job("imkerei", "failed", "start_timeout", ok),
		job("", "succeeded", "", "[]"),
		job("", "succeeded", "", "["+step("../x", "", "2026.11.0", "succeeded", "")+"]"),
		job("", "succeeded", "", "["+step("imkerei", "latest", "2026.11.0", "succeeded", "")+"]"),
		job("", "succeeded", "", "["+step("imkerei", "", "2026.11.0", "done", "")+"]"),
		job("", "failed", "failed", "["+step("imkerei", "", "2026.11.0", "failed", "open /etc/x: denied")+"]"),
		job("", "failed", "failed", "["+step("imkerei", "", "2026.11.0", "skipped", "failed")+"]"),
		job("", "succeeded", "", "["+step("imkerei", "", "2026.11.0", "succeeded", "")+","+step("imkerei", "", "2026.11.0", "succeeded", "")+"]"),
		strings.Replace(job("imkerei", "succeeded", "", "["+step("imkerei", "", "2026.11.0", "succeeded", "")+"]"), `"transport"`, `"start"`, 1),
	}, ",") + `]}`
	logger, logs := newLogger()
	c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/jobs": fixed(200, body)})), logger)
	jobs, err := c.Jobs(context.Background())
	if err != nil || len(jobs) != 1 || len(jobs[0].Steps) != 2 || jobs[0].Steps[0].Code != "start_timeout" || jobs[0].Steps[1].State != StepSkipped {
		t.Fatalf("%+v %v", jobs, err)
	}
	if strings.Count(logs.String(), `problem="job steps"`) != 8 || strings.Contains(logs.String(), "/etc/x") {
		t.Fatalf("log: %s", logs.String())
	}
	// Steps reach the answer of GET JobsPath; another job has none.
	b, _ := json.Marshal(ToJobJSON(jobs[0]))
	if !strings.Contains(string(b), `"steps":[{"module":"imkerei","from":"2026.10.0","to":"2026.11.0","state":"failed","code":"start_timeout"}`) {
		t.Fatalf("json %s", b)
	}
	b, _ = json.Marshal(ToJobJSON(Job{ID: "x", Action: ActionStart, Module: "imkerei"}))
	if strings.Contains(string(b), "steps") {
		t.Fatalf("json %s", b)
	}
}

// The core takes the suggested roles of a catalog entry only when all of
// them pass the checks of a manifest; otherwise the entry stays without.
func TestClientCatalogRoleHints(t *testing.T) {
	const good = `{"role":"imker","name":{"de":"Imker","en":"Beekeeper"},"rights":["imkerei.staende.lesen"],` +
		`"right_names":{"imkerei.staende.lesen":{"de":"Stände ansehen","en":"View apiaries"}}}`
	with := func(hints string) string {
		return strings.Replace(catalogEntry, `"previous":null`, `"previous":null,"role_hints":`+hints, 1)
	}
	for _, tc := range []struct {
		name, hints string
		want        int
	}{
		{"valid", `[` + good + `]`, 1},
		{"none", `[]`, 0},
		{"admin", `[` + strings.Replace(good, `"imker"`, `"admin"`, 1) + `]`, 0},
		{"core right", `[` + strings.ReplaceAll(good, `imkerei.staende.lesen`, `core.members.read`) + `]`, 0},
		{"right of another module", `[` + strings.ReplaceAll(good, `imkerei.staende.lesen`, `kasse.buchen`) + `]`, 0},
		{"bidi name", `[` + strings.Replace(good, `"Beekeeper"`, `"Bee‮keeper"`, 1) + `]`, 0},
		{"name of a right it does not hold", `[` + strings.Replace(good, `"right_names":{`, `"right_names":{"imkerei.x":{"de":"X","en":"X"},`, 1) + `]`, 0},
		{"twice", `[` + good + `,` + good + `]`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logger, logs := newLogger()
			c := NewClient(fakeSupervisor(t, route(map[string]func([]byte) (int, string){"GET /v1/catalog": fixed(200, `{"modules":[`+with(tc.hints)+`]}`)})), logger)
			mods, err := c.Catalog(context.Background())
			if err != nil || len(mods) != 1 {
				t.Fatalf("%v %+v", err, mods)
			}
			hints := mods[0].RoleHints
			if hints == nil || len(hints) != tc.want {
				t.Fatalf("hints %#v; log %s", hints, logs.String())
			}
			if tc.want == 1 && (hints[0].Name["de"] != "Imker" || hints[0].RightNames["imkerei.staende.lesen"]["en"] != "View apiaries") {
				t.Fatalf("hint %+v", hints[0])
			}
			if wantLog := tc.want == 0 && tc.name != "none"; wantLog != strings.Contains(logs.String(), "problem=role_hints") {
				t.Fatalf("log: %s", logs.String())
			}
		})
	}
}
