package api

import (
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

const (
	ibanDE = "DE89370400440532013000"
	ibanAT = "AT611904300234573201"
)

// makeIBAN returns the IBAN of country and bban with its check digits.
func makeIBAN(country, bban string) string {
	var digits strings.Builder
	for _, c := range bban + country + "00" {
		if c >= 'A' {
			fmt.Fprint(&digits, int(c-'A')+10)
		} else {
			digits.WriteRune(c)
		}
	}
	n, _ := new(big.Int).SetString(digits.String(), 10)
	check := 98 - new(big.Int).Mod(n, big.NewInt(97)).Int64()
	return fmt.Sprintf("%s%02d%s", country, check, bban)
}

// setPrefix gives the club the mandate prefix VFL.
func (e *env) setPrefix(*http.Cookie) {
	e.t.Helper()
	c := e.signIn("sub-setup", RightRead, RightSetup)
	mustStatus(e.t, e.do(c, "PUT", "/api/settings", map[string]any{"proration": "MONTHS", "lead_days": 2, "prenotice_days": 14, "mandate_prefix": "VFL"}), http.StatusOK)
}

func mandateBody(iban string, holder any, members ...string) map[string]any {
	return map[string]any{"holder_name": "Hildegard Kontoinhaberin", "holder_member": holder, "iban": iban, "signed_on": "2026-01-15", "members": members}
}

// mandate creates a mandate and returns it.
func (e *env) mandate(c *http.Cookie, body map[string]any) store.Mandate {
	e.t.Helper()
	w := e.do(c, "POST", "/api/mandates", body)
	mustStatus(e.t, w, http.StatusCreated)
	return decodeBody[store.Mandate](e.t, w)
}

func mandateRoleCases() []roleCase {
	created := func(e *env, admin *http.Cookie) store.Mandate {
		e.setPrefix(admin)
		return e.mandate(admin, mandateBody(ibanDE, nil, anna))
	}
	return []roleCase{
		{"GET", "/api/mandates", func(e *env, admin *http.Cookie) (string, any) { created(e, admin); return "/api/mandates", nil }, 200},
		{"GET", "/api/mandates/{id}", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/mandates/" + created(e, admin).ID, nil
		}, 200},
		{"POST", "/api/mandates", func(e *env, admin *http.Cookie) (string, any) {
			e.setPrefix(admin)
			return "/api/mandates", mandateBody(ibanDE, anna, anna, ben)
		}, 201},
		{"PUT", "/api/mandates/{id}/payers", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/mandates/" + created(e, admin).ID + "/payers", map[string]any{"members": []string{anna, cleo}}
		}, 200},
		{"POST", "/api/mandates/{id}/iban", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/mandates/" + created(e, admin).ID + "/iban", map[string]any{}
		}, 200},
		{"DELETE", "/api/mandates/{id}", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/mandates/" + created(e, admin).ID, nil
		}, 204},
		{"PUT", "/api/settings/creditor", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/settings/creditor", creditorBody(creditorDE)
		}, 200},
		{"PATCH", "/api/mandates/{id}", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/mandates/" + created(e, admin).ID, map[string]any{"holder_name": "Neu"}
		}, 200},
		{"POST", "/api/mandates/{id}/revoke", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/mandates/" + created(e, admin).ID + "/revoke", map[string]any{"on": "2026-02-01"}
		}, 200},
		{"POST", "/api/mandates/{id}/form", func(e *env, admin *http.Cookie) (string, any) {
			e.setCreditor(admin)
			return "/api/mandates/" + created(e, admin).ID + "/form", map[string]any{"lang": "de"}
		}, 200},
		{"GET", "/api/mandates/{id}/prenotices", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/mandates/" + created(e, admin).ID + "/prenotices", nil
		}, 200},
		{"POST", "/api/mandates/{id}/holder-report", func(e *env, admin *http.Cookie) (string, any) {
			return "/api/mandates/" + created(e, admin).ID + "/holder-report", map[string]any{"lang": "en"}
		}, 200},
	}
}

// TestKeyStates: without a key file the mandate routes that write answer
// 503 and charges go on; the first start writes key_check; another key or
// a missing key_check with mandates stops creating, assigning, showing
// and charge runs with 409 and writes nothing.
func TestKeyStates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "beitraege.db")
	e := newEnvAt(t, path, dataKey(t, 1))
	e.exec(`SELECT 1`)
	var check string
	if err := e.db.QueryRow(`SELECT key_check FROM settings`).Scan(&check); err != nil || check != dataKey(t, 1).Check() {
		t.Fatalf("key_check %q %v", check, err)
	}
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	m := e.mandate(admin, mandateBody(ibanDE, anna, anna))
	e.setupRun(admin)
	e.close()

	writes := func(e *env, c *http.Cookie, only map[string]string) map[string]*httptest.ResponseRecorder {
		out := map[string]*httptest.ResponseRecorder{}
		for name, req := range map[string]struct {
			method, target string
			body           any
		}{
			"create":  {"POST", "/api/mandates", mandateBody(ibanAT, nil, ben)},
			"assign":  {"PUT", "/api/mandates/" + m.ID + "/payers", map[string]any{"members": []string{anna, cleo}}},
			"show":    {"POST", "/api/mandates/" + m.ID + "/iban", map[string]any{}},
			"delete":  {"DELETE", "/api/mandates/" + m.ID, nil},
			"preview": {"POST", "/api/charge-runs/preview", map[string]any{"period": "2027"}},
			"run":     {"POST", "/api/charge-runs", map[string]any{"period": "2027", "expect": map[string]any{"count": 4, "total_cents": 48000}}},
		} {
			if _, ok := only[name]; ok {
				out[name] = e.do(c, req.method, req.target, req.body)
			}
		}
		return out
	}
	for _, tc := range []struct {
		name string
		keys byte
		want map[string]string
	}{
		{"no key file", 0, map[string]string{"create": "503 key_unavailable", "assign": "503 key_unavailable", "show": "503 key_unavailable",
			"delete": "503 key_unavailable", "preview": "200", "run": "200"}},
		// DELETE needs no key material and goes on (TestEndMandate).
		{"another key", 2, map[string]string{"create": "409 key_changed", "assign": "409 key_changed", "show": "409 key_changed",
			"preview": "409 key_changed", "run": "409 key_changed"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Each case on a copy of the database, so that "run" of one
			// does not change the next.
			copyPath := filepath.Join(t.TempDir(), "beitraege.db")
			src := newEnvAt(t, path, dataKey(t, 1))
			src.exec(`VACUUM INTO ?`, copyPath)
			src.close()
			var e *env
			if tc.keys == 0 {
				e = newEnvAt(t, copyPath, nil)
			} else {
				e = newEnvAt(t, copyPath, dataKey(t, tc.keys))
			}
			e.core.SetMemberships(membership(anna, "dep-1", feeA, "2020-01-01"), membership(ben, "dep-1", feeA, "2020-01-01"),
				membership(cleo, "dep-1", feeA, "2020-01-01"), membership(dora, "dep-1", feeA, "2020-01-01"))
			c := e.signIn("sub-admin", allRights...)
			before := map[string]int{}
			for _, table := range []string{"mandates", "payers", "audit", "charges"} {
				before[table] = e.count(table)
			}
			for name, res := range writes(e, c, tc.want) {
				want := tc.want[name]
				var body struct {
					Error string `json:"error"`
				}
				_ = json.Unmarshal(res.Body.Bytes(), &body)
				got := fmt.Sprint(res.Code)
				if body.Error != "" {
					got += " " + body.Error
				}
				if got != want {
					t.Errorf("%s: %s, want %s", name, got, want)
				}
			}
			if tc.keys != 0 {
				for table, n := range before {
					if after := e.count(table); after != n {
						t.Errorf("%s: %d rows, before %d", table, after, n)
					}
				}
			}
			// Reading goes on, with the masked IBAN.
			list := decodeBody[[]store.Mandate](t, e.do(c, "GET", "/api/mandates", nil))
			if len(list) == 0 || list[0].IBAN != "DE89 •••• 3000" {
				t.Fatalf("list %+v", list)
			}
		})
	}

	// key_check NULL while there are mandates.
	e = newEnvAt(t, path, dataKey(t, 1))
	e.exec(`UPDATE settings SET key_check = NULL`)
	e.close()
	e = newEnvAt(t, path, dataKey(t, 1))
	wantError(t, e.do(e.signIn("sub-admin", allRights...), "POST", "/api/mandates/"+m.ID+"/iban", map[string]any{}), http.StatusConflict, "key_changed")
}

func TestCreateMandate(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	wantError(t, e.do(admin, "POST", "/api/mandates", mandateBody(ibanDE, nil, anna)), http.StatusConflict, "setup_missing")
	e.setPrefix(admin)
	noHolder := mandateBody(ibanDE, nil, anna)
	delete(noHolder, "holder_member")
	wantError(t, e.do(admin, "POST", "/api/mandates", noHolder), http.StatusBadRequest, "invalid")
	wantError(t, e.do(admin, "POST", "/api/mandates", mandateBody(ibanDE, nil, anna, stranger)), http.StatusBadRequest, "invalid")
	wantError(t, e.do(admin, "POST", "/api/mandates", mandateBody(ibanDE, stranger, anna)), http.StatusBadRequest, "invalid")
	e.exec(`INSERT INTO member_holds (member, held_since) VALUES (?, '2026-01-01T00:00:00.000Z')`, dora)
	wantError(t, e.do(admin, "POST", "/api/mandates", mandateBody(ibanDE, nil, anna, dora)), http.StatusConflict, "member_held")
	wantError(t, e.do(admin, "POST", "/api/mandates", mandateBody(ibanDE, dora, anna)), http.StatusConflict, "member_held")
	wantError(t, e.do(admin, "POST", "/api/mandates", mandateBody("CH93 0076 2011 6238 5295 7", nil, anna)), http.StatusBadRequest, "iban_outside_eea")
	if n := e.count("mandates"); n != 0 {
		t.Fatalf("%d mandates after refusals", n)
	}

	m1 := e.mandate(admin, mandateBody("de89 3704 0044 0532 0130 00", nil, anna, ben))
	w := e.do(admin, "POST", "/api/mandates", mandateBody(ibanDE, anna, cleo))
	if w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != `{"error":"iban_exists","reference":"VFL-1"}` {
		t.Fatalf("duplicate %d %s", w.Code, w.Body.String())
	}
	dup := mandateBody(ibanDE, anna, cleo)
	dup["allow_duplicate"] = true
	m2 := e.mandate(admin, dup)
	mustStatus(t, e.do(admin, "DELETE", "/api/mandates/"+m2.ID, nil), http.StatusNoContent)
	m3 := e.mandate(admin, mandateBody(ibanAT, nil, cleo))
	if m1.Reference != "VFL-1" || m2.Reference != "VFL-2" || m3.Reference != "VFL-3" || m1.HolderMember != nil || *m2.HolderMember != anna {
		t.Fatalf("references %+v %+v %+v", m1, m2, m3)
	}
	for _, p := range decodeBody[[]store.Payer](t, e.do(admin, "GET", "/api/payers", nil)) {
		want := m1.ID
		if p.Member == cleo {
			want = m3.ID
		}
		if p.Method != "DEBIT" || p.MandateID == nil || *p.MandateID != want {
			t.Errorf("payer %+v", p)
		}
	}
	got := decodeBody[store.Mandate](t, e.do(admin, "GET", "/api/mandates/"+m1.ID, nil))
	if got.IBAN != "DE89 •••• 3000" || got.HolderName != "Hildegard Kontoinhaberin" || got.SignedOn != "2026-01-15" || got.EndedOn != nil ||
		fmt.Sprint(got.Payers) != fmt.Sprint([]string{anna, ben}) {
		t.Fatalf("mandate %+v", got)
	}
	wantError(t, e.do(admin, "GET", "/api/mandates/none", nil), http.StatusNotFound, "not_found")
	var created int
	e.exec(`SELECT 1`)
	if err := e.db.QueryRow(`SELECT count(*) FROM audit WHERE action = 'MANDATE_CHANGED' AND sub = 'sub-admin' AND detail IN ('CREATED', 'DELETED')`).Scan(&created); err != nil || created != 4 {
		t.Fatalf("audit rows %d %v", created, err)
	}
}

// TestShowIBAN: the full IBAN only through POST …/iban, with no-store and
// one IBAN_SHOWN row; without that row no IBAN.
func TestShowIBAN(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	m := e.mandate(admin, mandateBody(ibanDE, nil, anna))
	reader := e.signIn("sub-reader", RightRead)
	for _, target := range []string{"/api/mandates", "/api/mandates/" + m.ID} {
		if body := e.do(reader, "GET", target, nil).Body.String(); strings.Contains(body, ibanDE) || !strings.Contains(body, "DE89 •••• 3000") {
			t.Errorf("%s: %s", target, body)
		}
	}
	kasse := e.signIn("sub-kasse", RightRead, RightCollect)
	w := e.do(kasse, "POST", "/api/mandates/"+m.ID+"/iban", map[string]any{})
	mustStatus(t, w, http.StatusOK)
	if strings.TrimSpace(w.Body.String()) != `{"iban":"`+ibanDE+`"}` || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s %v", w.Body.String(), w.Header())
	}
	e.exec(`SELECT 1`)
	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM audit WHERE action = 'IBAN_SHOWN' AND sub = 'sub-kasse' AND object_id = ? AND at <> ''`, m.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("IBAN_SHOWN rows %d %v", n, err)
	}
	wantError(t, e.do(kasse, "POST", "/api/mandates/none/iban", map[string]any{}), http.StatusNotFound, "not_found")
	// The audit log fails: no IBAN.
	e.exec(`CREATE TRIGGER audit_fails BEFORE INSERT ON audit BEGIN SELECT RAISE(ABORT, 'disk full'); END`)
	w = e.do(kasse, "POST", "/api/mandates/"+m.ID+"/iban", map[string]any{})
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), ibanDE) || strings.Contains(e.logs.String(), ibanDE) {
		t.Fatalf("audit failed: %d %s", w.Code, w.Body.String())
	}
}

// TestEndMandate: changing or deleting the last payer, or assigning none,
// ends the mandate; an ended one takes no payers; a collected one cannot
// be deleted.
func TestEndMandate(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	ended := func(id string) bool {
		t.Helper()
		m := decodeBody[store.Mandate](t, e.do(admin, "GET", "/api/mandates/"+id, nil))
		var retain *string
		e.exec(`SELECT 1`)
		if err := e.db.QueryRow(`SELECT retain_until FROM mandates WHERE id = ?`, id).Scan(&retain); err != nil {
			t.Fatal(err)
		}
		if (m.EndedOn == nil) != (retain == nil) {
			t.Fatalf("ended_on %v retain_until %v", m.EndedOn, retain)
		}
		return m.EndedOn != nil
	}
	a := e.mandate(admin, mandateBody(ibanDE, nil, anna))
	mustStatus(t, e.do(admin, "PUT", "/api/payers/"+anna, map[string]any{"method": "TRANSFER"}), http.StatusOK)
	b := e.mandate(admin, mandateBody(ibanAT, nil, ben))
	mustStatus(t, e.do(admin, "DELETE", "/api/payers/"+ben, nil), http.StatusNoContent)
	c := e.mandate(admin, mandateBody(makeIBAN("DE", "500105175407324931"), nil, cleo, dora))
	mustStatus(t, e.do(admin, "PUT", "/api/mandates/"+c.ID+"/payers", map[string]any{"members": []string{cleo}}), http.StatusOK)
	if ended(c.ID) {
		t.Fatal("ended with a payer left")
	}
	mustStatus(t, e.do(admin, "PUT", "/api/mandates/"+c.ID+"/payers", map[string]any{"members": []string{}}), http.StatusOK)
	for _, id := range []string{a.ID, b.ID, c.ID} {
		if !ended(id) {
			t.Errorf("%s not ended", id)
		}
	}
	wantError(t, e.do(admin, "PUT", "/api/mandates/"+c.ID+"/payers", map[string]any{"members": []string{cleo}}), http.StatusConflict, "mandate_ended")
	wantError(t, e.do(admin, "PUT", "/api/mandates/none/payers", map[string]any{"members": []string{cleo}}), http.StatusNotFound, "not_found")
	d := e.mandate(admin, mandateBody(makeIBAN("AT", "1100000123456789"), nil, anna))
	e.exec(`UPDATE mandates SET last_collected_on = '2026-10-01' WHERE id = ?`, d.ID)
	wantError(t, e.do(admin, "DELETE", "/api/mandates/"+d.ID, nil), http.StatusConflict, "collected")
	wantError(t, e.do(admin, "DELETE", "/api/mandates/none", nil), http.StatusNotFound, "not_found")
}

func TestMandateInvalid(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-admin", allRights...)
	e.setPrefix(admin)
	many := []string{}
	for i := range 21 {
		many = append(many, fmt.Sprintf("Member%02dxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", i))
	}
	with := func(field string, value any) map[string]any {
		b := mandateBody(ibanDE, nil, anna)
		b[field] = value
		return b
	}
	for name, body := range map[string]map[string]any{
		"name too long":     with("holder_name", strings.Repeat("a", 71)),
		"name empty":        with("holder_name", " "),
		"name with newline": with("holder_name", "Hilde\nKonto"),
		"name with tab":     with("holder_name", "Hilde\tKonto"),
		"no name":           with("holder_name", nil),
		"signed tomorrow":   with("signed_on", "2999-01-01"),
		"signed long ago":   with("signed_on", "1999-12-31"),
		"signed not a day":  with("signed_on", "2026-02-30"),
		"21 members":        with("members", many),
		"no members":        with("members", []string{}),
		"members missing":   with("members", nil),
		"members twice":     with("members", []string{anna, anna}),
		"member no form":    with("members", []string{"a b"}),
		"holder no form":    with("holder_member", "a b"),
		"holder a number":   with("holder_member", 7),
		"iban checksum":     with("iban", "DE89370400440532013001"),
		"iban missing":      with("iban", nil),
		"unknown field":     with("bic", "COBADEFFXXX"),
	} {
		w := e.do(admin, "POST", "/api/mandates", body)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"invalid"`) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "0532013") {
			t.Errorf("%s: answer holds the IBAN", name)
		}
	}
	mustStatus(t, e.do(admin, "POST", "/api/mandates", with("holder_name", strings.Repeat("ä", 70))), http.StatusCreated)
	m := decodeBody[[]store.Mandate](t, e.do(admin, "GET", "/api/mandates", nil))[0]
	for _, body := range []any{
		map[string]any{"members": many},
		map[string]any{},
		map[string]any{"members": []string{anna, anna}},
	} {
		wantError(t, e.do(admin, "PUT", "/api/mandates/"+m.ID+"/payers", body), http.StatusBadRequest, "invalid")
	}
	wantError(t, e.do(admin, "PUT", "/api/mandates/"+m.ID+"/payers", map[string]any{"members": []string{stranger}}), http.StatusBadRequest, "invalid")
}

// mandateFamily: Anna holds the account of mandate VFL-1 and pays herself
// and her child Ben (payer Anna) through it; Cleo's parent is no member
// and holds VFL-2 for Cleo; Dora pays herself through Anna's account
// (VFL-3, holder Anna).
func (e *env) mandateFamily(c *http.Cookie) (vfl1, vfl2, vfl3 store.Mandate) {
	e.t.Helper()
	e.setPrefix(c)
	mustStatus(e.t, e.do(c, "PUT", "/api/payers/"+ben, map[string]any{"method": "DEBIT", "payer_member": anna}), http.StatusOK)
	vfl1 = e.mandate(c, mandateBody(ibanDE, anna, anna, ben))
	vfl2 = e.mandate(c, mandateBody(ibanAT, nil, cleo))
	b := mandateBody(ibanDE, anna, dora)
	b["allow_duplicate"] = true
	vfl3 = e.mandate(c, b)
	return vfl1, vfl2, vfl3
}

// TestMandateExport: the full IBAN and the holder only for the account
// holder, else the reference and ••••1234; with another key
// iban_unreadable.
func TestMandateExport(t *testing.T) {
	e := newEnv(t)
	admin := e.signIn("sub-kasse", allRights...)
	vfl1, vfl2, vfl3 := e.mandateFamily(admin)
	anna1, body := e.memberExport(anna)
	if len(anna1.Mandates) != 2 || anna1.Mandates[0].Reference != vfl1.Reference || !anna1.Mandates[0].PaysThrough ||
		anna1.Mandates[0].AccountHolder == nil || *anna1.Mandates[0].AccountHolder.IBAN != ibanDE || anna1.Mandates[0].AccountHolder.Name != "Hildegard Kontoinhaberin" ||
		anna1.Mandates[1].Reference != vfl3.Reference || anna1.Mandates[1].PaysThrough || anna1.Mandates[1].AccountHolder == nil {
		t.Fatalf("anna %s", body)
	}
	for member, ref := range map[string]string{ben: vfl1.Reference, cleo: vfl2.Reference, dora: vfl3.Reference} {
		ex, body := e.memberExport(member)
		if len(ex.Mandates) != 1 || ex.Mandates[0].Reference != ref || !ex.Mandates[0].PaysThrough || ex.Mandates[0].AccountHolder != nil ||
			!strings.HasPrefix(ex.Mandates[0].IBAN, "••••") {
			t.Errorf("%s: %s", member, body)
		}
		for _, secret := range []string{ibanDE, ibanAT, "Hildegard", "DE89", "AT61"} {
			if strings.Contains(body, secret) {
				t.Errorf("export of %s holds %s", member, secret)
			}
		}
	}
	e.close()
	other := newEnvAt(t, e.path, dataKey(t, 2))
	ex, body := other.memberExport(anna)
	if h := ex.Mandates[0].AccountHolder; h == nil || h.IBAN != nil || !h.IBANUnreadable || !strings.Contains(body, `"iban":null,"iban_unreadable":true`) {
		t.Fatalf("another key: %s", body)
	}
	other.close()
	none := newEnvAt(t, e.path, nil)
	if ex, body := none.memberExport(anna); ex.Mandates[0].AccountHolder == nil || !ex.Mandates[0].AccountHolder.IBANUnreadable {
		t.Fatalf("no key: %s", body)
	}
}

// TestMandateErase goes through the cases of docs/konzept-beitraege.md,
// section 8.
func TestMandateErase(t *testing.T) {
	type state struct {
		status  string
		holder  bool
		payers  int
		deleted bool
	}
	for _, tc := range []struct {
		name     string
		member   string
		collect  string // mandate whose last_collected_on is three months ago
		retained string
		want     map[string]state // by reference
	}{
		{"pays herself, holds two accounts, pays for her child", anna, "", "[mandates]", map[string]state{
			"VFL-1": {deleted: true}, "VFL-2": {"ACTIVE", false, 1, false}, "VFL-3": {"ACTIVE", false, 1, false}}},
		{"child with a parent who is a member", ben, "", "[]", map[string]state{
			"VFL-1": {"ACTIVE", true, 1, false}, "VFL-2": {"ACTIVE", false, 1, false}, "VFL-3": {"ACTIVE", true, 1, false}}},
		{"child with the mandate of a parent who is no member", cleo, "", "[]", map[string]state{
			"VFL-1": {"ACTIVE", true, 2, false}, "VFL-2": {deleted: true}, "VFL-3": {"ACTIVE", true, 1, false}}},
		{"second member on the mandate of another", dora, "", "[]", map[string]state{
			"VFL-1": {"ACTIVE", true, 2, false}, "VFL-2": {"ACTIVE", false, 1, false}, "VFL-3": {deleted: true}}},
		{"mandate collected three months ago", cleo, "VFL-2", "[mandates]", map[string]state{
			"VFL-1": {"ACTIVE", true, 2, false}, "VFL-2": {"REVOKED", false, 0, false}, "VFL-3": {"ACTIVE", true, 1, false}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			admin := e.signIn("sub-kasse", allRights...)
			e.mandateFamily(admin)
			if tc.collect != "" {
				e.exec(`UPDATE mandates SET last_collected_on = date('now', '-3 months') WHERE reference = ?`, tc.collect)
			}
			w := e.vosCall("POST", "/vos/erase?subject="+url.QueryEscape(tc.member)+"&subject_kind=member")
			mustStatus(t, w, http.StatusOK)
			if got := fmt.Sprint(decodeBody[struct {
				Retained []string `json:"retained"`
			}](t, w).Retained); got != tc.retained {
				t.Errorf("retained %s, want %s", got, tc.retained)
			}
			got := map[string]store.Mandate{}
			for _, m := range decodeBody[[]store.Mandate](t, e.do(admin, "GET", "/api/mandates", nil)) {
				got[m.Reference] = m
				for _, p := range m.Payers {
					if p == tc.member {
						t.Errorf("%s still pays through %s", tc.member, m.Reference)
					}
				}
				if m.HolderMember != nil && *m.HolderMember == tc.member {
					t.Errorf("%s still holds %s", tc.member, m.Reference)
				}
			}
			for ref, want := range tc.want {
				m, ok := got[ref]
				if want.deleted {
					if ok {
						t.Errorf("%s not deleted: %+v", ref, m)
					}
					continue
				}
				if !ok || m.Status != want.status || (m.HolderMember != nil) != want.holder || len(m.Payers) != want.payers ||
					(m.EndedOn != nil) != (want.status != "ACTIVE") {
					t.Errorf("%s: %+v, want %+v", ref, m, want)
				}
			}
			for _, p := range decodeBody[[]store.Payer](t, e.do(admin, "GET", "/api/payers", nil)) {
				if p.Member == tc.member || (p.PayerMember != nil && *p.PayerMember == tc.member) {
					t.Errorf("payer row %+v", p)
				}
				if p.PayerMember == nil && p.Member == ben && tc.member == anna && p.MandateID != nil {
					t.Errorf("Ben keeps the mandate of Anna: %+v", p)
				}
			}
			// What mandate_holds keeps shows in the export: reference and
			// last four, nothing of the account holder.
			after, body := e.memberExport(tc.member)
			if after.Payer != nil || (len(after.Mandates) != 0) != (tc.retained == "[mandates]") {
				t.Errorf("export after erase %s", body)
			}
			for _, m := range after.Mandates {
				if !m.Held || m.PaysThrough || m.AccountHolder != nil || !strings.HasPrefix(m.IBAN, "••••") {
					t.Errorf("held mandate in export %+v", m)
				}
			}
		})
	}
}

// TestMandateAccount: the export of an account has the mandates it wrote
// (without IBAN and holder) and its audit rows; erasing it clears
// created_by_sub and updated_by_sub, the audit rows keep sub.
func TestMandateAccount(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	vfl1, _, _ := e.mandateFamily(kasse)
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+vfl1.ID+"/iban", map[string]any{}), http.StatusOK)
	w := e.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	doc := decodeBody[exportDoc[store.AccountExport]](t, w)
	if len(doc.Data.MandatesWritten) != 3 || doc.Data.MandatesWritten[0].Reference != "VFL-1" || !doc.Data.MandatesWritten[0].Created ||
		len(doc.Data.Audit) != 4 || doc.Data.Audit[3].Action != "IBAN_SHOWN" {
		t.Fatalf("export %s", w.Body.String())
	}
	for _, secret := range []string{ibanDE, ibanAT, "Hildegard", "3000", anna, ben, cleo, dora} {
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("export of the account holds %s", secret)
		}
	}
	w = e.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if got := strings.TrimSpace(w.Body.String()); got != `{"contract":"vos-erase.v1","module":"beitraege","subject_kind":"account","status":"erased","retained":["audit"]}` {
		t.Fatalf("erase %s", got)
	}
	e.exec(`SELECT 1`)
	var subs, audit int
	if err := e.db.QueryRow(`SELECT count(*) FROM mandates WHERE created_by_sub IS NOT NULL OR updated_by_sub IS NOT NULL`).Scan(&subs); err != nil || subs != 0 {
		t.Fatalf("subs left %d %v", subs, err)
	}
	if err := e.db.QueryRow(`SELECT count(*) FROM audit WHERE sub = 'sub-kasse'`).Scan(&audit); err != nil || audit != 4 {
		t.Fatalf("audit %d %v", audit, err)
	}
	doc = decodeBody[exportDoc[store.AccountExport]](t, e.vosCall("GET", "/vos/export?subject=sub-kasse"))
	if len(doc.Data.MandatesWritten) != 0 || len(doc.Data.Audit) != 4 {
		t.Fatalf("export after erase %+v", doc.Data)
	}
}

// TestMandateLogs: creating, showing, assigning, deleting, erasure,
// export and the purge leave no IBAN or part of it, no name, reference,
// pseudonym or subject in the log.
func TestMandateLogs(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.setPrefix(kasse)
	iban := makeIBAN("DE", "765432109876543219")
	body := mandateBody(iban, anna, anna, ben)
	body["holder_name"] = "Walburga Zahlerin"
	m := e.mandate(kasse, body)
	wantError(t, e.do(kasse, "POST", "/api/mandates", body), http.StatusConflict, "iban_exists")
	wantError(t, e.do(kasse, "POST", "/api/mandates", mandateBody(iban[:10]+"9"+iban[11:], nil, anna)), http.StatusBadRequest, "invalid")
	mustStatus(t, e.do(kasse, "POST", "/api/mandates/"+m.ID+"/iban", map[string]any{}), http.StatusOK)
	mustStatus(t, e.do(kasse, "PUT", "/api/mandates/"+m.ID+"/payers", map[string]any{"members": []string{anna, cleo}}), http.StatusOK)
	other := e.mandate(kasse, mandateBody(makeIBAN("AT", "1234567890123456"), nil, dora))
	mustStatus(t, e.do(kasse, "DELETE", "/api/mandates/"+other.ID, nil), http.StatusNoContent)
	for _, s := range []string{anna, cleo} {
		mustStatus(t, e.vosCall("GET", "/vos/export?subject="+s+"&subject_kind=member"), http.StatusOK)
	}
	mustStatus(t, e.vosCall("GET", "/vos/export?subject=sub-kasse"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+cleo+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+anna+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	if _, err := e.store.PurgeMandates(t.Context()); err != nil {
		t.Fatal(err)
	}
	logs := e.logs.String()
	if !strings.Contains(logs, `"route":"/api/mandates/{id}/iban"`) || !strings.Contains(logs, `"mandates_deleted":1`) {
		t.Fatalf("expected lines missing:\n%s", logs)
	}
	for _, secret := range []string{iban, iban[4:], iban[:12], iban[8:16], iban[len(iban)-4:], iban[len(iban)-8:], "Walburga", "Zahlerin",
		m.Reference, "VFL-", m.ID, other.ID, anna, ben, cleo, dora, "sub-kasse"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestMandateLogsBrokenDate: a mandate with a damaged last_collected_on
// fails the erasure without its ID in the log.
func TestMandateLogsBrokenDate(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.setPrefix(kasse)
	m := e.mandate(kasse, mandateBody(makeIBAN("DE", "765432109876543219"), nil, anna))
	e.exec(`UPDATE mandates SET last_collected_on = 'kaputt' WHERE id = ?`, m.ID)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+anna+"&subject_kind=member"), http.StatusInternalServerError)
	logs := e.logs.String()
	if !strings.Contains(logs, "last_collected_on is not a date") {
		t.Fatalf("expected error line missing:\n%s", logs)
	}
	if strings.Contains(logs, m.ID) {
		t.Errorf("log holds the mandate ID:\n%s", logs)
	}
}
