package topbar

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
)

// selfServiceModules: spenden and beitraege report a page for every
// member, the beekeeping none. The name of the page of beitraege sorts
// after that of spenden, so the order shows it goes by the module name.
func selfServiceModules() []Module {
	return []Module{
		{ID: "spenden", Name: map[string]string{"de": "Spenden", "en": "Donations"}, URL: spendenURL, Rights: []string{"spenden.lesen"},
			SelfService: &manifest.SelfService{Path: "/mine", Name: manifest.SelfServiceName{DE: "Meine Spenden", EN: "My donations"}}},
		{ID: "imkerei", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, URL: imkereiURL, Rights: []string{"imkerei.voelker.lesen"}},
		{ID: "beitraege", Name: map[string]string{"de": "Beiträge", "en": "Fees"}, URL: beitraegeURL, Rights: []string{"beitraege.lesen"},
			SelfService: &manifest.SelfService{Path: "/", Name: manifest.SelfServiceName{DE: "Zahlungen", EN: "Payments"}}},
	}
}

// withoutSelfService are mods without provides.self_service, as before
// K-S1.
func withoutSelfService(mods []Module) []Module {
	out := slices.Clone(mods)
	for i := range out {
		out[i].SelfService = nil
	}
	return out
}

// memberRights counts the calls of HasMember and may fail them.
type memberRights struct {
	fakeRights
	calls int
	err   error
}

func (m *memberRights) HasMember(ctx context.Context, id string) (bool, error) {
	m.calls++
	if m.err != nil {
		return false, m.err
	}
	return m.fakeRights.HasMember(ctx, id)
}

func newSelfServiceHandler(t *testing.T, mods []Module, rights Rights, log *slog.Logger) *Handler {
	t.Helper()
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	h, err := NewHandler(Options{
		CoreURL:    coreURL,
		Modules:    mods,
		Identifier: fakeIdentifier{},
		Accounts:   fakeAccounts{"ida": "Ida", "erika": "Erika", "admin": "Vorstand", "nomember": "Ohne", "guest-tom": "Tom"},
		Rights:     rights,
		Logger:     log,
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func idsOf(mods []ModuleEntry) []string {
	var out []string
	for _, m := range mods {
		out = append(out, m.ID)
	}
	return out
}

var (
	feesPage     = SelfServiceEntry{Module: "beitraege", Name: map[string]string{"de": "Zahlungen", "en": "Payments"}, URL: "https://beitraege-abcdefgh.verein.example/"}
	donationPage = SelfServiceEntry{Module: "spenden", Name: map[string]string{"de": "Meine Spenden", "en": "My donations"}, URL: "https://spenden-abcdefgh.verein.example/mine"}
)

func TestSelfService(t *testing.T) {
	rights := fakeRights{"erika": {"spenden.lesen"}, "guest-tom": {"spenden.lesen"}}
	served := slices.DeleteFunc(selfServiceModules(), func(m Module) bool { return m.ID == "spenden" })
	for _, tc := range []struct {
		name, account string
		mods          []Module
		want          []SelfServiceEntry
		modules       []string
	}{
		// A member without any right sees the pages, not the modules.
		{"member without rights", "ida", selfServiceModules(), []SelfServiceEntry{feesPage, donationPage}, nil},
		{"member with a right", "erika", selfServiceModules(), []SelfServiceEntry{feesPage, donationPage}, []string{"spenden"}},
		{"guest", "guest-tom", selfServiceModules(), nil, nil},
		// The administration sees every module, but has no member.
		{"account without member, admin", "admin", selfServiceModules(), nil, []string{"beitraege", "imkerei", "spenden"}},
		{"account without member", "nomember", selfServiceModules(), nil, nil},
		{"module not served", "ida", served, []SelfServiceEntry{feesPage}, nil},
		{"no modules", "ida", nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := get(newSelfServiceHandler(t, tc.mods, rights, nil), tc.account)
			validateContract(t, rec.Body.Bytes())
			var raw map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
				t.Fatal(err)
			}
			if tc.want == nil && string(raw["selfService"]) != "[]" {
				t.Fatalf("selfService = %s, want []", raw["selfService"])
			}
			r := decode(t, rec)
			if tc.want != nil && !reflect.DeepEqual(r.SelfService, tc.want) {
				t.Fatalf("selfService = %+v\nwant          %+v", r.SelfService, tc.want)
			}
			if got := idsOf(r.Modules); !slices.Equal(got, tc.modules) {
				t.Fatalf("modules = %v, want %v", got, tc.modules)
			}
		})
	}
}

// modules and groups stay as before K-S1, for every account.
func TestSelfServiceLeavesModulesAndGroups(t *testing.T) {
	mods := append(groupModules(), selfServiceModules()[1:]...)
	mods[0].SelfService = &manifest.SelfService{Path: "/mine", Name: manifest.SelfServiceName{DE: "Meine Spenden", EN: "My donations"}}
	rights := fakeRights{"erika": {"finanzen.lesen", "beitraege.lesen"}}
	for _, account := range []string{"ida", "erika", "admin", "guest-tom"} {
		with := decode(t, get(newSelfServiceHandler(t, mods, rights, nil), account))
		before := decode(t, get(newSelfServiceHandler(t, withoutSelfService(mods), rights, nil), account))
		if !reflect.DeepEqual(with.Modules, before.Modules) || !reflect.DeepEqual(with.Groups, before.Groups) {
			t.Errorf("%s: modules %+v, groups %+v\nbefore: modules %+v, groups %+v", account, with.Modules, with.Groups, before.Modules, before.Groups)
		}
	}
}

// The member is asked once per request, and only while a served module
// has a page for members.
func TestSelfServiceAsksOnce(t *testing.T) {
	r := &memberRights{fakeRights: fakeRights{}}
	h := newSelfServiceHandler(t, withoutSelfService(selfServiceModules()), r, nil)
	get(h, "ida")
	if r.calls != 0 {
		t.Fatalf("HasMember called %d times without a page", r.calls)
	}
	h = newSelfServiceHandler(t, selfServiceModules(), r, nil)
	get(h, "ida")
	if r.calls != 1 {
		t.Fatalf("HasMember called %d times, want 1", r.calls)
	}
}

// A failure of the member check leaves the pages out (fail closed) and
// the rest of the bar answers; the log names no account.
func TestSelfServiceFailClosed(t *testing.T) {
	var buf bytes.Buffer
	r := &memberRights{fakeRights: fakeRights{"ida": {"spenden.lesen"}}, err: errors.New("db gone")}
	rec := get(newSelfServiceHandler(t, selfServiceModules(), r, slog.New(slog.NewTextHandler(&buf, nil))), "ida")
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	res := decode(t, rec)
	if len(res.SelfService) != 0 || !slices.Equal(idsOf(res.Modules), []string{"spenden"}) {
		t.Fatalf("answer = %+v", res)
	}
	if logged := buf.String(); !strings.Contains(logged, "level=WARN") || strings.Contains(logged, "ida") {
		t.Fatalf("log = %q", logged)
	}
}

// Rights is what access.SelfServiceVisible asks.
var _ access.SelfServiceViewer = Rights(nil)
