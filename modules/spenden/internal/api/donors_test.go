package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/coredir"
	"github.com/vereinos/vereinos/modules/spenden/internal/daily"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// pseudo is a pseudonym of 43 characters starting with name.
func pseudo(name string) string { return name + strings.Repeat("_", 43-len(name)) }

var (
	memberA = pseudo("memberA")
	memberB = pseudo("memberB")
)

type donorBody struct {
	store.Donor
	PossibleDuplicates []string `json:"possible_duplicates"`
}

// donor enters a donor with cookie and returns it.
func (e *env) donor(cookie *http.Cookie, body any) donorBody {
	e.t.Helper()
	w := e.do(cookie, "POST", "/api/donors", body)
	if w.Code != http.StatusCreated && w.Code != http.StatusOK {
		e.t.Fatalf("POST /api/donors: %d %s", w.Code, w.Body.String())
	}
	return decodeBody[donorBody](e.t, w)
}

func external(name, street, postcode, city string) map[string]any {
	return map[string]any{"name": name, "address": map[string]any{"street": street, "postcode": postcode, "city": city}}
}

// donation is a POST /api/donations for donorID; member asks the
// question of members.
func donation(donorID string, member bool) map[string]any {
	d := map[string]any{"donor_id": donorID, "received_on": "2026-11-01", "amount_cents": 5000, "method": "TRANSFER", "consideration": false}
	if member {
		d["member_obligation"] = false
	}
	return d
}

// dbText is the database file with its WAL, as text.
func (e *env) dbText() string {
	e.t.Helper()
	var b strings.Builder
	for _, p := range []string{e.path, e.path + "-wal"} {
		raw, err := os.ReadFile(p)
		if err != nil && !os.IsNotExist(err) {
			e.t.Fatal(err)
		}
		b.Write(raw)
	}
	return b.String()
}

// TestDonorRights: every new route without a session 401, without its
// right 403, with it 2xx (AK 3).
func TestDonorRights(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA, memberB)
	kasse := e.signIn("sub-kasse", allRights...)
	ext := e.donor(kasse, external("Erika Extern", "Weg 1", "09111", "Chemnitz"))
	del := e.donor(kasse, external("Zum Löschen", "Weg 2", "09111", "Chemnitz"))
	mem := e.donor(kasse, map[string]any{"member": memberA})
	w := e.do(kasse, "POST", "/api/donations", donation(mem.ID, true))
	mustStatus(t, w, http.StatusCreated)
	d := decodeBody[store.Donation](t, w)
	for _, tc := range []struct {
		method, target string
		right          string
		body           any
		ok             int
	}{
		{"GET", "/api/members", RightManage, nil, 200},
		{"GET", "/api/donors", RightRead, nil, 200},
		{"GET", "/api/donors/" + ext.ID, RightRead, nil, 200},
		{"POST", "/api/donors", RightManage, map[string]any{"member": memberB}, 201},
		{"PUT", "/api/donors/" + ext.ID, RightManage, external("Erika Extern", "Weg 3", "09111", "Chemnitz"), 200},
		{"DELETE", "/api/donors/" + del.ID, RightManage, nil, 204},
		{"GET", "/api/donors/" + ext.ID + "/address", RightConfirm, nil, 200},
		{"GET", "/api/donations?year=2026", RightRead, nil, 200},
		{"POST", "/api/donations", RightManage, donation(mem.ID, true), 201},
		{"POST", "/api/donations/" + d.ID + "/cancel", RightManage, map[string]any{"reason": "ENTRY_ERROR"}, 201},
	} {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			wantError(t, e.do(nil, tc.method, tc.target, tc.body), http.StatusUnauthorized, "unauthorized")
			var others []string
			for _, r := range allRights {
				if r != tc.right {
					others = append(others, r)
				}
			}
			wantError(t, e.do(e.signIn("sub-other", others...), tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
			with := e.signIn("sub-with", tc.right)
			if tc.method != "GET" {
				wantError(t, e.doOrigin(with, "https://evil.example", tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
			}
			mustStatus(t, e.do(with, tc.method, tc.target, tc.body), tc.ok)
		})
	}
	// The full address needs spenden.bestaetigen, not spenden.verwalten.
	wantError(t, e.do(e.signIn("sub-manage", RightRead, RightManage), "GET", "/api/donors/"+ext.ID+"/address", nil), http.StatusForbidden, "forbidden")
}

// TestMemberDonor: the pseudonym is checked against the register, the
// call is idempotent, and no name or member number reaches the database
// (AK 4).
func TestMemberDonor(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA)
	kasse := e.signIn("sub-kasse", allRights...)
	members := decodeBody[[]map[string]any](t, e.do(kasse, "GET", "/api/members", nil))
	if len(members) != 1 || members[0]["member"] != memberA || members[0]["given_name"] != "Vorname0" || members[0]["family_name"] != "Nachname0" ||
		members[0]["member_number"] != "M-4711-0" || len(members[0]) != 4 {
		t.Fatalf("members %v", members)
	}
	wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberB}), http.StatusUnprocessableEntity, "unknown_member")
	wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": "short"}), http.StatusBadRequest, "invalid")
	wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberA, "name": "X"}), http.StatusBadRequest, "invalid")
	w := e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberA})
	mustStatus(t, w, http.StatusCreated)
	first := decodeBody[donorBody](t, w)
	if first.Kind != "member" || first.Member == nil || *first.Member != memberA || first.Name != nil || first.Address != nil {
		t.Fatalf("%+v", first)
	}
	w = e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberA})
	mustStatus(t, w, http.StatusOK)
	if again := decodeBody[donorBody](t, w); again.ID != first.ID {
		t.Fatalf("second POST gave %s", again.ID)
	}
	wantError(t, e.do(kasse, "PUT", "/api/donors/"+first.ID, map[string]any{"name": "X"}), http.StatusConflict, "is_member")
	wantError(t, e.do(kasse, "GET", "/api/donors/"+first.ID+"/address", nil), http.StatusConflict, "is_member")
	for _, plain := range []string{"Vorname", "Nachname", "M-4711"} {
		if strings.Contains(e.dbText(), plain) {
			t.Errorf("database holds %q", plain)
		}
	}
	if !strings.Contains(e.dbText(), memberA) {
		t.Fatal("dbText reads nothing")
	}
}

// TestMembersCoreDown: without a register the list is 503.
func TestMembersCoreDown(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetRegisterStatus(http.StatusBadGateway)
	kasse := e.signIn("sub-kasse", allRights...)
	wantError(t, e.do(kasse, "GET", "/api/members", nil), http.StatusServiceUnavailable, "core_unavailable")
	wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberA}), http.StatusServiceUnavailable, "core_unavailable")
}

// TestExternalDonor: masked address for spenden.lesen, the full one with
// ADDRESS_SHOWN and no-store, duplicates by match_hmac, nothing in plain
// text (AK 5, 6).
func TestExternalDonor(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	first := e.donor(kasse, external("Müller, Hans", "Kastanienallee 77", "09111", "Oberwiesenthal"))
	if len(first.PossibleDuplicates) != 0 {
		t.Fatalf("%+v", first)
	}
	if second := e.donor(kasse, external("mueller hans", "Lindenweg 3", "09 111", "Chemnitz")); len(second.PossibleDuplicates) != 1 || second.PossibleDuplicates[0] != first.ID {
		t.Fatalf("duplicates %v", second.PossibleDuplicates)
	}
	if third := e.donor(kasse, external("mueller hans", "Lindenweg 3", "01067", "Dresden")); len(third.PossibleDuplicates) != 0 {
		t.Fatalf("other postcode %v", third.PossibleDuplicates)
	}
	reader := e.signIn("sub-read", RightRead)
	w := e.do(reader, "GET", "/api/donors/"+first.ID, nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"address":{"street":null,"postcode":"09111","city":"Oberwiesenthal"}`) || strings.Contains(w.Body.String(), "Kastanien") {
		t.Fatalf("masked %s", w.Body.String())
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'ADDRESS_SHOWN'`); n != int64(0) {
		t.Fatal("audit before showing")
	}
	w = e.do(e.signIn("sub-confirm", RightRead, RightConfirm), "GET", "/api/donors/"+first.ID+"/address", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"street":"Kastanienallee 77"`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("address %s %v", w.Body.String(), w.Header())
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'ADDRESS_SHOWN' AND object_id = ? AND sub = 'sub-confirm'`, first.ID); n != int64(1) {
		t.Fatalf("ADDRESS_SHOWN %v", n)
	}
	for _, plain := range []string{"Kastanienallee", "Oberwiesenthal", "Lindenweg"} {
		if strings.Contains(e.dbText(), plain) {
			t.Errorf("database holds %q", plain)
		}
	}
	for _, body := range []any{
		map[string]any{"name": ""},
		map[string]any{"name": strings.Repeat("x", 101)},
		map[string]any{"name": "a‮b"},
		map[string]any{"name": "X", "address": map[string]any{"street": "S", "postcode": "12345678901", "city": "C"}},
		map[string]any{"name": "X", "address": map[string]any{"street": "S", "postcode": "1", "city": "C", "country": "Deutschland"}},
		map[string]any{"name": "X", "address": map[string]any{"street": "S", "postcode": "1", "city": "C", "zip": "1"}},
		map[string]any{"name": "X", "email": "x@example.org"},
		map[string]any{},
	} {
		wantError(t, e.do(kasse, "POST", "/api/donors", body), http.StatusBadRequest, "invalid")
	}
	w = e.do(kasse, "PUT", "/api/donors/"+first.ID, map[string]any{"name": "Müller Hans", "address": map[string]any{"street": "Neu 1", "postcode": "01067", "city": "Dresden", "country": "DE"}})
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.Donor](t, w); *got.Name != "Müller Hans" || got.Address.City != "Dresden" {
		t.Fatalf("%+v", got)
	}
	if third := e.donor(kasse, external("Müller Hans", "X", "01067", "Dresden")); len(third.PossibleDuplicates) != 2 {
		t.Fatalf("match_hmac not recomputed: %v", third.PossibleDuplicates)
	}
	wantError(t, e.do(kasse, "PUT", "/api/donors/99999999-9999-4999-8999-999999999999", map[string]any{"name": "X"}), http.StatusNotFound, "not_found")
}

// TestExternalKey: without the data key 503, with another key 409.
func TestExternalKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spenden.db")
	e := newEnvAt(t, path, "2026-11-24", store.Options{Key: dataKey(t, 1)})
	kasse := e.signIn("sub-kasse", allRights...)
	ext := e.donor(kasse, external("Erika", "Weg 1", "09111", "Chemnitz"))
	e.store.Close()
	for _, tc := range []struct {
		name   string
		key    byte
		status int
		code   string
	}{{"none", 0, 503, "key_unavailable"}, {"other", 2, 409, "key_changed"}} {
		t.Run(tc.name, func(t *testing.T) {
			o := store.Options{}
			if tc.key != 0 {
				o.Key = dataKey(t, tc.key)
			}
			e := newEnvAt(t, path, "2026-11-24", o)
			kasse := e.signIn("sub-kasse", allRights...)
			wantError(t, e.do(kasse, "POST", "/api/donors", external("X", "S", "1", "C")), tc.status, tc.code)
			wantError(t, e.do(kasse, "PUT", "/api/donors/"+ext.ID, external("X", "S", "1", "C")), tc.status, tc.code)
			wantError(t, e.do(kasse, "GET", "/api/donors/"+ext.ID+"/address", nil), tc.status, tc.code)
			w := e.do(kasse, "GET", "/api/donors", nil)
			mustStatus(t, w, http.StatusOK)
			if !strings.Contains(w.Body.String(), `"address":null`) {
				t.Fatalf("%s", w.Body.String())
			}
			// Money for an existing donor needs no key.
			mustStatus(t, e.do(kasse, "POST", "/api/donations", donation(ext.ID, false)), http.StatusCreated)
		})
	}
}

// TestDonationInvalid: every rule of POST /api/donations (AK 7).
func TestDonationInvalid(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA)
	kasse := e.signIn("sub-kasse", allRights...)
	ext := e.donor(kasse, external("Erika", "Weg 1", "09111", "Chemnitz"))
	for _, tc := range []struct {
		name  string
		field string
		value any
	}{
		{"amount 0", "amount_cents", 0},
		{"negative", "amount_cents", -1},
		{"too much", "amount_cents", 1_000_000_000},
		{"fraction", "amount_cents", 1.5},
		{"in the future", "received_on", "2026-11-25"},
		{"too old", "received_on", "2017-12-31"},
		{"no day", "received_on", "2026-02-30"},
		{"method", "method", "CHEQUE"},
		{"earmark 101", "earmark", strings.Repeat("x", 101)},
		{"earmark control", "earmark", "Jugend\u0007"},
		{"earmark empty", "earmark", " "},
		{"unknown field", "receipt", true},
		{"no donor", "donor_id", ""},
		{"consideration as text", "consideration", "nein"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := donation(ext.ID, false)
			body[tc.field] = tc.value
			wantError(t, e.do(kasse, "POST", "/api/donations", body), http.StatusBadRequest, "invalid")
		})
	}
	ok := donation(ext.ID, false)
	ok["received_on"], ok["amount_cents"], ok["earmark"] = "2018-01-01", 999_999_999, strings.Repeat("ü", 100)
	mustStatus(t, e.do(kasse, "POST", "/api/donations", ok), http.StatusCreated)
	wantError(t, e.do(kasse, "POST", "/api/donations", donation("99999999-9999-4999-8999-999999999999", false)), http.StatusNotFound, "not_found")
	// A member erased by the core with donations is blocked.
	mem := e.donor(kasse, map[string]any{"member": memberA})
	mustStatus(t, e.do(kasse, "POST", "/api/donations", donation(mem.ID, true)), http.StatusCreated)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member"), http.StatusOK)
	wantError(t, e.do(kasse, "POST", "/api/donations", donation(mem.ID, true)), http.StatusConflict, "donor_blocked")
	wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberA}), http.StatusConflict, "donor_blocked")
	if got := decodeBody[store.Donor](t, e.do(kasse, "GET", "/api/donors/"+mem.ID, nil)); !got.Blocked {
		t.Fatal("not blocked")
	}
	wantError(t, e.do(kasse, "GET", "/api/donations?year=26", nil), http.StatusBadRequest, "invalid")
}

// TestR11: every combination of donor kind and answers (AK 8, Prüfpunkt
// R11-a to R11-e).
func TestR11(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA)
	kasse := e.signIn("sub-kasse", allRights...)
	mem := e.donor(kasse, map[string]any{"member": memberA})
	ext := e.donor(kasse, external("Erika", "Weg 1", "09111", "Chemnitz"))
	answers := []any{true, false, nil, "missing"}
	for _, member := range []bool{true, false} {
		for _, cons := range answers {
			for _, obl := range answers {
				name := fmt.Sprintf("member=%v consideration=%v obligation=%v", member, cons, obl)
				t.Run(name, func(t *testing.T) {
					id := ext.ID
					if member {
						id = mem.ID
					}
					body := map[string]any{"donor_id": id, "received_on": "2026-11-01", "amount_cents": 100, "method": "CASH"}
					if cons != "missing" {
						body["consideration"] = cons
					}
					if obl != "missing" {
						body["member_obligation"] = obl
					}
					consSet, oblSet := cons == true || cons == false, obl == true || obl == false
					w := e.do(kasse, "POST", "/api/donations", body)
					switch {
					case !member && oblSet:
						wantError(t, w, http.StatusBadRequest, "invalid") // R11-e
						return
					case !consSet, member && !oblSet:
						wantError(t, w, http.StatusBadRequest, "question_unanswered") // R11-a, R11-c
						return
					}
					mustStatus(t, w, http.StatusCreated)
					d := decodeBody[map[string]any](t, w)
					var notice any
					switch {
					case cons == true:
						notice = "sponsoring" // R11-b
					case obl == true:
						notice = "member_obligation" // R11-d
					}
					if d["receiptable"] != (notice == nil) || d["notice"] != notice {
						t.Fatalf("receiptable %v notice %v, want notice %v", d["receiptable"], d["notice"], notice)
					}
				})
			}
		}
	}
}

// TestCancelDonation: the cancellation row, the original afterwards and
// the conflicts (AK 9, R11-f).
func TestCancelDonation(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	ext := e.donor(kasse, external("Erika", "Weg 1", "09111", "Chemnitz"))
	orig := decodeBody[store.Donation](t, e.do(kasse, "POST", "/api/donations", donation(ext.ID, false)))
	if !orig.Receiptable || orig.Notice != nil {
		t.Fatalf("%+v", orig)
	}
	wantError(t, e.do(kasse, "POST", "/api/donations/"+orig.ID+"/cancel", map[string]any{"reason": "MISTAKE"}), http.StatusBadRequest, "invalid")
	w := e.do(kasse, "POST", "/api/donations/"+orig.ID+"/cancel", map[string]any{"reason": "RETURNED"})
	mustStatus(t, w, http.StatusCreated)
	c := decodeBody[store.Donation](t, w)
	if c.AmountCents != -5000 || *c.CancelsID != orig.ID || *c.CancelReason != "RETURNED" || c.RetainUntil != orig.RetainUntil || c.Receiptable {
		t.Fatalf("%+v", c)
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'DONATION_CHANGED' AND detail = 'CANCELLED' AND object_id = ?`, orig.ID); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	list := decodeBody[[]store.Donation](t, e.do(kasse, "GET", "/api/donations?donor_id="+ext.ID, nil))
	if len(list) != 2 || list[0].ID != orig.ID || !list[0].Cancelled || list[0].Receiptable || list[1].ID != c.ID {
		t.Fatalf("%+v", list)
	}
	wantError(t, e.do(kasse, "POST", "/api/donations/"+orig.ID+"/cancel", map[string]any{"reason": "OTHER"}), http.StatusConflict, "already_cancelled")
	wantError(t, e.do(kasse, "POST", "/api/donations/"+c.ID+"/cancel", map[string]any{"reason": "OTHER"}), http.StatusConflict, "is_cancellation")
	wantError(t, e.do(kasse, "POST", "/api/donations/99999999-9999-4999-8999-999999999999/cancel", map[string]any{"reason": "OTHER"}), http.StatusNotFound, "not_found")
	wantError(t, e.do(kasse, "DELETE", "/api/donors/"+ext.ID, nil), http.StatusConflict, "in_use")
	if got := decodeBody[store.Donor](t, e.do(kasse, "GET", "/api/donors/"+ext.ID, nil)); got.DonationCount != 1 {
		t.Fatalf("donation_count %d", got.DonationCount)
	}
}

// TestMemberExportErase: export and erase of a member without and with
// donations (AK 12).
func TestMemberExportErase(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA, memberB)
	kasse := e.signIn("sub-kasse", allRights...)
	a := e.donor(kasse, map[string]any{"member": memberA})
	mustStatus(t, e.do(kasse, "POST", "/api/donations", donation(a.ID, true)), http.StatusCreated)
	b := e.donor(kasse, map[string]any{"member": memberB})
	w := e.vosCall("GET", "/vos/export?subject="+memberA+"&subject_kind=member")
	mustStatus(t, w, http.StatusOK)
	body := w.Body.String()
	if !strings.Contains(body, `"member":"`+memberA+`"`) || !strings.Contains(body, `"amount_cents":5000`) || strings.Contains(body, "sub-kasse") || strings.Contains(body, "created_by") {
		t.Fatalf("export %s", body)
	}
	w = e.vosCall("POST", "/vos/erase?subject="+memberB+"&subject_kind=member")
	if !strings.Contains(w.Body.String(), `"retained":[]`) {
		t.Fatalf("erase without donations %s", w.Body.String())
	}
	wantError(t, e.do(kasse, "GET", "/api/donors/"+b.ID, nil), http.StatusNotFound, "not_found")
	w = e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member")
	if !strings.Contains(w.Body.String(), `"retained":["donations","donors"]`) {
		t.Fatalf("erase with donations %s", w.Body.String())
	}
	if n := e.query(`SELECT count(*) FROM audit WHERE action = 'DONOR_CHANGED' AND detail = 'BLOCKED' AND object_id = ?`, a.ID); n != int64(1) {
		t.Fatalf("BLOCKED %v", n)
	}
	// The erased member is no longer confirmed from the cache.
	e.core.SetMembers(1000, memberA)
	wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberB}), http.StatusUnprocessableEntity, "unknown_member")
}

// TestDonationLogs: entering, cancelling, the daily run, export and
// erasure log no names, addresses, amounts, pseudonyms or subjects
// (AK 12).
func TestDonationLogs(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA)
	kasse := e.signIn("sub-kasse", allRights...)
	mem := e.donor(kasse, map[string]any{"member": memberA})
	ext := e.donor(kasse, external("Hildegard Zwiebelmeier", "Kastanienallee 77", "09111", "Oberwiesenthal"))
	d := decodeBody[store.Donation](t, e.do(kasse, "POST", "/api/donations", map[string]any{"donor_id": mem.ID, "received_on": "2026-11-01",
		"amount_cents": 7654321, "method": "CASH", "earmark": "Jugendabteilung", "consideration": false, "member_obligation": false}))
	mustStatus(t, e.do(kasse, "POST", "/api/donations/"+d.ID+"/cancel", map[string]any{"reason": "ENTRY_ERROR"}), http.StatusCreated)
	mustStatus(t, e.do(e.signIn("sub-confirm", RightRead, RightConfirm), "GET", "/api/donors/"+ext.ID+"/address", nil), http.StatusOK)
	wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": pseudo("memberZ")}), http.StatusUnprocessableEntity, "unknown_member")
	daily.Run(context.Background(), e.store, nil, e.log)
	mustStatus(t, e.vosCall("GET", "/vos/export?subject="+memberA+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+memberA+"&subject_kind=member"), http.StatusOK)
	mustStatus(t, e.vosCall("GET", "/vos/export?subject=sub-kasse"), http.StatusOK)
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	logs := e.logs.String()
	if !strings.Contains(logs, `"route":"/api/donations/{id}/cancel"`) || !strings.Contains(logs, `"msg":"erased"`) {
		t.Fatalf("log lacks requests:\n%s", logs)
	}
	for _, secret := range []string{"Hildegard", "Zwiebelmeier", "Kastanienallee", "Oberwiesenthal", "09111", "7654321", "76543", "Jugendabteilung",
		"memberA", "memberZ", "sub-kasse", "sub-confirm", mem.ID, ext.ID, d.ID, "Vorname", "Nachname", "M-4711"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// flipDirectory confirms a member once and denies it afterwards, as if
// /vos/erase ran between the check and the entry.
type flipDirectory struct {
	Directory
	calls int
}

func (d *flipDirectory) MemberKnown(context.Context, string) (bool, error) {
	d.calls++
	return d.calls == 1, nil
}

// TestEraseRace: a member donor created while the core erased the member
// is deleted again in the same request.
func TestEraseRace(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	kasse := e.signIn("sub-kasse", allRights...)
	dir := &flipDirectory{Directory: e.cfg.Directory}
	e.withDirectory(dir)
	wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberA}), http.StatusUnprocessableEntity, "unknown_member")
	if dir.calls != 2 || e.query(`SELECT count(*) FROM donors`) != int64(0) {
		t.Fatalf("calls %d, donors %v", dir.calls, e.query(`SELECT count(*) FROM donors`))
	}
}

// TestMemberKnownPause: a member missing from a fresh register is 422
// unknown_member, also within the pause after a failed fetch, not 503
// (D5, AK 4).
func TestMemberKnownPause(t *testing.T) {
	e := newEnv(t, "2026-11-24")
	e.core.SetMembers(1000, memberA)
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	client := &http.Client{Timeout: 5 * time.Second}
	e.withDirectory(coredir.New(coredir.Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret, Client: client,
		Now: func() time.Time { return now }}))
	kasse := e.signIn("sub-kasse", allRights...)
	e.donor(kasse, map[string]any{"member": memberA})
	now = now.Add(coredir.RetryAfter)
	e.core.SetRegisterStatus(http.StatusServiceUnavailable)
	for i := range 2 {
		wantError(t, e.do(kasse, "POST", "/api/donors", map[string]any{"member": memberB}), http.StatusUnprocessableEntity, "unknown_member")
		if n := e.core.RegisterFetches(); n != 2 {
			t.Fatalf("call %d: %d fetches", i, n)
		}
	}
}
