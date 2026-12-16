package conformtest

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// SetupPath is the optional endpoint of a module with provides.setup.
const SetupPath = "/vos/setup"

// SetupOptions describe a module with provides.setup for Setup.
type SetupOptions struct {
	// ModuleID is the id of the manifest.
	ModuleID string
	// Raw, if set, sends method and target with exactly authorization as
	// Authorization header; Setup then also checks that the module refuses
	// a call without a token and with a forged one.
	Raw func(method, target, authorization string) *http.Response
	// Issuer, Kid and Now are those of the core and the module in the
	// test, as in Options: the forged token carries them, so that only its
	// signature is wrong.
	Issuer, Kid string
	Now         func() time.Time
}

// Setup puts the optional endpoint GET /vos/setup of a module with
// provides.setup through the checks of the contract
// (sdk/pflicht-endpunkte.md, vos-setup.v1): a valid answer without
// subject, 405 for POST and, with Raw, the refusal of a call without a
// token and with a forged one. It changes nothing.
func Setup(t *testing.T, call Call, opts SetupOptions) {
	t.Helper()
	var forged string
	if opts.Raw != nil {
		forged = forger(t, Options{ModuleID: opts.ModuleID, Issuer: opts.Issuer, Kid: opts.Kid, Now: opts.Now})(http.MethodGet, SetupPath)
	}
	setup(t, call, opts, forged)
}

func setup(t reporter, call Call, opts SetupOptions, forged string) {
	t.Helper()
	if opts.Raw != nil {
		for _, c := range []struct{ what, authorization string }{
			{"without a token", ""},
			{"with a forged token", "Bearer " + forged},
		} {
			what := "GET " + SetupPath + " " + c.what
			a, ok := read(t, opts.Raw(http.MethodGet, SetupPath, c.authorization), what)
			if ok && (a.status != http.StatusUnauthorized || a.body != vosauth.RejectBody) {
				t.Errorf("%s: status %d, want 401 with %q", what, a.status, vosauth.RejectBody)
			}
		}
	}
	what := "GET " + SetupPath
	if a, ok := read(t, call(http.MethodGet, SetupPath), what); ok && jsonAnswer(t, a, what, http.StatusOK, "") {
		if err := vosconform.ValidateSetup([]byte(a.body), opts.ModuleID); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	what = "POST " + SetupPath
	a, ok := read(t, call(http.MethodPost, SetupPath), what)
	if !ok || !jsonAnswer(t, a, what, http.StatusMethodNotAllowed, vosconform.Error) {
		return
	}
	var e struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(a.body), &e); err != nil || e.Error != "method_not_allowed" {
		t.Errorf("%s: error %q, want %q", what, e.Error, "method_not_allowed")
	}
	if !strings.Contains(strings.Join(a.header.Values("Allow"), ","), http.MethodGet) {
		t.Errorf("%s: Allow %q, want GET in it", what, a.header.Values("Allow"))
	}
}
