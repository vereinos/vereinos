package api_test

import (
	"cmp"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/api"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/directory"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// shared is Anna's apiary A with hive H, its inspection I, its action X,
// a batch inspection BI of H and a quick check Q, shared with Bernd
// (EDITOR) and Clara (VIEWER); Dieter has an apiary B with hive HB of his
// own and no share.
type shared struct {
	*env
	anna, bernd, clara, dieter *http.Cookie
	a, b, h, hb, i, x, bi, q   idJSON
	berndM, claraM             memberIDJSON
	// ft is a feed type of Anna's, set by the tests that need one.
	ft string
}

type memberIDJSON struct {
	ID       string  `json:"id"`
	UserID   string  `json:"userId"`
	UserName *string `json:"userName"`
	Role     string  `json:"role"`
	Status   string  `json:"status"`
}

func newShared(t *testing.T) *shared {
	t.Helper()
	s := &shared{env: newEnv(t)}
	s.anna, s.bernd, s.clara, s.dieter = s.signIn(anna), s.signIn(bernd), s.signIn(clara), s.signIn(dieter)
	w := s.call(s.anna, "POST", "/api/apiaries", map[string]any{"name": "Garten am Bach", "location": "Chemnitz", "latitude": 50.83, "longitude": 12.92})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.a)
	w = s.call(s.dieter, "POST", "/api/apiaries", map[string]any{"name": "Waldrand"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.b)
	w = s.call(s.anna, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": s.a.ID})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.h)
	w = s.call(s.dieter, "POST", "/api/hives", map[string]any{"name": "Waldvolk", "apiaryId": s.b.ID})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.hb)
	w = s.call(s.anna, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-20T10:00:00.000Z"})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.i)
	w = s.call(s.anna, "POST", "/api/actions", map[string]any{"hiveId": s.h.ID, "type": "NOTE",
		"details": map[string]any{"type": "NOTE", "content": "Varroa-Windel"}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.x)
	s.berndM = s.share(s.a.ID, bernd, "EDITOR")
	s.claraM = s.share(s.a.ID, clara, "VIEWER")
	w = s.call(s.anna, "POST", "/api/batch-inspections", map[string]any{"name": "Herbstrunde", "apiaryId": s.a.ID, "hiveIds": []string{s.h.ID}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.bi)
	w = s.call(s.anna, "POST", "/api/quick-checks", map[string]any{"apiaryId": s.a.ID, "hiveId": s.h.ID, "tags": []string{"calm"}})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &s.q)
	return s
}

// share lets Anna share apiary id with u in role.
func (s *shared) share(id string, u user, role string) memberIDJSON {
	s.t.Helper()
	w := s.call(s.anna, "POST", "/api/apiaries/"+id+"/members", map[string]any{"userId": u.sub, "role": role})
	mustStatus(s.t, w, http.StatusCreated)
	var m memberIDJSON
	decodeBody(s.t, w, &m)
	return m
}

// splitBody gives H a brood box of 10 frames as Anna and returns a split
// of 2 of them.
func (s *shared) splitBody() map[string]any {
	s.t.Helper()
	w := s.call(s.anna, "PUT", "/api/hives/"+s.h.ID+"/boxes", map[string]any{"boxes": []any{box(0, 10, "BROOD", nil)}})
	mustStatus(s.t, w, http.StatusOK)
	var h struct {
		Boxes []struct {
			ID string `json:"id"`
		} `json:"boxes"`
	}
	decodeBody(s.t, w, &h)
	return map[string]any{"date": "2026-10-24T10:00:00.000Z", "newHiveName": "Ableger", "queenDisposition": "STAYED_WITH_SOURCE",
		"framesMoved": []any{map[string]any{"boxId": h.Boxes[0].ID, "count": 2}}}
}

// TestRoleMatrix: every endpoint of the rights per role, for the owner,
// an editor, a viewer and a stranger. A stranger always gets 404, never
// 403.
func TestRoleMatrix(t *testing.T) {
	// stranger is 404 unless set: only apiaries make strangers.
	type expect struct{ owner, editor, viewer, stranger int }
	cases := []struct {
		name         string
		method, path string
		body         func(s *shared) any
		want         expect
	}{
		{"read apiary", "GET", "/api/apiaries/{a}", nil, expect{200, 200, 200, 0}},
		{"read hives of apiary", "GET", "/api/hives?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"read hive", "GET", "/api/hives/{h}", nil, expect{200, 200, 200, 0}},
		{"create hive", "POST", "/api/hives", func(s *shared) any { return map[string]any{"name": "Neu", "apiaryId": s.a.ID} }, expect{201, 201, 403, 0}},
		{"change hive", "PATCH", "/api/hives/{h}", func(*shared) any { return map[string]any{"notes": "ruhig"} }, expect{200, 200, 403, 0}},
		{"archive hive", "DELETE", "/api/hives/{h}", nil, expect{200, 200, 403, 0}},
		{"change apiary", "PATCH", "/api/apiaries/{a}", func(*shared) any { return map[string]any{"name": "Neu"} }, expect{200, 403, 403, 0}},
		{"delete apiary", "DELETE", "/api/apiaries/{a}", nil, expect{200, 403, 403, 0}},
		{"delete hive for good", "DELETE", "/api/hives/{h}/permanent", nil, expect{204, 403, 403, 0}},
		{"list members", "GET", "/api/apiaries/{a}/members", nil, expect{200, 403, 403, 0}},
		{"add member", "POST", "/api/apiaries/{a}/members", func(*shared) any { return map[string]any{"userId": erika.sub, "role": "VIEWER"} }, expect{201, 403, 403, 0}},
		{"change member", "PATCH", "/api/apiaries/{a}/members/{m}", func(*shared) any { return map[string]any{"role": "VIEWER"} }, expect{200, 403, 403, 0}},
		{"remove member", "DELETE", "/api/apiaries/{a}/members/{m}", nil, expect{204, 403, 403, 0}},
		{"frame sizes", "GET", "/api/frame-sizes", nil, expect{200, 200, 200, 200}},
		{"replace boxes", "PUT", "/api/hives/{h}/boxes", func(*shared) any {
			return map[string]any{"boxes": []any{map[string]any{"position": 0, "frameCount": 10, "hasExcluder": false, "type": "BROOD"}}}
		}, expect{200, 200, 403, 0}},
		{"list inspections of apiary", "GET", "/api/inspections?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"overdue inspections of apiary", "GET", "/api/inspections/status/overdue?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"inspections due today of apiary", "GET", "/api/inspections/status/due-today?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"read inspection", "GET", "/api/inspections/{i}", nil, expect{200, 200, 200, 0}},
		{"create inspection", "POST", "/api/inspections", func(s *shared) any {
			return map[string]any{"hiveId": s.h.ID, "date": "2026-10-25T10:00:00.000Z", "notes": "ruhig"}
		}, expect{201, 201, 403, 0}},
		{"change inspection", "PATCH", "/api/inspections/{i}", func(*shared) any { return map[string]any{"notes": "sanft"} }, expect{200, 200, 403, 0}},
		{"delete inspection", "DELETE", "/api/inspections/{i}", nil, expect{200, 200, 403, 0}},
		{"delete inspection, revert frames", "DELETE", "/api/inspections/{i}?revertFrames=true", nil, expect{200, 200, 403, 0}},
		{"create inspection with actions", "POST", "/api/inspections", func(s *shared) any {
			return map[string]any{"hiveId": s.h.ID, "date": "2026-10-25T10:00:00.000Z", "actions": []any{
				map[string]any{"type": "FRAME", "details": map[string]any{"type": "FRAME", "quantity": 1}}}}
		}, expect{201, 201, 403, 0}},
		{"replace actions of inspection", "PATCH", "/api/inspections/{i}", func(*shared) any {
			return map[string]any{"actions": []any{map[string]any{"type": "OTHER", "details": map[string]any{"type": "OTHER"}}}}
		}, expect{200, 200, 403, 0}},
		{"list actions", "GET", "/api/actions", nil, expect{200, 200, 200, 200}},
		{"list actions of apiary", "GET", "/api/actions?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"list actions of hive", "GET", "/api/actions?hiveId={h}", nil, expect{200, 200, 200, 200}},
		{"create action", "POST", "/api/actions", func(s *shared) any {
			return map[string]any{"hiveId": s.h.ID, "type": "MAINTENANCE", "details": map[string]any{"type": "MAINTENANCE",
				"component": "BOX", "status": "CLEANED"}}
		}, expect{201, 201, 403, 0}},
		{"change action", "PUT", "/api/actions/{x}", func(*shared) any { return map[string]any{"notes": "neu"} }, expect{200, 200, 403, 0}},
		{"delete action", "DELETE", "/api/actions/{x}", nil, expect{200, 200, 403, 0}},
		{"list batches", "GET", "/api/batch-inspections", nil, expect{200, 200, 200, 200}},
		{"list batches of apiary", "GET", "/api/batch-inspections?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"read batch", "GET", "/api/batch-inspections/{bi}", nil, expect{200, 200, 200, 0}},
		{"create batch", "POST", "/api/batch-inspections", func(s *shared) any {
			return map[string]any{"name": "Neu", "apiaryId": s.a.ID, "hiveIds": []string{s.h.ID}}
		}, expect{201, 201, 403, 0}},
		{"rename batch", "PATCH", "/api/batch-inspections/{bi}", func(*shared) any { return map[string]any{"name": "Neu"} }, expect{200, 200, 403, 0}},
		{"reorder batch", "PATCH", "/api/batch-inspections/{bi}/reorder", func(s *shared) any {
			return map[string]any{"hiveOrders": []any{map[string]any{"hiveId": s.h.ID, "order": 3}}}
		}, expect{200, 200, 403, 0}},
		{"delete batch", "DELETE", "/api/batch-inspections/{bi}", nil, expect{200, 200, 403, 0}},
		{"start batch", "POST", "/api/batch-inspections/{bi}/start", nil, expect{201, 201, 403, 0}},
		{"current hive of batch", "GET", "/api/batch-inspections/{bi}/current", nil, expect{200, 200, 200, 0}},
		{"skip hive of batch", "POST", "/api/batch-inspections/{bi}/skip", nil, expect{201, 201, 403, 0}},
		{"cancel hive of batch", "DELETE", "/api/batch-inspections/{bi}/hives/{h}", nil, expect{200, 200, 403, 0}},
		{"inspect hive of batch", "POST", "/api/batch-inspections/{bi}/inspect", func(s *shared) any {
			return map[string]any{"hiveId": s.h.ID, "date": "2026-10-26T10:00:00.000Z", "actions": []any{frame(1)}}
		}, expect{201, 201, 403, 0}},
		{"list quick checks", "GET", "/api/quick-checks", nil, expect{200, 200, 200, 200}},
		{"list quick checks of apiary", "GET", "/api/quick-checks?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"read quick check", "GET", "/api/quick-checks/{q}", nil, expect{200, 200, 200, 0}},
		{"create quick check", "POST", "/api/quick-checks", func(s *shared) any {
			return map[string]any{"apiaryId": s.a.ID, "note": "Stand gemäht"}
		}, expect{201, 201, 403, 0}},
		{"create quick check of hive", "POST", "/api/quick-checks", func(s *shared) any {
			return map[string]any{"apiaryId": s.a.ID, "hiveId": s.h.ID, "tags": []string{"needs_super"}}
		}, expect{201, 201, 403, 0}},
		{"delete quick check", "DELETE", "/api/quick-checks/{q}", nil, expect{204, 204, 403, 0}},
		{"round", "GET", "/api/today/round/{a}", nil, expect{200, 200, 200, 0}},
		{"split hive", "POST", "/api/hives/{h}/split", func(s *shared) any { return s.splitBody() }, expect{201, 201, 403, 0}},
		{"undo split", "DELETE", "/api/hives/{h}/splits/{sp}", nil, expect{200, 200, 403, 0}},
		{"create treatment", "POST", "/api/actions", func(s *shared) any {
			return treatmentBody(s.h.ID, "2026-10-25T10:00:00.000Z", map[string]any{"product": "Thymol", "quantity": 2, "unit": "g",
				"productId": store.BuiltinTreatmentProducts[3].ID})
		}, expect{201, 201, 403, 0}},
		{"create treatment at an inspection", "POST", "/api/inspections", func(s *shared) any {
			return map[string]any{"hiveId": s.h.ID, "date": "2026-10-25T10:00:00.000Z", "actions": []any{
				action("TREATMENT", map[string]any{"product": "Thymol", "unit": "g"}, nil)}}
		}, expect{201, 201, 403, 0}},
		{"change action to a treatment", "PUT", "/api/actions/{x}", func(*shared) any {
			return action("TREATMENT", map[string]any{"product": "Thymol", "unit": "g"}, nil)
		}, expect{200, 200, 403, 0}},
		{"treatment products", "GET", "/api/treatment-products", nil, expect{200, 200, 200, 200}},
		{"treatment products of apiary", "GET", "/api/treatment-products?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"create treatment product", "POST", "/api/treatment-products", func(*shared) any {
			return map[string]any{"name": "Eigenes Mittel", "physicalForm": "LIQUID"}
		}, expect{201, 201, 201, 201}},
		{"change treatment product of the keeper", "PUT", "/api/treatment-products/{tp}", func(*shared) any {
			return map[string]any{"withdrawalPeriodDays": 3}
		}, expect{200, 404, 404, 404}},
		{"delete treatment product of the keeper", "DELETE", "/api/treatment-products/{tp}", nil, expect{200, 404, 404, 404}},
		{"feed types", "GET", "/api/users/feed-types", nil, expect{200, 200, 200, 200}},
		{"feed types of apiary", "GET", "/api/users/feed-types?apiaryId={a}", nil, expect{200, 200, 200, 0}},
		{"create feed type", "POST", "/api/users/feed-types", func(*shared) any {
			return map[string]any{"label": "Eigener Sirup", "form": "SYRUP", "density": 1.3, "sugarContent": 60}
		}, expect{201, 201, 201, 201}},
		{"change feed type of the keeper", "PUT", "/api/users/feed-types/{ft}", func(*shared) any {
			return map[string]any{"sugarContent": 65}
		}, expect{200, 404, 404, 404}},
		{"delete feed type of the keeper", "DELETE", "/api/users/feed-types/{ft}", nil, expect{204, 404, 404, 404}},
		{"feed with a feed type of the keeper", "POST", "/api/actions", func(s *shared) any {
			return action("FEEDING", map[string]any{"feedType": "x", "feedTypeId": s.ft, "amount": 1, "unit": "kg"}, map[string]any{"hiveId": s.h.ID})
		}, expect{201, 201, 403, 0}},
		{"veterinary medicines", "GET", "/api/veterinary-medicines", nil, expect{200, 200, 200, 200}},
		{"list stock items", "GET", "/api/inventory/items", nil, expect{200, 200, 200, 200}},
		{"create stock item", "POST", "/api/inventory/items", func(*shared) any {
			return map[string]any{"name": "Thymovar", "category": "TREATMENT", "unit": "pcs", "catalogId": "thymovar"}
		}, expect{201, 201, 201, 201}},
		{"change stock item of the keeper", "PATCH", "/api/inventory/items/{item}", func(*shared) any {
			return map[string]any{"minQuantity": 2}
		}, expect{200, 404, 404, 404}},
		{"delete stock item of the keeper", "DELETE", "/api/inventory/items/{item}", nil, expect{204, 404, 404, 404}},
		{"movements of the keeper", "GET", "/api/inventory/items/{item}/movements", nil, expect{200, 404, 404, 404}},
		{"book on an item of the keeper", "POST", "/api/inventory/items/{item}/movements", func(*shared) any {
			return map[string]any{"type": "ADJUSTMENT", "quantity": 1, "date": "2026-10-25T10:00:00.000Z"}
		}, expect{201, 404, 404, 404}},
		{"lots of the keeper", "GET", "/api/inventory/items/{item}/lots", nil, expect{200, 404, 404, 404}},
		{"lots of the keeper for a treatment", "GET", "/api/apiaries/{a}/treatment-lots?productId=x", nil, expect{200, 200, 403, 0}},
	}
	for _, tc := range cases {
		for _, who := range []string{"owner", "editor", "viewer", "stranger"} {
			t.Run(tc.name+"/"+who, func(t *testing.T) {
				s := newShared(t)
				sp := ""
				if strings.Contains(tc.path, "{sp}") {
					w := s.call(s.anna, "POST", "/api/hives/"+s.h.ID+"/split", s.splitBody())
					mustStatus(t, w, http.StatusCreated)
					var out struct {
						SplitID string `json:"splitId"`
					}
					decodeBody(t, w, &out)
					sp = out.SplitID
				}
				tp, item := "", ""
				if strings.Contains(tc.path, "{tp}") {
					tp = s.create(s.anna, "/api/treatment-products", map[string]any{"name": "Mittel der Halterin", "physicalForm": "GEL"})
				}
				if strings.Contains(tc.path, "{ft}") || strings.Contains(tc.name, "feed type of the keeper") {
					s.ft = s.create(s.anna, "/api/users/feed-types", map[string]any{"label": "Sirup der Halterin", "form": "SYRUP", "sugarContent": 50})
				}
				if strings.Contains(tc.path, "{item}") {
					item = s.create(s.anna, "/api/inventory/items", map[string]any{"name": "Apiguard", "category": "TREATMENT", "unit": "g"})
				}
				path := strings.NewReplacer("{a}", s.a.ID, "{h}", s.h.ID, "{m}", s.berndM.ID, "{i}", s.i.ID, "{x}", s.x.ID,
					"{bi}", s.bi.ID, "{q}", s.q.ID, "{sp}", sp, "{tp}", tp, "{ft}", s.ft, "{item}", item).Replace(tc.path)
				// Skip and inspect need a started batch.
				if strings.HasSuffix(path, "/skip") || strings.HasSuffix(path, "/inspect") {
					mustStatus(t, s.call(s.anna, "POST", "/api/batch-inspections/"+s.bi.ID+"/start", nil), http.StatusCreated)
				}
				var body any
				if tc.body != nil {
					body = tc.body(s)
				}
				c, want := s.anna, tc.want.owner
				switch who {
				case "editor":
					c, want = s.bernd, tc.want.editor
				case "viewer":
					c, want = s.clara, tc.want.viewer
				case "stranger":
					c, want = s.dieter, cmp.Or(tc.want.stranger, http.StatusNotFound)
				}
				w := s.call(c, tc.method, path, body)
				mustStatus(t, w, want)
				if want == http.StatusForbidden {
					var e struct {
						Message string `json:"message"`
					}
					decodeBody(t, w, &e)
					if who == "viewer" && e.Message != "You have view-only access to this apiary" {
						t.Errorf("message %q", e.Message)
					}
				}
			})
		}
	}
}

func TestSharedLists(t *testing.T) {
	s := newShared(t)
	var list struct {
		Apiaries []struct {
			ID       string `json:"id"`
			Role     string `json:"role"`
			IsShared bool   `json:"isShared"`
		} `json:"apiaries"`
		PendingMemberships int `json:"pendingMemberships"`
	}
	for _, tc := range []struct {
		c      *http.Cookie
		role   string
		shared bool
	}{{s.anna, "OWNER", false}, {s.bernd, "EDITOR", true}, {s.clara, "VIEWER", true}} {
		decodeBody(t, s.call(tc.c, "GET", "/api/apiaries", nil), &list)
		if len(list.Apiaries) != 1 || list.Apiaries[0].ID != s.a.ID || list.Apiaries[0].Role != tc.role || list.Apiaries[0].IsShared != tc.shared || list.PendingMemberships != 0 {
			t.Errorf("%s: %+v", tc.role, list)
		}
		var hives []idJSON
		decodeBody(t, s.call(tc.c, "GET", "/api/hives", nil), &hives)
		if len(hives) != 1 || hives[0].ID != s.h.ID {
			t.Errorf("%s hives: %+v", tc.role, hives)
		}
	}
	// Dieter sees only his own.
	decodeBody(t, s.call(s.dieter, "GET", "/api/apiaries", nil), &list)
	if len(list.Apiaries) != 1 || list.Apiaries[0].ID != s.b.ID || list.Apiaries[0].Role != "OWNER" {
		t.Errorf("Dieter: %+v", list)
	}
	// The members list has names from the directory.
	var members []memberIDJSON
	decodeBody(t, s.call(s.anna, "GET", "/api/apiaries/"+s.a.ID+"/members", nil), &members)
	names := map[string]string{}
	for _, m := range members {
		if m.UserName == nil || m.Status != "ACTIVE" {
			t.Errorf("member %+v", m)
			continue
		}
		names[m.UserID] = *m.UserName + "/" + m.Role
	}
	if len(members) != 2 || names[bernd.sub] != bernd.name+"/EDITOR" || names[clara.sub] != clara.name+"/VIEWER" {
		t.Errorf("members: %v", names)
	}
}

// TestLeave: a helper leaves; someone who is no helper gets 404. The read
// right is enough to leave.
func TestLeave(t *testing.T) {
	s := newShared(t)
	readOnly := s.signIn(user{clara.sub, clara.name, []string{api.RightRead}})
	mustStatus(t, s.call(readOnly, "DELETE", "/api/apiaries/"+s.a.ID+"/members/me", nil), http.StatusNoContent)
	mustStatus(t, s.call(s.clara, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusNotFound)
	mustStatus(t, s.call(s.clara, "DELETE", "/api/apiaries/"+s.a.ID+"/members/me", nil), http.StatusNotFound)
	mustStatus(t, s.call(s.anna, "DELETE", "/api/apiaries/"+s.a.ID+"/members/me", nil), http.StatusNotFound)
	mustStatus(t, s.call(s.dieter, "DELETE", "/api/apiaries/"+s.a.ID+"/members/me", nil), http.StatusNotFound)
	mustStatus(t, s.call(s.bernd, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusOK)
	noRight := s.signIn(user{bernd.sub, bernd.name, nil})
	mustStatus(t, s.call(noRight, "DELETE", "/api/apiaries/"+s.a.ID+"/members/me", nil), http.StatusForbidden)
}

func TestIDOR(t *testing.T) {
	s := newShared(t)
	// Anna has a second apiary C where Bernd only views.
	var c idJSON
	decodeBody(t, s.call(s.anna, "POST", "/api/apiaries", map[string]any{"name": "Obstwiese"}), &c)
	s.share(c.ID, bernd, "VIEWER")

	// Bernd (editor of A) creates no hive in Dieter's B and moves none
	// there, even with its ID.
	mustStatus(t, s.call(s.bernd, "POST", "/api/hives", map[string]any{"name": "Kuckuck", "apiaryId": s.b.ID}), http.StatusNotFound)
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"apiaryId": s.b.ID}), http.StatusNotFound)
	// To C, where he only views, he moves nothing either.
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"apiaryId": c.ID}), http.StatusForbidden)
	// Anna may move it to C.
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"apiaryId": c.ID}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"apiaryId": s.a.ID}), http.StatusOK)

	// A member ID of A changes nothing over B, not even for B's owner.
	for _, tc := range []struct {
		method string
		body   any
	}{{"PATCH", map[string]any{"role": "VIEWER"}}, {"DELETE", nil}} {
		mustStatus(t, s.call(s.dieter, tc.method, "/api/apiaries/"+s.b.ID+"/members/"+s.berndM.ID, tc.body), http.StatusNotFound)
	}
	var members []memberIDJSON
	decodeBody(t, s.call(s.anna, "GET", "/api/apiaries/"+s.a.ID+"/members", nil), &members)
	if len(members) != 2 {
		t.Fatalf("members of A: %+v", members)
	}
	// The filter by a foreign apiary: 404, in the query and the header.
	mustStatus(t, s.call(s.bernd, "GET", "/api/hives?apiaryId="+s.b.ID, nil), http.StatusNotFound)
	r := httptest.NewRequest("GET", "/api/hives", nil)
	r.AddCookie(s.bernd)
	r.Header.Set("X-Apiary-Id", s.b.ID)
	mustStatus(t, s.do(r), http.StatusNotFound)
	mustStatus(t, s.call(s.dieter, "GET", "/api/hives?apiaryId="+s.a.ID, nil), http.StatusNotFound)
}

// TestMoveHive: a hive moves only between apiaries of the same owner, so
// that neither a helper nor an owner hands it to someone else.
func TestMoveHive(t *testing.T) {
	s := newShared(t)
	create := func(c *http.Cookie, name string) idJSON {
		t.Helper()
		w := s.call(c, "POST", "/api/apiaries", map[string]any{"name": name})
		mustStatus(t, w, http.StatusCreated)
		var a idJSON
		decodeBody(t, w, &a)
		return a
	}
	own := create(s.bernd, "Bernds Garten")
	w := s.call(s.dieter, "POST", "/api/apiaries/"+s.b.ID+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"})
	mustStatus(t, w, http.StatusCreated)
	w = s.call(s.dieter, "POST", "/api/apiaries/"+s.b.ID+"/members", map[string]any{"userId": anna.sub, "role": "EDITOR"})
	mustStatus(t, w, http.StatusCreated)
	c := create(s.anna, "Obstwiese")
	s.share(c.ID, bernd, "EDITOR")
	var bh idJSON
	w = s.call(s.bernd, "POST", "/api/hives", map[string]any{"name": "Bernds Volk", "apiaryId": own.ID})
	mustStatus(t, w, http.StatusCreated)
	decodeBody(t, w, &bh)

	apiaryOf := func(c *http.Cookie, hive string) string {
		t.Helper()
		w := s.call(c, "GET", "/api/hives/"+hive, nil)
		mustStatus(t, w, http.StatusOK)
		var h struct {
			ApiaryID string `json:"apiaryId"`
		}
		decodeBody(t, w, &h)
		return h.ApiaryID
	}
	for _, tc := range []struct {
		name   string
		who    *http.Cookie
		hive   string
		to     string
		status int
	}{
		{"editor to his own apiary", s.bernd, s.h.ID, own.ID, http.StatusForbidden},
		{"editor between two owners", s.bernd, s.h.ID, s.b.ID, http.StatusForbidden},
		{"editor into the owner's apiary", s.bernd, bh.ID, s.a.ID, http.StatusForbidden},
		{"owner to an apiary where she edits", s.anna, s.h.ID, s.b.ID, http.StatusForbidden},
		{"owner between her apiaries", s.anna, s.h.ID, c.ID, http.StatusOK},
		{"editor between apiaries of one owner", s.bernd, s.h.ID, s.a.ID, http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := apiaryOf(tc.who, tc.hive)
			w := s.call(tc.who, "PATCH", "/api/hives/"+tc.hive, map[string]any{"apiaryId": tc.to, "notes": "umgezogen"})
			mustStatus(t, w, tc.status)
			after := apiaryOf(tc.who, tc.hive)
			if tc.status != http.StatusOK {
				if !strings.Contains(w.Body.String(), "same owner") {
					t.Fatalf("body %s", w.Body.String())
				}
				if after != before {
					t.Fatalf("hive moved from %s to %s", before, after)
				}
				return
			}
			if after != tc.to {
				t.Fatalf("hive in %s, want %s", after, tc.to)
			}
		})
	}
	// Anna still owns her hive: she reaches it, and Bernd cannot delete it.
	if got := apiaryOf(s.anna, s.h.ID); got != s.a.ID {
		t.Fatalf("Anna's hive in %s", got)
	}
	mustStatus(t, s.call(s.bernd, "DELETE", "/api/hives/"+s.h.ID+"/permanent", nil), http.StatusForbidden)
	var dieters []struct {
		ID string `json:"id"`
	}
	decodeBody(t, s.call(s.dieter, "GET", "/api/hives?apiaryId="+s.b.ID, nil), &dieters)
	if len(dieters) != 1 || dieters[0].ID != s.hb.ID {
		t.Fatalf("hives in Dieter's apiary: %+v", dieters)
	}
}

// TestShareNeedsCoreRight: the rights of the core come first.
func TestShareNeedsCoreRight(t *testing.T) {
	s := newShared(t)
	viewerNoRead := s.signIn(user{clara.sub, clara.name, []string{api.RightWrite}})
	mustStatus(t, s.call(viewerNoRead, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusForbidden)
	mustStatus(t, s.call(viewerNoRead, "GET", "/api/hives/"+s.h.ID, nil), http.StatusForbidden)
	editorReadOnly := s.signIn(user{bernd.sub, bernd.name, []string{api.RightRead}})
	mustStatus(t, s.call(editorReadOnly, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusOK)
	mustStatus(t, s.call(editorReadOnly, "GET", "/api/hives/"+s.h.ID, nil), http.StatusOK)
	mustStatus(t, s.call(editorReadOnly, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"notes": "x"}), http.StatusForbidden)
	mustStatus(t, s.call(editorReadOnly, "POST", "/api/hives", map[string]any{"name": "x", "apiaryId": s.a.ID}), http.StatusForbidden)
	mustStatus(t, s.call(editorReadOnly, "GET", "/api/directory", nil), http.StatusForbidden)
}

// TestVanishing: a helper missing from the directory loses access at once,
// the row stays with missing_since, access comes back with the helper, and
// after 30 days the row is gone.
func TestVanishing(t *testing.T) {
	s := newShared(t)
	ctx := t.Context()
	s.setDirectory(anna, clara, dieter, erika)
	s.now = s.now.Add(directory.RefreshEvery)
	mustStatus(t, s.call(s.bernd, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusNotFound)
	mustStatus(t, s.call(s.bernd, "GET", "/api/hives/"+s.h.ID, nil), http.StatusNotFound)
	mustStatus(t, s.call(s.clara, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusOK)
	var members []memberIDJSON
	decodeBody(t, s.call(s.anna, "GET", "/api/apiaries/"+s.a.ID+"/members", nil), &members)
	if len(members) != 1 || members[0].UserID != clara.sub {
		t.Fatalf("members while Bernd is missing: %+v", members)
	}
	mustStatus(t, s.call(s.anna, "PATCH", "/api/apiaries/"+s.a.ID+"/members/"+s.berndM.ID, map[string]any{"role": "VIEWER"}), http.StatusNotFound)
	if ids := directoryIDs(t, s.env, s.anna); slices.Contains(ids, bernd.sub) {
		t.Fatalf("Bernd in the directory: %v", ids)
	}
	var ex struct {
		Memberships []struct {
			ApiaryID     string  `json:"apiaryId"`
			MissingSince *string `json:"missingSince"`
		} `json:"memberships"`
	}
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+bernd.sub), &ex)
	if len(ex.Memberships) != 1 || ex.Memberships[0].MissingSince == nil {
		t.Fatalf("Bernd's row while missing: %+v", ex)
	}

	// Back: access again.
	s.setDirectory(anna, bernd, clara, dieter, erika)
	s.now = s.now.Add(directory.RefreshEvery)
	mustStatus(t, s.call(s.bernd, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusOK)
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+bernd.sub), &ex)
	if len(ex.Memberships) != 1 || ex.Memberships[0].MissingSince != nil {
		t.Fatalf("Bernd's row when back: %+v", ex)
	}

	// Missing for 30 days: the background reconciliation deletes the row,
	// without any request.
	s.setDirectory(anna, clara, dieter, erika)
	s.now = s.now.Add(directory.RefreshEvery)
	s.dir.Refresh(ctx)
	s.now = s.now.Add(store.MissingRetention - time.Minute)
	s.dir.Refresh(ctx)
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+bernd.sub), &ex)
	if len(ex.Memberships) != 1 {
		t.Fatalf("row deleted before 30 days: %+v", ex)
	}
	s.now = s.now.Add(directory.RefreshEvery)
	s.dir.Refresh(ctx)
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+bernd.sub), &ex)
	if len(ex.Memberships) != 0 {
		t.Fatalf("row after 30 days: %+v", ex)
	}
	decodeBody(t, s.vosCall("GET", "/vos/export?subject="+clara.sub), &ex)
	if len(ex.Memberships) != 1 {
		t.Fatalf("Clara's row: %+v", ex)
	}
}

// TestFailClosedAPI: without a fresh directory, shares do not count; owners
// go on.
func TestFailClosedAPI(t *testing.T) {
	s := newShared(t)
	s.setDirStatus(http.StatusInternalServerError)
	s.now = s.now.Add(directory.RefreshEvery)
	mustStatus(t, s.call(s.bernd, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusOK)
	s.now = s.now.Add(directory.MaxAge)
	for _, c := range []*http.Cookie{s.bernd, s.clara} {
		mustStatus(t, s.call(c, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusNotFound)
		mustStatus(t, s.call(c, "GET", "/api/hives/"+s.h.ID, nil), http.StatusNotFound)
	}
	mustStatus(t, s.call(s.anna, "PATCH", "/api/hives/"+s.h.ID, map[string]any{"notes": "allein"}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "GET", "/api/directory", nil), http.StatusServiceUnavailable)
	w := s.call(s.anna, "POST", "/api/apiaries/"+s.a.ID+"/members", map[string]any{"userId": erika.sub, "role": "VIEWER"})
	mustStatus(t, w, http.StatusServiceUnavailable)
	if !strings.Contains(w.Body.String(), "directory_unavailable") {
		t.Fatalf("body %s", w.Body.String())
	}
	// The owner still sees and removes shares.
	var members []memberIDJSON
	decodeBody(t, s.call(s.anna, "GET", "/api/apiaries/"+s.a.ID+"/members", nil), &members)
	if len(members) != 2 {
		t.Fatalf("members: %+v", members)
	}
	// The names went with the directory.
	for _, m := range members {
		if m.UserName != nil {
			t.Fatalf("name of a stale directory: %+v", m)
		}
	}
	mustStatus(t, s.call(s.anna, "DELETE", "/api/apiaries/"+s.a.ID+"/members/"+s.claraM.ID, nil), http.StatusNoContent)
	// The core is back.
	s.setDirStatus(0)
	s.now = s.now.Add(directory.RefreshEvery)
	mustStatus(t, s.call(s.bernd, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusOK)
	mustStatus(t, s.call(s.clara, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusNotFound)
}

// TestCoreRefusesDirectory: a 401 or 403 of the core ends shares and drops
// the names at once, not after MaxAge.
func TestCoreRefusesDirectory(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			s := newShared(t)
			s.setDirStatus(status)
			s.now = s.now.Add(directory.RefreshEvery)
			mustStatus(t, s.call(s.bernd, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusNotFound)
			var members []memberIDJSON
			decodeBody(t, s.call(s.anna, "GET", "/api/apiaries/"+s.a.ID+"/members", nil), &members)
			if len(members) != 2 {
				t.Fatalf("members: %+v", members)
			}
			for _, m := range members {
				if m.UserName != nil {
					t.Fatalf("name after %d: %+v", status, m)
				}
			}
			s.setDirStatus(0)
			s.now = s.now.Add(directory.RefreshEvery)
			mustStatus(t, s.call(s.bernd, "GET", "/api/apiaries/"+s.a.ID, nil), http.StatusOK)
		})
	}
}

func TestAddMember(t *testing.T) {
	s := newShared(t)
	path := "/api/apiaries/" + s.a.ID + "/members"
	for _, tc := range []struct {
		name string
		body any
		want int
	}{
		{"not in the directory", map[string]any{"userId": "sub-nobody", "role": "VIEWER"}, http.StatusBadRequest},
		{"self", map[string]any{"userId": anna.sub, "role": "EDITOR"}, http.StatusConflict},
		{"twice", map[string]any{"userId": bernd.sub, "role": "VIEWER"}, http.StatusConflict},
		{"owner role", map[string]any{"userId": erika.sub, "role": "OWNER"}, http.StatusBadRequest},
		{"unknown field", map[string]any{"userId": erika.sub, "role": "VIEWER", "email": "e@example.org"}, http.StatusBadRequest},
		{"no role", map[string]any{"userId": erika.sub}, http.StatusBadRequest},
		{"no user", map[string]any{"role": "VIEWER"}, http.StatusBadRequest},
		{"null user", map[string]any{"userId": nil, "role": "VIEWER"}, http.StatusBadRequest},
		{"too long", map[string]any{"userId": strings.Repeat("x", 257), "role": "VIEWER"}, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mustStatus(t, s.call(s.anna, "POST", path, tc.body), tc.want)
		})
	}
	// PATCH: role and status ACTIVE only.
	mpath := path + "/" + s.claraM.ID
	for _, tc := range []struct {
		name string
		body any
		want int
	}{
		{"owner role", map[string]any{"role": "OWNER"}, http.StatusBadRequest},
		{"pending", map[string]any{"status": "PENDING"}, http.StatusBadRequest},
		{"unknown field", map[string]any{"userId": erika.sub}, http.StatusBadRequest},
		{"active", map[string]any{"status": "ACTIVE"}, http.StatusOK},
		{"editor", map[string]any{"role": "EDITOR", "status": "ACTIVE"}, http.StatusOK},
		{"unknown member", map[string]any{"role": "EDITOR"}, http.StatusNotFound},
	} {
		t.Run("patch "+tc.name, func(t *testing.T) {
			p := mpath
			if tc.name == "unknown member" {
				p = path + "/00000000-0000-4000-8000-999999999999"
			}
			mustStatus(t, s.call(s.anna, "PATCH", p, tc.body), tc.want)
		})
	}
	mustStatus(t, s.call(s.clara, "POST", "/api/hives", map[string]any{"name": "Von Clara", "apiaryId": s.a.ID}), http.StatusCreated)

	// A member who joins the club later: the unknown sub forces a fetch,
	// at most every 30 seconds.
	newcomer := user{"sub-fritz-Z1", "Fritz Neu", readWrite}
	s.setDirectory(anna, bernd, clara, dieter, erika, newcomer)
	s.now = s.now.Add(directory.ForceEvery - time.Second)
	mustStatus(t, s.call(s.anna, "POST", path, map[string]any{"userId": newcomer.sub, "role": "VIEWER"}), http.StatusBadRequest)
	s.now = s.now.Add(time.Second)
	mustStatus(t, s.call(s.anna, "POST", path, map[string]any{"userId": newcomer.sub, "role": "VIEWER"}), http.StatusCreated)
}

func directoryIDs(t *testing.T, e *env, c *http.Cookie) []string {
	t.Helper()
	w := e.call(c, "GET", "/api/directory", nil)
	mustStatus(t, w, http.StatusOK)
	var out struct {
		Members []struct {
			UserID string `json:"userId"`
			Name   string `json:"name"`
		} `json:"members"`
	}
	decodeBody(t, w, &out)
	var ids []string
	for _, m := range out.Members {
		ids = append(ids, m.UserID)
	}
	return ids
}

func TestDirectory(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(clara)
	// By name, without the caller.
	if got, want := directoryIDs(t, e, c), []string{anna.sub, bernd.sub, dieter.sub, erika.sub}; !slices.Equal(got, want) {
		t.Fatalf("directory = %v, want %v", got, want)
	}
	readOnly := e.signIn(user{clara.sub, clara.name, []string{api.RightRead}})
	mustStatus(t, e.call(readOnly, "GET", "/api/directory", nil), http.StatusForbidden)
	// Many requests, one fetch.
	for range 5 {
		directoryIDs(t, e, c)
	}
	e.mu.Lock()
	calls := e.dirCalls
	e.mu.Unlock()
	if calls != 1 {
		t.Fatalf("directory fetched %d times", calls)
	}
}

// TestNoNamesInDatabase: no column of the database holds a display name.
func TestNoNamesInDatabase(t *testing.T) {
	s := newShared(t)
	mustStatus(t, s.call(s.anna, "GET", "/api/apiaries/"+s.a.ID+"/members", nil), http.StatusOK)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/apiaries/"+s.a.ID+"/members/"+s.claraM.ID, map[string]any{"role": "EDITOR"}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "GET", "/api/directory", nil), http.StatusOK)
	s.share(s.a.ID, erika, "VIEWER")
	// Inspections: the names of their creators are looked up, never stored.
	mustStatus(t, s.call(s.bernd, "POST", "/api/inspections", map[string]any{"hiveId": s.h.ID, "date": "2026-10-22T10:00:00.000Z",
		"notes": "Wabenkontrolle", "observations": map[string]any{"strength": 7, "additionalObservations": []any{"calm"}}}), http.StatusCreated)
	mustStatus(t, s.call(s.anna, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"notes": "Futter reicht"}), http.StatusOK)
	mustStatus(t, s.call(s.anna, "PUT", "/api/hives/"+s.h.ID+"/boxes", map[string]any{"boxes": []any{
		map[string]any{"position": 0, "frameCount": 10, "hasExcluder": false, "type": "BROOD"}}}), http.StatusOK)
	// Actions: the names of their creators are looked up, never stored.
	mustStatus(t, s.call(s.bernd, "POST", "/api/actions", map[string]any{"hiveId": s.h.ID, "type": "FEEDING", "notes": "Futterkranz",
		"details": map[string]any{"type": "FEEDING", "feedType": "Zuckerwasser", "amount": 2, "unit": "l"}}), http.StatusCreated)
	// Feed types: the label is the person's own text, the owner a subject.
	ft := s.create(s.anna, "/api/users/feed-types", map[string]any{"label": "Sirup vom Imkerhof", "form": "SYRUP", "sugarContent": 60})
	mustStatus(t, s.call(s.bernd, "POST", "/api/actions", map[string]any{"hiveId": s.h.ID, "type": "FEEDING",
		"details": map[string]any{"type": "FEEDING", "feedType": "Sirup vom Imkerhof", "feedTypeId": ft, "amount": 2, "unit": "l"}}), http.StatusCreated)
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/inspections/"+s.i.ID, map[string]any{"actions": []any{
		map[string]any{"type": "NOTE", "details": map[string]any{"type": "NOTE", "content": "Baurahmen geschnitten"}}}}), http.StatusOK)
	w := s.call(s.anna, "GET", "/api/actions", nil)
	if !strings.Contains(w.Body.String(), bernd.name) || !strings.Contains(w.Body.String(), anna.name) {
		t.Fatalf("names of the creators of actions missing: %s", w.Body.String())
	}
	// Batch inspections and quick checks: the same.
	mustStatus(t, s.call(s.bernd, "PATCH", "/api/batch-inspections/"+s.bi.ID, map[string]any{"name": "Runde von Bernd"}), http.StatusOK)
	mustStatus(t, s.call(s.bernd, "POST", "/api/batch-inspections/"+s.bi.ID+"/start", nil), http.StatusCreated)
	mustStatus(t, s.call(s.bernd, "POST", "/api/batch-inspections/"+s.bi.ID+"/inspect", map[string]any{"hiveId": s.h.ID,
		"date": "2026-10-23T10:00:00.000Z", "notes": "in der Runde"}), http.StatusCreated)
	mustStatus(t, s.call(s.bernd, "POST", "/api/quick-checks", map[string]any{"apiaryId": s.a.ID, "note": "Notiz von Bernd",
		"tags": []string{"needs_super"}}), http.StatusCreated)
	w = s.call(s.clara, "GET", "/api/quick-checks", nil)
	if !strings.Contains(w.Body.String(), bernd.name) || !strings.Contains(w.Body.String(), anna.name) {
		t.Fatalf("names of the creators of quick checks missing: %s", w.Body.String())
	}
	mustStatus(t, s.call(s.clara, "GET", "/api/today/round/"+s.a.ID, nil), http.StatusOK)
	for _, c := range []*http.Cookie{s.anna, s.bernd, s.clara} {
		w := s.call(c, "GET", "/api/inspections", nil)
		mustStatus(t, w, http.StatusOK)
		if !strings.Contains(w.Body.String(), bernd.name) || !strings.Contains(w.Body.String(), anna.name) {
			t.Fatalf("names of the creators missing: %s", w.Body.String())
		}
	}

	db, err := sql.Open("sqlite", s.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tables, err := s.st.Tables(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	searched := 0
	for _, table := range tables {
		rows, err := db.Query(`SELECT name FROM pragma_table_info(?) WHERE type = 'TEXT'`, table)
		if err != nil {
			t.Fatal(err)
		}
		var cols []string
		for rows.Next() {
			var col string
			if err := rows.Scan(&col); err != nil {
				t.Fatal(err)
			}
			cols = append(cols, col)
		}
		rows.Close()
		for _, col := range cols {
			for _, u := range []user{anna, bernd, clara, dieter, erika} {
				// The full name and the family name; LIKE ignores case, and
				// the first names are part of the test subjects.
				fields := strings.Fields(u.name)
				for _, part := range []string{u.name, fields[len(fields)-1]} {
					var n int
					// Table and column names come from the schema.
					q := `SELECT count(*) FROM "` + table + `" WHERE "` + col + `" LIKE ?`
					if err := db.QueryRow(q, "%"+part+"%").Scan(&n); err != nil {
						t.Fatal(err)
					}
					searched++
					if n != 0 {
						t.Errorf("%s.%s holds %q", table, col, part)
					}
				}
			}
		}
	}
	if searched == 0 || !slices.Contains(tables, "apiary_members") || !slices.Contains(tables, "inspections") || !slices.Contains(tables, "actions") ||
		!slices.Contains(tables, "quick_checks") || !slices.Contains(tables, "batch_inspections") || !slices.Contains(tables, "user_feed_types") {
		t.Fatalf("nothing searched in %v", tables)
	}
}

func TestGoldenSharing(t *testing.T) {
	e := newEnv(t)
	ca, cb := e.signIn(anna), e.signIn(bernd)
	var a idJSON
	decodeBody(t, e.call(ca, "POST", "/api/apiaries", map[string]any{"name": "Garten am Bach", "location": "Chemnitz"}), &a)
	var h idJSON
	decodeBody(t, e.call(ca, "POST", "/api/hives", map[string]any{"name": "Volk 1", "apiaryId": a.ID}), &h)
	w := e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": bernd.sub, "role": "EDITOR"})
	mustStatus(t, w, http.StatusCreated)
	golden(t, "member-add", w)
	e.now = e.now.Add(time.Minute)
	mustStatus(t, e.call(ca, "POST", "/api/apiaries/"+a.ID+"/members", map[string]any{"userId": clara.sub, "role": "VIEWER"}), http.StatusCreated)
	w = e.call(ca, "GET", "/api/apiaries/"+a.ID+"/members", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "member-list", w)
	w = e.call(cb, "GET", "/api/apiaries", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "apiary-list-shared", w)
	w = e.call(ca, "GET", "/api/directory", nil)
	mustStatus(t, w, http.StatusOK)
	golden(t, "directory", w)
	// Bernd's action at Anna's apiary: only the link is his.
	mustStatus(t, e.call(cb, "POST", "/api/actions", map[string]any{"hiveId": h.ID, "date": "2026-10-25T16:00:00.000Z", "type": "FEEDING",
		"notes": "Notiz des Helfers", "details": map[string]any{"type": "FEEDING", "feedType": "FONDANT", "amount": 1, "unit": "kg"}}), http.StatusCreated)
	mustStatus(t, e.call(cb, "POST", "/api/quick-checks", map[string]any{"apiaryId": a.ID, "hiveId": h.ID, "date": "2026-10-25T16:30:00.000Z",
		"note": "Notiz des Helfers", "tags": []string{"defensive"}}), http.StatusCreated)
	w = e.vosCall("GET", "/vos/export?subject="+bernd.sub)
	mustStatus(t, w, http.StatusOK)
	golden(t, "vos-export-helper", w)
}

// TestVosSharing: export and erase with shares, and the records.
func TestVosSharing(t *testing.T) {
	s := newShared(t)
	type exportJSON struct {
		Apiaries []struct {
			ID      string           `json:"id"`
			Members []map[string]any `json:"members"`
		} `json:"apiaries"`
		Memberships []map[string]any `json:"memberships"`
	}
	export := func(u user) (exportJSON, string) {
		t.Helper()
		w := s.vosCall("GET", "/vos/export?subject="+u.sub)
		mustStatus(t, w, http.StatusOK)
		var ex exportJSON
		decodeBody(t, w, &ex)
		return ex, w.Body.String()
	}
	ex, body := export(anna)
	if len(ex.Apiaries) != 1 || len(ex.Apiaries[0].Members) != 2 || len(ex.Memberships) != 0 {
		t.Fatalf("export of the owner: %s", body)
	}
	for _, word := range []string{bernd.sub, clara.sub, bernd.name, s.berndM.ID} {
		if strings.Contains(body, word) {
			t.Errorf("export of the owner holds %q", word)
		}
	}
	for _, m := range ex.Apiaries[0].Members {
		if len(m) != 3 || m["role"] == nil || m["status"] != "ACTIVE" || m["joinedAt"] == nil {
			t.Errorf("member in the export: %v", m)
		}
	}
	ex, body = export(bernd)
	if len(ex.Apiaries) != 0 || len(ex.Memberships) != 1 || ex.Memberships[0]["apiaryId"] != s.a.ID || ex.Memberships[0]["role"] != "EDITOR" {
		t.Fatalf("export of the helper: %s", body)
	}
	if strings.Contains(body, anna.sub) {
		t.Errorf("export of the helper holds the owner")
	}

	// Erasing the helper removes his shares only.
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+bernd.sub), http.StatusOK)
	if ex, body = export(bernd); len(ex.Memberships) != 0 {
		t.Fatalf("helper after erase: %s", body)
	}
	if ex, body = export(anna); len(ex.Apiaries) != 1 || len(ex.Apiaries[0].Members) != 1 {
		t.Fatalf("owner after erasing the helper: %s", body)
	}
	// Erasing the owner removes the apiary with its shares.
	mustStatus(t, s.vosCall("POST", "/vos/erase?subject="+anna.sub), http.StatusOK)
	if ex, body = export(clara); len(ex.Memberships) != 0 {
		t.Fatalf("Clara after erasing the owner: %s", body)
	}
	if ex, _ = export(dieter); len(ex.Apiaries) != 1 {
		t.Fatalf("Dieter's apiary after erasing Anna: %+v", ex)
	}

	w := s.vosCall("GET", "/vos/records")
	var rec struct {
		Records []struct {
			ID         string            `json:"id"`
			Storage    string            `json:"storage"`
			Recipients map[string]string `json:"recipients"`
		} `json:"records"`
	}
	decodeBody(t, w, &rec)
	got := map[string]string{}
	for _, r := range rec.Records {
		got[r.ID] = r.Storage
		if (r.ID == "apiaries" || r.ID == "hives") && !strings.Contains(r.Recipients["de"], "Helfer") {
			t.Errorf("recipients of %s: %v", r.ID, r.Recipients)
		}
	}
	if got["apiary_members"] != "apiary_members" || got["directory"] != "memory" {
		t.Fatalf("records: %v", got)
	}
}
