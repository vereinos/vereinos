package main

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestAccountLanguage(t *testing.T) {
	configDir(t)
	var mu sync.Mutex
	var language any // nil or a string, as the core stores it
	setLanguage := func(v any) { mu.Lock(); language = v; mu.Unlock() }
	current := func() any { mu.Lock(); defer mu.Unlock(); return language }
	f := newFakeCore(t, map[string]http.HandlerFunc{
		"GET " + languagePath: func(w http.ResponseWriter, _ *http.Request) {
			writeJSONResponse(w, http.StatusOK, map[string]any{"language": current()})
		},
		"PUT " + languagePath: func(w http.ResponseWriter, r *http.Request) {
			var in map[string]any
			_ = json.NewDecoder(r.Body).Decode(&in)
			setLanguage(in["language"])
			w.WriteHeader(http.StatusNoContent)
		},
	})
	env := signIn(t, f)

	if r := runCLI(t, env, "", "account", "language"); r.code != 0 || r.stdout != "none\n" {
		t.Fatalf("without a choice = %+v", r)
	}
	if r := runCLI(t, env, "", "account", "language", "--json"); r.code != 0 || strings.Join(strings.Fields(r.stdout), "") != `{"language":null}` {
		t.Fatalf("--json without a choice = %+v", r)
	}

	setLanguage("en")
	if r := runCLI(t, env, "", "account", "language"); r.code != 0 || r.stdout != "en (English)\n" {
		t.Fatalf("with en = %+v", r)
	}
	if r := runCLI(t, env, "", "account", "language", "--json"); r.code != 0 || strings.Join(strings.Fields(r.stdout), "") != `{"language":"en"}` {
		t.Fatalf("--json with en = %+v", r)
	}

	// A code the CLI does not know yet (a newer core) is shown as it is.
	setLanguage("xx")
	if r := runCLI(t, env, "", "account", "language"); r.code != 0 || r.stdout != "xx\n" {
		t.Fatalf("with xx = %+v", r)
	}

	if r := runCLI(t, env, "", "account", "language", "fr"); r.code != 0 || r.stdout != "Account language set to Français (fr).\n" {
		t.Fatalf("set fr = %+v", r)
	}
	if r := runCLI(t, env, "", "account", "language", "zh-Hans"); r.code != 0 || r.stdout != "Account language set to 简体中文 (zh-Hans).\n" {
		t.Fatalf("set zh-Hans = %+v", r)
	}
	if r := runCLI(t, env, "", "account", "language", "--clear"); r.code != 0 || current() != nil {
		t.Fatalf("--clear = %+v, language %v", r, current())
	}
	put := "PUT " + languagePath
	want := []map[string]any{{"language": "fr"}, {"language": "zh-Hans"}, {"language": nil}}
	f.mu.Lock()
	got := f.bodies[put]
	f.mu.Unlock()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("PUT bodies = %v, want %v", got, want)
	}
	// No fresh confirmation: nothing but the language API was asked.
	for _, c := range f.callList() {
		if !strings.HasSuffix(c, languagePath) {
			t.Errorf("unexpected call %s", c)
		}
	}
}

// Wrong usage ends with exit 2 before any request.
func TestAccountLanguageUsage(t *testing.T) {
	configDir(t)
	f := newFakeCore(t, map[string]http.HandlerFunc{})
	env := signIn(t, f)
	for _, tc := range []struct {
		args []string
		msg  string
	}{
		{[]string{"account", "language", "xx"}, `vos: account language: unknown language "xx"; one of bg, cs, da, de,`},
		{[]string{"account", "language", "de-DE"}, `vos: account language: unknown language "de-DE"`},
		{[]string{"account", "language", "zh-hans"}, `vos: account language: unknown language "zh-hans"`},
		{[]string{"account", "language", "fr", "--clear"}, "vos: account language: give a language or --clear, not both"},
		{[]string{"account", "language", "fr", "--json"}, "vos: account language: --json only when reading the language"},
		{[]string{"account", "language", "de", "en"}, "vos: account language: want 0 to 1 argument(s), got 2"},
		{[]string{"account", "language", "--bogus"}, "vos: account language: flag provided but not defined: -bogus"},
		{[]string{"account", "sprache"}, `vos: unknown command "account sprache"`},
		{[]string{"account"}, `vos: missing subcommand for "account"`},
	} {
		r := runCLI(t, env, "", tc.args...)
		if r.code != 2 || !strings.HasPrefix(r.stderr, tc.msg) {
			t.Errorf("%v = %+v, want exit 2 with %q", tc.args, r, tc.msg)
		}
	}
	if r := runCLI(t, env, "", "account", "language", "xx"); !strings.Contains(r.stderr, "sv, zh-Hans\n") {
		t.Errorf("the codes are not listed: %q", r.stderr)
	}
	if calls := f.callList(); len(calls) != 0 {
		t.Errorf("requests on wrong usage: %v", calls)
	}
}

func TestAccountLanguageHelp(t *testing.T) {
	configDir(t)
	for _, args := range [][]string{{"account", "language", "--help"}, {"account", "--help"}} {
		if r := runCLI(t, nil, "", args...); r.code != 0 || !strings.Contains(r.stderr, "vos account language [<code>|--clear] [--json]") {
			t.Errorf("%v = %+v", args, r)
		}
	}
	if r := runCLI(t, nil, "", "help"); r.code != 0 || !strings.Contains(r.stdout, "vos account language") {
		t.Errorf("vos help does not name the command: %+v", r)
	}
}
