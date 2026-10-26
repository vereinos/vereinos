package api

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/events"
	"codeberg.org/oerm/vereinos/modules/chat/internal/store"
)

type got struct {
	typ  string
	id   string
	data string
}

// listen opens the event stream of subject and collects events until the
// stream ends; the returned func waits for that.
func (e *env) listen(subject, lastID string) func() (int, []got) {
	e.t.Helper()
	var (
		wg     sync.WaitGroup
		status int
		evs    []got
	)
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/v1/events", nil)
	req.AddCookie(&http.Cookie{Name: "s", Value: subject})
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		resp, err := e.srv.Client().Do(req)
		if err != nil {
			e.t.Error(err)
			return
		}
		defer resp.Body.Close()
		status = resp.StatusCode
		sc := bufio.NewScanner(resp.Body)
		var cur got
		for sc.Scan() {
			k, v, _ := strings.Cut(sc.Text(), ": ")
			switch k {
			case "id":
				cur.id = v
			case "event":
				cur.typ = v
			case "data":
				cur.data = v
			case "":
				if cur.typ != "" {
					evs = append(evs, cur)
				}
				cur = got{}
			}
		}
	}()
	return func() (int, []got) { wg.Wait(); return status, evs }
}

func (e *env) waitStreams(n int) {
	e.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for e.hub.Streams() != n {
		if time.Now().After(deadline) {
			e.t.Fatalf("%d streams, want %d", e.hub.Streams(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

func types(evs []got) string {
	var t []string
	for _, ev := range evs {
		t = append(t, ev.typ)
	}
	return strings.Join(t, ",")
}

// TestEventsReachMembersOnly runs two members, a stranger and a member
// who is removed half-way.
func TestEventsReachMembersOnly(t *testing.T) {
	e := newEnv(t, events.Options{StreamDuration: 400 * time.Millisecond})
	e.account("a", "b", "c", "x")
	g := e.group("a", "b", "c")

	waits := map[string]func() (int, []got){}
	for _, s := range []string{"a", "b", "c", "x"} {
		waits[s] = e.listen(s, "")
	}
	e.waitStreams(4)
	first := e.post("a", g.ID, "hello")
	if r := e.call("a", "DELETE", fmt.Sprintf("/api/v1/conversations/%d/members/c", g.ID), nil); r.status != 204 {
		t.Fatalf("remove c: %d", r.status)
	}
	e.post("b", g.ID, "c is gone")
	e.call("b", "POST", fmt.Sprintf("/api/v1/conversations/%d/read", g.ID), map[string]int64{"message_id": first.ID})

	tests := []struct {
		subject string
		want    string
	}{
		{"a", "message.created,conversation.updated,message.created"},
		{"b", "message.created,conversation.updated,message.created,read"},
		{"c", "message.created,conversation.removed"},
		{"x", ""},
	}
	for _, tc := range tests {
		t.Run(tc.subject, func(t *testing.T) {
			status, evs := waits[tc.subject]()
			if status != 200 || types(evs) != tc.want {
				t.Fatalf("%d %q, want %q", status, types(evs), tc.want)
			}
			if len(evs) > 0 {
				var m store.Message
				if err := json.Unmarshal([]byte(evs[0].data), &m); err != nil || m.ID != first.ID || m.Body != "hello" || evs[0].id == "" {
					t.Fatalf("first event %+v", evs[0])
				}
			}
		})
	}

	// The removed member gets nothing more, also not on reconnect.
	_, evsA := waits["a"]()
	last := evsA[len(evsA)-1].id
	_, evsC := waits["c"]()
	lastC := evsC[len(evsC)-1].id
	e.post("a", g.ID, "after")
	wa, wc := e.listen("a", last), e.listen("c", lastC)
	_, ra := wa()
	_, rc := wc()
	if types(ra) != "message.created" || types(rc) != "" {
		t.Fatalf("reconnect: a %q, c %q", types(ra), types(rc))
	}
}

func TestNinthStream(t *testing.T) {
	e := newEnv(t, events.Options{StreamDuration: 2 * time.Second})
	e.account("a")
	var waits []func() (int, []got)
	for range 8 {
		waits = append(waits, e.listen("a", ""))
	}
	e.waitStreams(8)
	if status, _ := e.listen("a", "")(); status != http.StatusServiceUnavailable {
		t.Fatalf("9th stream: %d", status)
	}
	e.hub.Close()
	for _, w := range waits {
		if status, _ := w(); status != 200 {
			t.Fatalf("stream: %d", status)
		}
	}
}
