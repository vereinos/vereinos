package inbox

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/notify"
)

// Acceptance 4: committed, then the process stops before notify.Send;
// the next start sends the hint once and writes hint_sent.
func TestOutboxAfterRestart(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	doc := e.deliver(nil, pdf("Einladung"))
	d := e.deliveryOf(doc, member)
	if e.count(`SELECT count(*) FROM inbox_outbox WHERE delivery_id = ?`, d) != 1 || e.send.sent != 0 {
		t.Fatal("no outbox row after the commit")
	}
	e.restart()
	if n, err := e.s.SendHints(t.Context()); err != nil || n != 1 {
		t.Fatalf("SendHints = %d, %v", n, err)
	}
	if n, err := e.s.SendHints(t.Context()); err != nil || n != 0 {
		t.Fatalf("second round = %d, %v", n, err)
	}
	if e.events(d, EventHintSent) != 1 || e.count(`SELECT count(*) FROM inbox_outbox`) != 0 ||
		e.count(`SELECT count(*) FROM inbox_deliveries WHERE id = ? AND hint_at IS NOT NULL`, d) != 1 {
		t.Fatal("hint_sent not recorded once")
	}
	list, _, err := e.notify.List(t.Context(), account, "", 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("notifications = %+v, %v", list, err)
	}
	n := list[0]
	if n.Source != Source || n.Kind != NotifyKind || n.URL != PagePath+"/"+d || n.Text["de"] != "Einladung zur Mitgliederversammlung" {
		t.Fatalf("notification = %+v", n)
	}
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify: %+v", rep.Break)
	}
}

// Sent, but the process stopped before hint_sent: the repeat stores no
// second notification (same key) and records the hint.
func TestOutboxSentButNotRecorded(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	doc := e.deliver(nil, pdf("Einladung"))
	d := e.deliveryOf(doc, member)
	if err := e.notify.Send(t.Context(), notify.Notification{To: notify.Recipient{MemberID: member}, Source: Source, Kind: NotifyKind,
		Title: hintTitle, Key: d}); err != nil {
		t.Fatal(err)
	}
	if n, err := e.s.SendHints(t.Context()); err != nil || n != 1 {
		t.Fatalf("SendHints = %d, %v", n, err)
	}
	if c, _ := e.notify.UnreadCount(t.Context(), account); c != 1 {
		t.Fatalf("notifications = %d, want 1", c)
	}
	if e.events(d, EventHintSent) != 1 {
		t.Fatal("no hint_sent")
	}
}

func TestOutboxBackoff(t *testing.T) {
	e := newEnv(t)
	member, _ := e.person(true)
	d := e.deliveryOf(e.deliver(nil, pdf("x")), member)
	e.send.fail = errors.New("down")
	for range 2 {
		if n, err := e.s.SendHints(t.Context()); err != nil || n != 0 {
			t.Fatalf("SendHints = %d, %v", n, err)
		}
	}
	var attempts int
	var next string
	if err := e.st.DB().QueryRow(`SELECT attempts, next_at FROM inbox_outbox WHERE delivery_id = ?`, d).Scan(&attempts, &next); err != nil {
		t.Fatal(err)
	}
	// The second round came too early: only one attempt counted.
	if attempts != 1 || next != formatTime(e.now.Add(time.Minute)) {
		t.Fatalf("attempts %d, next %s", attempts, next)
	}
	e.send.fail = nil
	e.now = e.now.Add(time.Minute)
	if n, err := e.s.SendHints(t.Context()); err != nil || n != 1 {
		t.Fatalf("after the backoff = %d, %v", n, err)
	}
}

// A member whose account got locked before the hint: no hint, no
// hint_sent; the print list takes over.
func TestOutboxLockedAccount(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	d := e.deliveryOf(e.deliver(nil, pdf("x")), member)
	e.lock(account)
	if n, err := e.s.SendHints(t.Context()); err != nil || n != 0 {
		t.Fatalf("SendHints = %d, %v", n, err)
	}
	if e.send.sent != 0 || e.events(d, EventHintSent) != 0 || e.count(`SELECT count(*) FROM inbox_outbox`) != 0 {
		t.Fatal("hint for a locked account")
	}
}

// The source of the hints cannot be muted: the settings offer modules only.
func TestHintNotMutable(t *testing.T) {
	e := newEnv(t)
	_, account := e.person(true)
	_, err := e.notify.SetSettings(t.Context(), account, []notify.SourceSetting{{Source: Source, Muted: true}})
	if verr := (*notify.ValidationError)(nil); !errors.As(err, &verr) {
		t.Fatalf("muting core.inbox: %v", err)
	}
}

// Acceptance 5: the own download, its headers, opened once; the board
// does not count.
func TestMemberDownload(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	content := pdf("Einladung")
	doc := e.deliver(map[string]any{"filename": "Einladung \"MV\" 2027 – Saal.pdf"}, content)
	d := e.deliveryOf(doc, member)

	r := e.get(Prefix+"/"+d+"/file", account)
	if r.status != http.StatusOK || string(r.raw) != string(content) {
		t.Fatalf("download: %d", r.status)
	}
	for k, v := range map[string]string{
		"Content-Type":            "application/pdf",
		"Content-Disposition":     `attachment; filename="Einladung _MV_ 2027 _ Saal.pdf"; filename*=UTF-8''Einladung%20_MV_%202027%20%E2%80%93%20Saal.pdf`,
		"X-Content-Type-Options":  "nosniff",
		"Content-Security-Policy": "sandbox; default-src 'none'",
		"Cache-Control":           "no-store",
	} {
		if got := r.header.Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if e.events(d, EventOpened) != 1 {
		t.Fatal("no opened event")
	}
	var opened string
	_ = e.st.DB().QueryRow(`SELECT opened_at FROM inbox_deliveries WHERE id = ?`, d).Scan(&opened)
	e.now = e.now.Add(time.Hour)
	if r := e.get(Prefix+"/"+d+"/file", account); r.status != http.StatusOK {
		t.Fatalf("second download: %d", r.status)
	}
	r = e.get(AdminPrefix+"/documents/"+doc+"/file", e.account(""), string(Manage))
	if r.status != http.StatusOK || string(r.raw) != string(content) || r.header.Get("Content-Security-Policy") != "sandbox; default-src 'none'" {
		t.Fatalf("board download: %d %v", r.status, r.header)
	}
	var again string
	_ = e.st.DB().QueryRow(`SELECT opened_at FROM inbox_deliveries WHERE id = ?`, d).Scan(&again)
	if e.events(d, EventOpened) != 1 || again != opened {
		t.Fatalf("opened changed: %d events, %s → %s", e.events(d, EventOpened), opened, again)
	}
	recs, err := e.log.List(t.Context(), audit.Filter{Action: ActionDocumentRead})
	if err != nil || len(recs) != 1 || recs[0].Target.ID != doc {
		t.Fatalf("audit = %+v, %v", recs, err)
	}
	if n, _ := e.s.UnopenedCount(t.Context(), account); n != 0 {
		t.Fatalf("unopened after the download = %d", n)
	}
	if rep := e.verify(); rep.Break != nil {
		t.Fatalf("verify: %+v", rep.Break)
	}
}

// failWriter stops after limit bytes, as a client that went away.
type failWriter struct {
	*httptest.ResponseRecorder
	limit int
}

func (f *failWriter) Write(p []byte) (int, error) {
	if f.Body.Len()+len(p) > f.limit {
		return 0, errors.New("broken pipe")
	}
	return f.ResponseRecorder.Write(p)
}

func TestIncompleteDownloadNotOpened(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	d := e.deliveryOf(e.deliver(nil, pdf(strings.Repeat("x", 1000))), member)
	req := httptest.NewRequest("GET", Prefix+"/"+d+"/file", nil)
	req.Header.Set("X-Test-Account", account)
	w := &failWriter{ResponseRecorder: httptest.NewRecorder(), limit: 10}
	e.handler().ServeHTTP(w, req)
	if e.events(d, EventOpened) != 0 {
		t.Fatal("an incomplete download counted as opened")
	}
	// A HEAD sends no body, whatever the recorder keeps.
	if r := e.call("HEAD", Prefix+"/"+d+"/file", account, nil); r.status != http.StatusOK || e.events(d, EventOpened) != 0 {
		t.Fatalf("HEAD: %d, opened %d", r.status, e.events(d, EventOpened))
	}
}

// A changed file goes out to nobody: 500 and a log line without names.
func TestDownloadChangedFile(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	doc := e.deliver(nil, pdf("Einladung"))
	d := e.deliveryOf(doc, member)
	tamper(t, e)
	if r := e.get(Prefix+"/"+d+"/file", account); r.status != http.StatusInternalServerError {
		t.Fatalf("changed file: %d", r.status)
	}
	if !strings.Contains(e.logs.String(), "does not match its hash") || strings.Contains(e.logs.String(), member) {
		t.Fatalf("logs: %s", e.logs.String())
	}
	if e.events(d, EventOpened) != 0 {
		t.Fatal("opened without a file")
	}
}

// Acceptance 6: another account gets 404, as for an unknown ID.
func TestForeignDocument(t *testing.T) {
	e := newEnv(t)
	member, _ := e.person(true)
	_, stranger := e.person(true)
	d := e.deliveryOf(e.deliver(nil, pdf("x")), member)
	unknown := "00000000-0000-4000-8000-999999999999"
	for _, path := range []string{"/file", "/protocol"} {
		foreign := e.get(Prefix+"/"+d+path, stranger)
		missing := e.get(Prefix+"/"+unknown+path, stranger)
		if foreign.status != http.StatusNotFound || string(foreign.raw) != string(missing.raw) {
			t.Fatalf("%s: %d %s vs %s", path, foreign.status, foreign.raw, missing.raw)
		}
	}
	// Without member, and without session.
	if r := e.get(Prefix+"/"+d+"/file", e.account("")); r.status != http.StatusNotFound {
		t.Fatalf("account without member: %d", r.status)
	}
	if r := e.get(Prefix, ""); r.status != http.StatusUnauthorized {
		t.Fatalf("no session: %d", r.status)
	}
	if r := e.get(Prefix, stranger); r.status != http.StatusOK || len(r.body["items"].([]any)) != 1 {
		t.Fatalf("own list: %s", r.raw)
	}
}

func TestMemberListAndProtocol(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	doc := e.deliver(nil, pdf("x"))
	d := e.deliveryOf(doc, member)
	if _, err := e.s.SendHints(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := e.get(Prefix, account)
	items, _ := r.body["items"].([]any)
	if r.status != http.StatusOK || len(items) != 1 || r.body["unopened"] != float64(1) {
		t.Fatalf("list: %s", r.raw)
	}
	it := items[0].(map[string]any)
	if it["id"] != d || it["way"] != WayDigital || it["filename"] != "Einladung MV 2027.pdf" || it["hintAt"] == nil || it["openedAt"] != nil {
		t.Fatalf("item: %v", it)
	}
	if _, ok := it["memberId"]; ok {
		t.Fatal("member ID in the list")
	}
	r = e.get(Prefix+"/"+d+"/protocol", account)
	evs, _ := r.body["events"].([]any)
	if r.status != http.StatusOK || len(evs) != 2 || evs[0].(map[string]any)["event"] != EventDelivered || evs[1].(map[string]any)["event"] != EventHintSent {
		t.Fatalf("protocol: %s", r.raw)
	}
}

func TestConsentAPI(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(false)
	r := e.get(ConsentPath, account)
	if r.status != http.StatusOK || r.body["member"] != true || r.body["given"] != false || r.str("prompt") != PromptOpen {
		t.Fatalf("GET: %s", r.raw)
	}
	r = e.call("PUT", ConsentPath, account, map[string]any{"prompt": "later"})
	if r.status != http.StatusOK || r.str("prompt") != PromptLater {
		t.Fatalf("later: %s", r.raw)
	}
	items := consentItems(t, e, account)
	if len(items) != 1 || items[0].URL != PagePath {
		t.Fatalf("desk reminder = %+v", items)
	}
	r = e.call("PUT", ConsentPath, account, map[string]any{"given": true})
	if r.status != http.StatusOK || r.body["given"] != true || r.str("by") != RecordedSelf || r.body["since"] == nil {
		t.Fatalf("give: %s", r.raw)
	}
	if len(consentItems(t, e, account)) != 0 {
		t.Fatal("reminder after the consent")
	}
	// Giving it twice keeps the first; withdrawing writes the event.
	e.call("PUT", ConsentPath, account, map[string]any{"given": true})
	r = e.call("PUT", ConsentPath, account, map[string]any{"given": false})
	if r.status != http.StatusOK || r.body["given"] != false {
		t.Fatalf("withdraw: %s", r.raw)
	}
	if e.count(`SELECT count(*) FROM inbox_events WHERE member_id = ? AND event = 'consent_given'`, member) != 1 ||
		e.count(`SELECT count(*) FROM inbox_events WHERE member_id = ? AND event = 'consent_withdrawn'`, member) != 1 {
		t.Fatal("consent events")
	}
	r = e.call("PUT", ConsentPath, account, map[string]any{"prompt": "dismissed"})
	if r.str("prompt") != PromptDismissed || len(consentItems(t, e, account)) != 0 {
		t.Fatalf("dismissed: %s", r.raw)
	}
	for _, body := range []any{map[string]any{}, map[string]any{"given": true, "prompt": "later"}, map[string]any{"prompt": "x"}} {
		if r := e.call("PUT", ConsentPath, account, body); r.status != http.StatusBadRequest {
			t.Fatalf("PUT %v: %d", body, r.status)
		}
	}
	// No member: nothing to agree to.
	nobody := e.account("")
	if r := e.get(ConsentPath, nobody); r.body["member"] != false {
		t.Fatalf("no member: %s", r.raw)
	}
	if r := e.call("PUT", ConsentPath, nobody, map[string]any{"given": true}); r.status != http.StatusConflict || r.str("error") != "no_member" {
		t.Fatalf("give without member: %d %s", r.status, r.raw)
	}
}

func consentItems(t *testing.T, e *env, account string) []desk.Item {
	t.Helper()
	items, err := e.s.ConsentSource().Items(t.Context(), desk.Request{AccountID: account, Now: e.now})
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// Acceptance 10 (core part): desk and counter show the unopened ones.
func TestDeskAndCounter(t *testing.T) {
	e := newEnv(t)
	member, account := e.person(true)
	first := e.deliveryOf(e.deliver(map[string]any{"key": "a"}, pdf("a")), member)
	e.now = e.now.Add(time.Minute)
	second := e.deliveryOf(e.deliver(map[string]any{"key": "b", "title": map[string]any{"de": "Beitragsbescheid"}}, pdf("b")), member)
	items, err := e.s.DeskSource().Items(t.Context(), desk.Request{AccountID: account, Now: e.now})
	if err != nil || len(items) != 2 || items[0].ID != second || items[1].ID != first || items[0].URL != PagePath+"/"+second ||
		items[0].Title.ByLang["de"] != "Beitragsbescheid" || items[0].At == nil {
		t.Fatalf("desk = %+v, %v", items, err)
	}
	if n, _ := e.s.UnopenedCount(t.Context(), account); n != 2 {
		t.Fatalf("count = %d", n)
	}
	e.get(Prefix+"/"+first+"/file", account)
	if n, _ := e.s.UnopenedCount(t.Context(), account); n != 1 {
		t.Fatalf("count after opening = %d", n)
	}
	if n, _ := e.s.UnopenedCount(context.Background(), e.account("")); n != 0 {
		t.Fatal("count without member")
	}
}

func TestCleanFilename(t *testing.T) {
	for in, want := range map[string]string{
		"Einladung.pdf":        "Einladung.pdf",
		"Bescheid":             "Bescheid.pdf",
		"..versteckt.PDF":      "versteckt.PDF",
		"a\"b;c.pdf":           "a_b_c.pdf",
		"Übersicht (1).pdf":    "Übersicht (1).pdf",
		"...":                  "dokument.pdf",
		"x‮gnp.pdf":            "x_gnp.pdf",
		"Mitglied<script>.pdf": "Mitglied_script_.pdf",
	} {
		if got := cleanFilename(in); got != want {
			t.Errorf("cleanFilename(%q) = %q, want %q", in, got, want)
		}
	}
}
