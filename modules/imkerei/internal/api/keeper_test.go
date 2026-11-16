package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const keeperPath = "/api/users/keeper-profile"

const noKeeper = `{"name":null,"address":null,"registrationNumber":null,"updatedAt":null}` + "\n"

// TestKeeperProfileAPI: without data every field is null; PUT replaces
// the whole entry with trimmed values, blank is null, and all null
// deletes the row.
func TestKeeperProfileAPI(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(withRecords(anna))
	w := e.call(c, "GET", keeperPath, nil)
	mustStatus(t, w, http.StatusOK)
	if w.Body.String() != noKeeper {
		t.Fatalf("without data: %s", w.Body.String())
	}
	w = e.call(c, "PUT", keeperPath, map[string]any{"name": "  Anna Imkerin ", "address": "\n Bienenweg 4\n09111 Chemnitz  ",
		"registrationNumber": " 276 14 000 0001 "})
	mustStatus(t, w, http.StatusOK)
	want := `{"name":"Anna Imkerin","address":"Bienenweg 4\n09111 Chemnitz","registrationNumber":"276 14 000 0001","updatedAt":"2026-10-26T12:00:00.000Z"}` + "\n"
	if w.Body.String() != want {
		t.Fatalf("PUT: %s", w.Body.String())
	}
	if w = e.call(c, "GET", keeperPath, nil); w.Body.String() != want {
		t.Fatalf("GET after PUT: %s", w.Body.String())
	}
	// The whole entry: what is not sent is gone, blank is null.
	w = e.call(c, "PUT", keeperPath, map[string]any{"name": "Anna Imkerin", "address": "   "})
	mustStatus(t, w, http.StatusOK)
	if got := w.Body.String(); !strings.Contains(got, `"address":null,"registrationNumber":null`) {
		t.Fatalf("replace: %s", got)
	}
	w = e.call(c, "PUT", keeperPath, map[string]any{"name": nil, "address": " ", "registrationNumber": ""})
	mustStatus(t, w, http.StatusOK)
	if w.Body.String() != noKeeper {
		t.Fatalf("PUT without values: %s", w.Body.String())
	}
	if n := e.count("keeper_profiles", "1 = 1"); n != 0 {
		t.Fatalf("%d rows after clearing", n)
	}
	// Line breaks from forms ("\r\n", "\r") in the address become "\n".
	w = e.call(c, "PUT", keeperPath, map[string]any{"address": "Bienenweg 4\r\n09111 Chemnitz\rSachsen\r\n"})
	mustStatus(t, w, http.StatusOK)
	if got := w.Body.String(); !strings.Contains(got, `"address":"Bienenweg 4\n09111 Chemnitz\nSachsen"`) {
		t.Fatalf("CRLF in address: %s", got)
	}
	// Limits are in characters, not bytes.
	mustStatus(t, e.call(c, "PUT", keeperPath, map[string]any{"name": strings.Repeat("ä", 200), "address": strings.Repeat("ö", 500),
		"registrationNumber": strings.Repeat("ü", 50)}), http.StatusOK)
}

// TestKeeperProfileRules: refused requests, with messages that name the
// field but never the value.
func TestKeeperProfileRules(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(withRecords(anna))
	const secret = "Geheimweg"
	for _, tc := range []struct {
		name string
		body any
		msg  string
	}{
		{"unknown field", map[string]any{"name": secret, "email": "a@b"}, `invalid JSON: json: unknown field "email"`},
		{"name too long", map[string]any{"name": strings.Repeat("x", 201)}, "name must be at most 200 characters"},
		{"address too long", map[string]any{"address": strings.Repeat("x", 501)}, "address must be at most 500 characters"},
		{"number too long", map[string]any{"registrationNumber": strings.Repeat("1", 51)}, "registrationNumber must be at most 50 characters"},
		{"tab in name", map[string]any{"name": secret + "\tx"}, "name must not contain control characters"},
		{"newline in name", map[string]any{"name": secret + "\nx"}, "name must not contain control characters"},
		{"CR in name", map[string]any{"name": secret + "\rx"}, "name must not contain control characters"},
		{"tab in address", map[string]any{"address": secret + "\tx"}, "address must not contain control characters"},
		{"NUL in number", map[string]any{"registrationNumber": "12\x003"}, "registrationNumber must not contain control characters"},
		{"RLO in name", map[string]any{"name": secret + "\u202ex"}, "name must not contain control characters"},
		{"RLM in address", map[string]any{"address": secret + "\u200f"}, "address must not contain control characters"},
		{"isolate in number", map[string]any{"registrationNumber": "\u2067276-14"}, "registrationNumber must not contain control characters"},
		{"no object", `"` + secret + `"`, ""},
		{"number instead of text", map[string]any{"name": 42}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := e.call(c, "PUT", keeperPath, tc.body)
			if tc.msg == "" {
				mustStatus(t, w, http.StatusBadRequest)
			} else {
				mustFail(t, w, http.StatusBadRequest, tc.msg)
			}
			if strings.Contains(w.Body.String(), secret) {
				t.Errorf("the error names the value: %s", w.Body.String())
			}
		})
	}
	if n := e.count("keeper_profiles", "1 = 1"); n != 0 {
		t.Fatalf("%d rows after refused requests", n)
	}
	body := map[string]any{"name": "Anna"}
	// Without Origin: CSRF.
	r := httptest.NewRequest("PUT", keeperPath, strings.NewReader(`{"name":"Anna"}`))
	r.AddCookie(c)
	r.Header.Set("Content-Type", "application/json")
	mustFail(t, e.do(r), http.StatusForbidden, "Cross-origin request")
	mustFail(t, e.call(c, "PUT", keeperPath, nil), http.StatusUnsupportedMediaType, "Content-Type must be application/json")
	without := e.signIn(anna)
	mustFail(t, e.call(without, "PUT", keeperPath, body), http.StatusForbidden, "Forbidden resource")
	mustFail(t, e.call(without, "GET", keeperPath, nil), http.StatusForbidden, "Forbidden resource")
	mustFail(t, e.call(nil, "GET", keeperPath, nil), http.StatusUnauthorized, "Unauthorized")
	mustFail(t, e.call(nil, "PUT", keeperPath, body), http.StatusUnauthorized, "Unauthorized")
	mustStatus(t, e.call(c, "POST", keeperPath, body), http.StatusNotFound)
}

// TestKeeperProfileOwn: Anna and Bernd each have their own data; neither
// sees nor changes the other's.
func TestKeeperProfileOwn(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(withRecords(anna)), e.signIn(withRecords(bernd))
	mustStatus(t, e.call(ca, "PUT", keeperPath, map[string]any{"name": "Anna Imkerin"}), http.StatusOK)
	if w := e.call(cb, "GET", keeperPath, nil); w.Body.String() != noKeeper {
		t.Fatalf("Bernd sees: %s", w.Body.String())
	}
	mustStatus(t, e.call(cb, "PUT", keeperPath, map[string]any{"name": "Bernd Bienenfreund", "address": "Waldweg 2"}), http.StatusOK)
	if w := e.call(ca, "GET", keeperPath, nil); !strings.Contains(w.Body.String(), `"name":"Anna Imkerin","address":null`) {
		t.Fatalf("Anna's after Bernd's PUT: %s", w.Body.String())
	}
	// Bernd clears his own; Anna's stays.
	mustStatus(t, e.call(cb, "PUT", keeperPath, map[string]any{}), http.StatusOK)
	if w := e.call(ca, "GET", keeperPath, nil); !strings.Contains(w.Body.String(), "Anna Imkerin") {
		t.Fatalf("Anna's after Bernd cleared his: %s", w.Body.String())
	}
	if n := e.count("keeper_profiles", "owner_sub = ?", anna.sub); n != 1 {
		t.Fatalf("Anna has %d rows", n)
	}
	if n := e.count("keeper_profiles", "1 = 1"); n != 1 {
		t.Fatalf("%d rows", n)
	}
}

// TestKeeperProfileVos: /vos/export has keeperProfile, /vos/erase
// removes the row, and the export is null again.
func TestKeeperProfileVos(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(withRecords(anna))
	mustStatus(t, e.call(c, "PUT", keeperPath, map[string]any{"name": "Anna Imkerin", "registrationNumber": "276"}), http.StatusOK)
	var ex struct {
		KeeperProfile *struct {
			Name               *string `json:"name"`
			Address            *string `json:"address"`
			RegistrationNumber *string `json:"registrationNumber"`
			UpdatedAt          string  `json:"updatedAt"`
		} `json:"keeperProfile"`
	}
	decodeBody(t, e.vosExport(anna.sub), &ex)
	if p := ex.KeeperProfile; p == nil || *p.Name != "Anna Imkerin" || p.Address != nil || *p.RegistrationNumber != "276" || p.UpdatedAt == "" {
		t.Fatalf("export: %+v", ex.KeeperProfile)
	}
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	if n := e.count("keeper_profiles", "1 = 1"); n != 0 {
		t.Fatalf("%d rows after erase", n)
	}
	w := e.vosExport(anna.sub)
	if !strings.Contains(w.Body.String(), `"keeperProfile":null`) {
		t.Fatalf("export after erase: %s", w.Body.String())
	}
}
