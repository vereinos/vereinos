package api_test

import (
	"encoding/json"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
	"github.com/vereinos/vereinos/modules/imkerei/internal/directory"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

type directoryJSON struct {
	Helpers []struct {
		UserID string `json:"userId"`
		Name   string `json:"name"`
		Guest  bool   `json:"guest"`
	} `json:"helpers"`
	Members []struct {
		UserID string `json:"userId"`
		Name   string `json:"name"`
	} `json:"members"`
}

// subs returns the subjects of both sections.
func (d directoryJSON) subs() (helpers, members []string) {
	helpers, members = []string{}, []string{}
	for _, h := range d.Helpers {
		helpers = append(helpers, h.UserID)
	}
	for _, m := range d.Members {
		members = append(members, m.UserID)
	}
	return helpers, members
}

// TestDirectoryHelpers: GET /api/directory has the caller's helpers first,
// then the other members; no subject twice, never the caller, never a
// pair of another host.
func TestDirectoryHelpers(t *testing.T) {
	e := newEnv(t)
	// Tom helps Clara too: he still shows once, and only where he helps.
	e.setHelpers(append(defaultHelpers, helperPair{clara.sub, tom, true})...)
	for _, tc := range []struct {
		who              user
		helpers, members []string
	}{
		{anna, []string{bernd.sub, tom.sub}, []string{clara.sub, dieter.sub, erika.sub}},
		{clara, []string{gina.sub, tom.sub}, []string{anna.sub, bernd.sub, dieter.sub, erika.sub}},
		{dieter, []string{}, []string{anna.sub, bernd.sub, clara.sub, erika.sub}},
	} {
		t.Run(tc.who.name, func(t *testing.T) {
			w := e.call(e.signIn(tc.who), "GET", "/api/directory", nil)
			mustStatus(t, w, http.StatusOK)
			var d directoryJSON
			decodeBody(t, w, &d)
			helpers, members := d.subs()
			if !slices.Equal(helpers, tc.helpers) || !slices.Equal(members, tc.members) {
				t.Fatalf("helpers %v, members %v", helpers, members)
			}
			for _, h := range d.Helpers {
				if h.Guest != (h.UserID != bernd.sub) || h.Name == "" {
					t.Errorf("helper %+v", h)
				}
			}
		})
	}
}

// TestAddHelper: a keeper shares with members and her own helpers; a
// guest of another host gets the same 400 as an unknown subject.
func TestAddHelper(t *testing.T) {
	e := newEnv(t)
	ca := e.signIn(anna)
	var a idJSON
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	add := func(u user) int {
		return e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": u.sub, "role": "EDITOR"}).Code
	}
	if got := add(tom); got != http.StatusCreated {
		t.Errorf("own guest: %d", got)
	}
	gina := e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": gina.sub, "role": "EDITOR"})
	unknown := e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": "sub-nobody", "role": "EDITOR"})
	mustStatus(t, gina, http.StatusBadRequest)
	mustStatus(t, unknown, http.StatusBadRequest)
	if gina.Body.String() != unknown.Body.String() {
		t.Errorf("guest of Clara %s, unknown %s", gina.Body, unknown.Body)
	}
	if got := add(dieter); got != http.StatusCreated {
		t.Errorf("member: %d", got)
	}
	// The core refuses the members: 503.
	e.setDirStatus(http.StatusForbidden)
	e.now = e.now.Add(directory.RefreshEvery)
	w := e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": erika.sub, "role": "EDITOR"})
	mustStatus(t, w, http.StatusServiceUnavailable)
}

// TestAddHelperRefused: 403 or 404 for the helper directory mean "no
// helpers": members still get shares, guests do not, and a share with a
// guest stops counting. A broken helper directory is no directory (503).
func TestAddHelperRefused(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusNotFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			e := newEnv(t)
			ca, ct := e.signIn(anna), e.signIn(tom)
			var a idJSON
			decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
			mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": tom.sub, "role": "EDITOR"}), http.StatusCreated)
			mustStatus(t, e.call(ct, "GET", "/api/apiaries/"+a.ID, nil), http.StatusOK)
			e.setHelperStatus(status)
			e.now = e.now.Add(directory.RefreshEvery)
			mustStatus(t, e.call(ct, "GET", "/api/apiaries/"+a.ID, nil), http.StatusNotFound)
			mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": dieter.sub, "role": "EDITOR"}), http.StatusCreated)
			mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": gina.sub, "role": "EDITOR"}), http.StatusBadRequest)
			w := e.call(ca, "GET", "/api/directory", nil)
			mustStatus(t, w, http.StatusOK)
			var d directoryJSON
			decodeBody(t, w, &d)
			if helpers, members := d.subs(); len(helpers) != 0 || !slices.Contains(members, bernd.sub) {
				t.Fatalf("helpers %v, members %v", helpers, members)
			}
		})
	}
	t.Run("broken", func(t *testing.T) {
		e := newEnv(t)
		e.setHelperStatus(http.StatusInternalServerError)
		ca := e.signIn(anna)
		var a idJSON
		decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
		mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": dieter.sub, "role": "EDITOR"}), http.StatusServiceUnavailable)
		mustStatus(t, e.call(ca, "GET", "/api/directory", nil), http.StatusServiceUnavailable)
	})
}

// TestHelpRight: an account with imkerei.helfen alone reaches only the
// apiaries shared with it, on the routes for helpers; its role there
// decides the rest.
func TestHelpRight(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(anna), e.signIn(bernd)
	create := func(c *http.Cookie, path string, body map[string]any) string {
		t.Helper()
		w := e.call(c, "POST", path, body)
		mustStatus(t, w, http.StatusCreated)
		var out idJSON
		decodeBody(t, w, &out)
		return out.ID
	}
	// Bernd keeps an apiary of his own from when he was a beekeeper.
	own := create(cb, "/api/apiaries", map[string]any{"name": "Bernds Stand"})
	ownHive := create(cb, "/api/hives", map[string]any{"name": "Eigenes Volk", "apiaryId": own})
	edit := create(ca, "/api/apiaries", map[string]any{"name": "Garten"})
	editHive := create(ca, "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": edit})
	view := create(ca, "/api/apiaries", map[string]any{"name": "Wiese"})
	viewHive := create(ca, "/api/hives", map[string]any{"name": "Volk 2", "apiaryId": view})
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+edit+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"}), http.StatusCreated)
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+view+"/members", map[string]any{"userId": bernd.sub, "role": "VIEWER"}), http.StatusCreated)
	inspection := func(hive string) map[string]any {
		return map[string]any{"hiveId": hive, "date": "2026-10-20T10:00:00.000Z"}
	}

	helper := e.signIn(user{bernd.sub, bernd.name, []string{api.RightHelp}})
	w := e.call(helper, "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	var me struct{ Rights []string }
	decodeBody(t, w, &me)
	if !slices.Equal(me.Rights, []string{api.RightHelp}) {
		t.Fatalf("rights %v", me.Rights)
	}
	w = e.call(helper, "GET", "/api/apiaries", nil)
	mustStatus(t, w, http.StatusOK)
	var list struct {
		Apiaries []struct{ ID, Role string } `json:"apiaries"`
	}
	decodeBody(t, w, &list)
	ids := []string{}
	for _, a := range list.Apiaries {
		ids = append(ids, a.ID)
	}
	slices.Sort(ids)
	want := []string{edit, view}
	slices.Sort(want)
	if !slices.Equal(ids, want) {
		t.Fatalf("apiaries %+v", list.Apiaries)
	}
	for _, tc := range []struct {
		name, method, path string
		body               any
		status             int
	}{
		{"own apiary", "GET", "/api/apiaries/" + own, nil, http.StatusNotFound},
		{"own hive", "GET", "/api/hives/" + ownHive, nil, http.StatusNotFound},
		{"inspect own hive", "POST", "/api/inspections", inspection(ownHive), http.StatusNotFound},
		{"shared apiary", "GET", "/api/apiaries/" + view, nil, http.StatusOK},
		{"hives as viewer", "GET", "/api/hives?apiaryId=" + view, nil, http.StatusOK},
		{"inspect as viewer", "POST", "/api/inspections", inspection(viewHive), http.StatusForbidden},
		{"inspect as editor", "POST", "/api/inspections", inspection(editHive), http.StatusCreated},
		{"quick check as editor", "POST", "/api/quick-checks", map[string]any{"apiaryId": edit, "tags": []string{"calm"}}, http.StatusCreated},
		{"actions", "GET", "/api/actions?hiveId=" + editHive, nil, http.StatusOK},
		{"harvests", "GET", "/api/harvests", nil, http.StatusOK},
		{"batch inspections", "GET", "/api/batch-inspections", nil, http.StatusOK},
		{"members: for the owner only", "GET", "/api/apiaries/" + edit + "/members", nil, http.StatusForbidden},
		{"round", "GET", "/api/today/round/" + edit, nil, http.StatusOK},
		// What the start "Heute" of the UI reads.
		{"overdue of all", "GET", "/api/inspections/status/overdue?apiaryId=all", nil, http.StatusOK},
		{"planned of all", "GET", "/api/inspections?apiaryId=all&status=SCHEDULED&endDate=2026-12-31T22%3A59%3A59.999Z", nil, http.StatusOK},
		{"all hives", "GET", "/api/hives?includeInactive=true", nil, http.StatusOK},
		{"frame sizes", "GET", "/api/frame-sizes", nil, http.StatusOK},
		{"medicines", "GET", "/api/veterinary-medicines", nil, http.StatusOK},
		{"keeper's lots as editor", "GET", "/api/apiaries/" + edit + "/treatment-lots?productId=x", nil, http.StatusOK},
		{"keeper's lots as viewer", "GET", "/api/apiaries/" + view + "/treatment-lots?productId=x", nil, http.StatusForbidden},
		{"lots at the own apiary", "GET", "/api/apiaries/" + own + "/treatment-lots?productId=x", nil, http.StatusNotFound},
		{"keeper's feed types", "GET", "/api/users/feed-types?apiaryId=" + edit, nil, http.StatusOK},
		{"keeper's products", "GET", "/api/treatment-products?apiaryId=" + edit, nil, http.StatusOK},
		{"own feed types", "GET", "/api/users/feed-types", nil, http.StatusForbidden},
		{"own products", "GET", "/api/treatment-products", nil, http.StatusForbidden},
		{"feed types of all", "GET", "/api/users/feed-types?apiaryId=all", nil, http.StatusForbidden},
		{"new feed type", "POST", "/api/users/feed-types", map[string]any{"label": "Sirup", "form": "SYRUP", "sugarContent": 60}, http.StatusForbidden},
		{"new apiary", "POST", "/api/apiaries", map[string]any{"name": "Neu"}, http.StatusForbidden},
		{"change apiary", "PATCH", "/api/apiaries/" + edit, map[string]any{"name": "Neu"}, http.StatusForbidden},
		{"delete apiary", "DELETE", "/api/apiaries/" + edit, nil, http.StatusForbidden},
		{"share", "POST", "/api/apiaries/" + edit + "/members", map[string]any{"userId": dieter.sub, "role": "VIEWER"}, http.StatusForbidden},
		{"stock", "GET", "/api/inventory/items", nil, http.StatusForbidden},
		{"medicine record", "GET", "/api/inventory/medicine-records", nil, http.StatusForbidden},
		{"keeper data", "GET", "/api/users/keeper-profile", nil, http.StatusForbidden},
		{"place search", "GET", "/api/places?q=Chemnitz", nil, http.StatusForbidden},
		{"directory", "GET", "/api/directory", nil, http.StatusForbidden},
		{"leave", "DELETE", "/api/apiaries/" + view + "/members/me", nil, http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, e.call(helper, tc.method, tc.path, tc.body), tc.status)
		})
	}

	// Reading and helping without writing: the own apiary shows, but
	// writing works only where a share allows it.
	reader := e.signIn(user{bernd.sub, bernd.name, []string{api.RightRead, api.RightHelp}})
	mustStatus(t, e.call(reader, "GET", "/api/apiaries/"+own, nil), http.StatusOK)
	mustStatus(t, e.call(reader, "PATCH", "/api/apiaries/"+own, map[string]any{"name": "Neu"}), http.StatusForbidden)
	mustStatus(t, e.call(reader, "POST", "/api/inspections", inspection(ownHive)), http.StatusNotFound)
	mustStatus(t, e.call(reader, "POST", "/api/hives", map[string]any{"name": "Neu", "apiaryId": own}), http.StatusNotFound)
	mustStatus(t, e.call(reader, "POST", "/api/inspections", inspection(editHive)), http.StatusCreated)

	// Without imkerei.helfen and without the right of the method: 403.
	none := e.signIn(user{bernd.sub, bernd.name, []string{api.RightRecords}})
	mustStatus(t, e.call(none, "GET", "/api/apiaries", nil), http.StatusForbidden)
}

// TestGuestHelps: a guest the keeper invited under "Meine Helfer" works
// at the shared apiary with the right imkerei.helfen and sees nothing
// else.
func TestGuestHelps(t *testing.T) {
	e := newEnv(t)
	ca, ct := e.signIn(anna), e.signIn(tom)
	var a, h, other idJSON
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten"}), &a)
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Wiese"}), &other)
	decodeBody(t, e.call(ca, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a.ID}), &h)
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": tom.sub, "role": "EDITOR"}), http.StatusCreated)
	mustStatus(t, e.call(ct, "POST", "/api/inspections", map[string]any{"hiveId": h.ID, "date": "2026-10-20T10:00:00.000Z"}), http.StatusCreated)
	mustStatus(t, e.call(ct, "GET", "/api/apiaries/"+other.ID, nil), http.StatusNotFound)
	// The keeper sees the guest's name from the helper directory.
	w := e.call(ca, "GET", "/api/apiaries/"+a.ID+"/members", nil)
	mustStatus(t, w, http.StatusOK)
	var members []struct {
		UserID   string  `json:"userId"`
		UserName *string `json:"userName"`
	}
	decodeBody(t, w, &members)
	if len(members) != 1 || members[0].UserID != tom.sub || members[0].UserName == nil || *members[0].UserName != tom.name {
		t.Fatalf("members %+v", members)
	}
	// Anna ends the relation in the core: the share stops counting.
	e.setHelpers(helperPair{clara.sub, gina, true})
	e.now = e.now.Add(directory.RefreshEvery)
	mustStatus(t, e.call(ct, "GET", "/api/apiaries/"+a.ID, nil), http.StatusNotFound)
}

// TestGuestIDToken: an ID token of a guest (vos_guest true, the guest
// right only) gives a session with exactly that right.
func TestGuestIDToken(t *testing.T) {
	e := newEnv(t)
	e.mutate = func(_, claims map[string]any) { claims["vos_guest"] = true }
	c := e.signIn(tom)
	w := e.call(c, "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	var me struct {
		Name   string   `json:"name"`
		Rights []string `json:"rights"`
	}
	decodeBody(t, w, &me)
	if me.Name != tom.name || !slices.Equal(me.Rights, []string{api.RightHelp}) {
		t.Fatalf("me %+v", me)
	}
	mustStatus(t, e.call(c, "GET", "/api/apiaries", nil), http.StatusOK)
	mustStatus(t, e.call(c, "POST", "/api/apiaries", map[string]any{"name": "Neu"}), http.StatusForbidden)
}

// TestManifestGuestRight: the manifest asks for the helper directory and
// offers imkerei.helfen as its only guest right, with names in de and en.
func TestManifestGuestRight(t *testing.T) {
	b, err := os.ReadFile("../../module.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := vosconform.CheckGuestRights(b); err != nil {
		t.Fatal(err)
	}
	var m struct {
		Permissions []string `json:"permissions"`
		Provides    struct {
			Rights      []string                     `json:"rights"`
			GuestRights []string                     `json:"guest_rights"`
			RightNames  map[string]map[string]string `json:"right_names"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Permissions, []string{"core.members.read", "core.helpers.read", "core.notifications.send"}) {
		t.Errorf("permissions %v", m.Permissions)
	}
	if !slices.Equal(m.Provides.GuestRights, []string{api.RightHelp}) || !slices.Contains(m.Provides.Rights, api.RightHelp) {
		t.Errorf("guest rights %v, rights %v", m.Provides.GuestRights, m.Provides.Rights)
	}
	if n := m.Provides.RightNames[api.RightHelp]; n["de"] != "An freigegebenen Ständen mitarbeiten" || n["en"] != "Help at shared apiaries" {
		t.Errorf("names %v", n)
	}
}

// TestManifestHelperRoleHint: the role hint "imkerei-helfer" gives members
// the help right alone, which needs no other right, so the hint is
// complete; the image of the module stays unpinned.
func TestManifestHelperRoleHint(t *testing.T) {
	b, err := os.ReadFile("../../module.json")
	if err != nil {
		t.Fatal(err)
	}
	type roleHint struct {
		Role   string            `json:"role"`
		Name   map[string]string `json:"name"`
		Rights []string          `json:"rights"`
	}
	var m struct {
		Version  string `json:"version"`
		Provides struct {
			RightRequires map[string][]string `json:"right_requires"`
			RoleHints     []roleHint          `json:"role_hints"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(m.Provides.RoleHints, func(h roleHint) bool { return h.Role == "imkerei-helfer" })
	if i < 0 {
		t.Fatal("no role hint imkerei-helfer")
	}
	h := m.Provides.RoleHints[i]
	if !slices.Equal(h.Rights, []string{api.RightHelp}) || h.Name["de"] != "Imkerei-Helfer" || h.Name["en"] != "Beekeeping helper" {
		t.Errorf("role hint %+v", h)
	}
	if req, ok := m.Provides.RightRequires[api.RightHelp]; ok {
		t.Errorf("%s requires %v", api.RightHelp, req)
	}

	pins, err := os.ReadFile("../../../../packaging/module-images.json")
	if err != nil {
		t.Fatal(err)
	}
	var images map[string]struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(pins, &images); err != nil {
		t.Fatal(err)
	}
	// A pin is set by the release; it must name this manifest version, never an older image.
	if pin, ok := images["imkerei"]; ok && pin.Version != m.Version {
		t.Errorf("packaging/module-images.json pins imkerei %s, module.json is %s", pin.Version, m.Version)
	}
}

// TestRecordsHelperDirectory: /vos/records names the helper directory,
// kept in memory only, and the helpers as subjects of the shares.
func TestRecordsHelperDirectory(t *testing.T) {
	e := newEnv(t)
	w := e.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	type text struct{ De, En string }
	var out struct {
		Records []struct {
			ID         string `json:"id"`
			Storage    string `json:"storage"`
			Subjects   text   `json:"data_subjects"`
			Categories text   `json:"data_categories"`
			Recipients text   `json:"recipients"`
		} `json:"records"`
	}
	decodeBody(t, w, &out)
	found := 0
	for _, r := range out.Records {
		switch r.ID {
		case "directory":
			found++
			if r.Storage != "memory" || !strings.Contains(r.Categories.De, "Paare Gastgeber – Helfer") || !strings.Contains(r.Categories.En, "in memory only") ||
				!strings.Contains(r.Recipients.De, "nie die Helfer anderer") {
				t.Errorf("directory: %+v", r)
			}
		case "apiary_members":
			found++
			if !strings.Contains(r.Subjects.De, "Gäste") || !strings.Contains(r.Subjects.En, "guests") {
				t.Errorf("apiary_members: %+v", r.Subjects)
			}
		}
	}
	if found != 2 {
		t.Fatalf("records %+v", out.Records)
	}
}
