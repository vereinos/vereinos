package topbar

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

const (
	finanzenURL  = "https://finanzen-abcdefgh.verein.example/"
	beitraegeURL = "https://beitraege-abcdefgh.verein.example/"
	spendenURL   = "https://spenden-abcdefgh.verein.example/"
)

func page(path, de, en, icon string, order int) manifest.GroupPage {
	return manifest.GroupPage{Path: path, Label: manifest.GroupLabel{DE: de, EN: en}, Icon: icon, Order: order}
}

// groupModules: finanzen (anchor), beitraege and spenden in the group
// "finanzen", the beekeeping without a group and kasse in a group the core
// does not know. beitraege has a guest right.
func groupModules() []Module {
	return []Module{
		{ID: "spenden", Name: map[string]string{"de": "Spenden", "en": "Donations"}, URL: spendenURL, Rights: []string{"spenden.lesen"},
			Group: &manifest.GroupProvides{ID: "finanzen", Pages: []manifest.GroupPage{page("/", "Spenden", "Donations", "", 1)}}},
		{ID: "finanzen", Name: map[string]string{"de": "Finanzen", "en": "Finances"}, URL: finanzenURL, Rights: []string{"finanzen.lesen"},
			Group: &manifest.GroupProvides{ID: "finanzen", Pages: []manifest.GroupPage{
				page("/", "Kassenbuch", "Cash book", "list", 10),
				page("/bericht", "Kassenbericht", "Cash report", "description", 20),
				page("/jahr", "Jahresübersicht", "Year overview", "chart", 10),
			}}},
		{ID: "beitraege", Name: map[string]string{"de": "Beiträge", "en": "Fees"}, URL: beitraegeURL,
			Rights: []string{"beitraege.lesen", "beitraege.helfen"}, GuestRights: []string{"beitraege.helfen"},
			Group: &manifest.GroupProvides{ID: "finanzen", Pages: []manifest.GroupPage{page("/", "Beiträge", "Fees", "people", 999)}}},
		{ID: "imkerei", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, URL: imkereiURL, Rights: []string{"imkerei.voelker.lesen"}},
		{ID: "kasse", Name: map[string]string{"de": "Kasse", "en": "Cash desk"}, URL: kasseURL, Rights: []string{"kasse.buchen"},
			Group: &manifest.GroupProvides{ID: "verein", Pages: []manifest.GroupPage{page("/", "Kasse", "Cash desk", "", 0)}}},
	}
}

func newGroupHandler(t *testing.T, mods []Module, log *slog.Logger) *Handler {
	t.Helper()
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	h, err := NewHandler(Options{
		CoreURL:    coreURL,
		Modules:    mods,
		Identifier: fakeIdentifier{},
		Accounts:   fakeAccounts{"admin": "Vorstand", "erika": "Erika", "bea": "Bea", "klaus": "Klaus", "guest-tom": "Tom", "guest-ina": "Ina"},
		Rights: fakeRights{
			"erika": {"finanzen.lesen", "beitraege.lesen"},
			"bea":   {"beitraege.lesen"},
			"klaus": {"imkerei.voelker.lesen"},
		},
		Logger: log,
	})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

type pageView struct{ module, de, en, icon, url string }

func pagesOf(g GroupEntry) []pageView {
	var out []pageView
	for _, p := range g.Pages {
		out = append(out, pageView{p.Module, p.Label["de"], p.Label["en"], p.Icon, p.URL})
	}
	return out
}

var (
	finanzenPages = []pageView{
		{"finanzen", "Kassenbuch", "Cash book", "list", "https://finanzen-abcdefgh.verein.example/"},
		{"finanzen", "Jahresübersicht", "Year overview", "chart", "https://finanzen-abcdefgh.verein.example/jahr"},
		{"finanzen", "Kassenbericht", "Cash report", "description", "https://finanzen-abcdefgh.verein.example/bericht"},
	}
	beitraegePages = []pageView{{"beitraege", "Beiträge", "Fees", "people", "https://beitraege-abcdefgh.verein.example/"}}
	spendenPages   = []pageView{{"spenden", "Spenden", "Donations", "", "https://spenden-abcdefgh.verein.example/"}}
)

func TestGroups(t *testing.T) {
	tests := []struct {
		name, account string
		mods          []Module
		// want are the pages of the group "finanzen"; nil: no group.
		want []pageView
	}{
		// The anchor first, then the others by name; pages by order, on a
		// tie in the order of the manifest.
		{"all modules", "admin", groupModules(), slices.Concat(finanzenPages, beitraegePages, spendenPages)},
		{"anchor and fees", "erika", groupModules(), slices.Concat(finanzenPages, beitraegePages)},
		{"only the fees", "bea", groupModules(), beitraegePages},
		{"no module of the group", "klaus", groupModules(), nil},
		{"anchor not served", "admin", slices.DeleteFunc(groupModules(), func(m Module) bool { return m.ID == "finanzen" }), nil},
		{"anchor without pages", "erika", anchorWithoutGroup(), beitraegePages},
		// As for modules: a guest sees the pages of the module in which it
		// has an effective guest right, nothing else.
		{"guest with a guest right", "guest-tom", groupModules(), beitraegePages},
		{"guest without a host", "guest-ina", groupModules(), nil},
		{"no modules", "admin", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newGroupHandler(t, tt.mods, nil)
			rec := get(h, tt.account)
			validateContract(t, rec.Body.Bytes())
			r := decode(t, rec)
			if tt.want == nil {
				if len(r.Groups) != 0 {
					t.Fatalf("groups = %+v", r.Groups)
				}
				var raw map[string]json.RawMessage
				_ = json.Unmarshal(rec.Body.Bytes(), &raw)
				if string(raw["groups"]) != "[]" {
					t.Fatalf("groups = %s, want []", raw["groups"])
				}
				return
			}
			if len(r.Groups) != 1 {
				t.Fatalf("groups = %+v", r.Groups)
			}
			g := r.Groups[0]
			if g.ID != "finanzen" || g.Name["de"] != "Finanzen" || g.Name["en"] != "Finances" {
				t.Fatalf("group = %+v", g)
			}
			if got := pagesOf(g); !slices.Equal(got, tt.want) {
				t.Fatalf("pages = %+v\nwant    %+v", got, tt.want)
			}
			if g.URL != tt.want[0].url {
				t.Fatalf("url = %q, want the first page %q", g.URL, tt.want[0].url)
			}
		})
	}
}

// anchorWithoutGroup: the anchor is served but reports no pages itself.
func anchorWithoutGroup() []Module {
	mods := groupModules()
	mods[1].Group = nil
	return mods
}

// The modules stay as before the groups: older bars show them one by one.
func TestGroupsLeaveModules(t *testing.T) {
	r := decode(t, get(newGroupHandler(t, groupModules(), nil), "admin"))
	var got []string
	for _, m := range r.Modules {
		got = append(got, m.ID)
	}
	if want := []string{"beitraege", "finanzen", "imkerei", "kasse", "spenden"}; !slices.Equal(got, want) {
		t.Fatalf("modules = %v, want %v", got, want)
	}
	for _, m := range r.Modules {
		if m.URL == "" || m.Name["de"] == "" {
			t.Fatalf("module = %+v", m)
		}
	}
}

// A group the core does not know never shows and is reported once when
// the set is built, with module and group.
func TestUnknownGroup(t *testing.T) {
	var buf bytes.Buffer
	h := newGroupHandler(t, groupModules(), slog.New(slog.NewTextHandler(&buf, nil)))
	logged := buf.String()
	if strings.Count(logged, "unknown menu group") != 1 || !strings.Contains(logged, "module=kasse") || !strings.Contains(logged, "group=verein") || !strings.Contains(logged, "level=WARN") {
		t.Fatalf("log = %q", logged)
	}
	rec := get(h, "admin")
	if strings.Contains(rec.Body.String(), `"verein"`) {
		t.Fatalf("unknown group in the answer: %s", rec.Body)
	}
	for _, g := range decode(t, rec).Groups {
		for _, p := range g.Pages {
			if p.Module == "kasse" {
				t.Fatalf("page of the unknown group: %+v", p)
			}
		}
	}
}

// The contract lists the symbols the manifest allows.
func TestContractGroupIcons(t *testing.T) {
	s := contractSchema(t).(map[string]any)
	icon := s["properties"].(map[string]any)["groups"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)["pages"].(map[string]any)["items"].(map[string]any)["properties"].(map[string]any)["icon"].(map[string]any)
	var got []string
	for _, v := range icon["enum"].([]any) {
		got = append(got, v.(string))
	}
	if !slices.Equal(got, manifest.GroupIcons) {
		t.Fatalf("contract icons %v, manifest %v", got, manifest.GroupIcons)
	}
}
