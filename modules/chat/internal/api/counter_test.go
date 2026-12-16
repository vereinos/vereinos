package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/counter"
	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/fakecore"
)

// counterEnv is an API that reports the sums to a fake core; only flush
// sends.
type counterEnv struct {
	*env
	core *fakecore.Core
	rep  *counter.Reporter
}

func newCounterEnv(t *testing.T) *counterEnv {
	t.Helper()
	e := &counterEnv{env: newEnv(t, events.Options{}), core: fakecore.New(t, "https://verein.example", "chat", coreSecret)}
	e.rep = counter.New(counter.Options{
		CoreURL: e.core.URL(), ClientID: "chat", ClientSecret: coreSecret, Store: e.st,
		Client: e.core.Server.Client(), Now: e.peek, Interval: time.Hour,
	})
	t.Cleanup(e.rep.Close)
	opts := e.opts
	opts.Counter = e.rep
	e.restart(opts)
	return e
}

// flush runs one tick and returns the reported numbers by subject, nil
// without a call.
func (e *counterEnv) flush() map[string]int {
	e.t.Helper()
	before := len(e.core.Counters())
	e.rep.Flush(context.Background())
	calls := e.core.Counters()[before:]
	if len(calls) == 0 {
		return nil
	}
	out := map[string]int{}
	for _, c := range calls {
		if c.Status != 202 {
			e.t.Fatalf("report answered %d", c.Status)
		}
		for _, n := range c.Counts {
			out[n.Subject] = n.Unread
		}
	}
	return out
}

func (e *counterEnv) want(got map[string]int, want map[string]int) {
	e.t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		e.t.Fatalf("reported %v, want %v", got, want)
	}
}

// Every change of someone's sum marks them: a new message everyone but
// the author, deleting everyone, reading and muting oneself, adding or
// removing the person concerned, a deleted conversation everyone who was
// in it.
func TestCounterTouches(t *testing.T) {
	e := newCounterEnv(t)
	e.account("ada", "bob", "cem")
	e.flush() // the full run: all zeros
	e.want(e.flush(), nil)

	g := e.postJSON("ada", "/api/v1/conversations/groups", map[string]any{"name": "Kasse", "members": []string{"bob"}}, http.StatusCreated)
	gid := int64(g["id"].(float64))
	e.want(e.flush(), nil) // no messages yet
	m1 := e.postJSON("ada", fmt.Sprintf("/api/v1/conversations/%d/messages", gid), map[string]any{"body": "eins"}, http.StatusCreated)
	e.postJSON("ada", fmt.Sprintf("/api/v1/conversations/%d/messages", gid), map[string]any{"body": "zwei"}, http.StatusCreated)
	e.want(e.flush(), map[string]int{"bob": 2})

	// Reading: oneself.
	e.postJSON("bob", fmt.Sprintf("/api/v1/conversations/%d/read", gid), map[string]any{"message_id": int64(m1["id"].(float64))}, http.StatusOK)
	e.want(e.flush(), map[string]int{"bob": 1})
	// Muting: oneself, the sum drops to 0; unmuting brings it back.
	e.putJSON("bob", fmt.Sprintf("/api/v1/conversations/%d/mute", gid), map[string]any{"muted": true}, http.StatusOK)
	e.want(e.flush(), map[string]int{"bob": 0})
	e.putJSON("bob", fmt.Sprintf("/api/v1/conversations/%d/mute", gid), map[string]any{"muted": false}, http.StatusOK)
	e.want(e.flush(), map[string]int{"bob": 1})
	// Adding cem: cem sees the two messages.
	e.postJSON("ada", fmt.Sprintf("/api/v1/conversations/%d/members", gid), map[string]any{"subject": "cem"}, http.StatusOK)
	e.want(e.flush(), map[string]int{"cem": 2})
	// Deleting the second message: everyone.
	m2 := e.postJSON("bob", fmt.Sprintf("/api/v1/conversations/%d/messages", gid), map[string]any{"body": "drei"}, http.StatusCreated)
	e.want(e.flush(), map[string]int{"ada": 1, "cem": 3})
	e.do("DELETE", fmt.Sprintf("/api/v1/messages/%d", int64(m2["id"].(float64))), nil, "bob", http.StatusOK)
	e.want(e.flush(), map[string]int{"ada": 0, "cem": 2})
	// Removing cem: cem's sum goes to 0.
	e.do("DELETE", fmt.Sprintf("/api/v1/conversations/%d/members/cem", gid), nil, "ada", http.StatusNoContent)
	e.want(e.flush(), map[string]int{"cem": 0})
	// Everyone leaves: the conversation goes, bob's sum with it.
	e.do("DELETE", fmt.Sprintf("/api/v1/conversations/%d/members/ada", gid), nil, "ada", http.StatusNoContent)
	e.do("DELETE", fmt.Sprintf("/api/v1/conversations/%d/members/bob", gid), nil, "bob", http.StatusNoContent)
	e.want(e.flush(), map[string]int{"bob": 0})
}

// Acceptance 9: POST …/messages never waits for the core, even when it
// does not answer.
func TestCounterNeverBlocks(t *testing.T) {
	e := newCounterEnv(t)
	e.account("ada", "bob")
	d := e.postJSON("ada", "/api/v1/conversations/direct", map[string]any{"subject": "bob"}, http.StatusCreated)
	did := int64(d["id"].(float64))
	// A core that never answers: the report hangs until its time limit.
	// (The body is read, so the server notices the client giving up.)
	stuck := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	t.Cleanup(stuck.Close)
	rep := counter.New(counter.Options{CoreURL: stuck.URL, ClientID: "chat", ClientSecret: coreSecret, Store: e.st, Client: stuck.Client(), Now: e.peek, Interval: 20 * time.Millisecond})
	t.Cleanup(rep.Close)
	opts := e.opts
	opts.Counter = rep
	e.restart(opts)
	time.Sleep(50 * time.Millisecond) // the loop is inside a hanging call now
	for i := range 5 {
		start := time.Now()
		e.postJSON("ada", fmt.Sprintf("/api/v1/conversations/%d/messages", did), map[string]any{"body": fmt.Sprint("n", i)}, http.StatusCreated)
		if d := time.Since(start); d > time.Second {
			t.Fatalf("message %d took %v", i, d)
		}
	}
	// Nothing of it in the error answers or logs is tested elsewhere; the
	// hanging call must not keep the test from closing.
	start := time.Now()
	rep.Close()
	if d := time.Since(start); d > 2*counter.CallTimeout {
		t.Fatalf("close took %v", d)
	}
}

// postJSON sends a JSON body as subject and returns the decoded answer.
func (e *counterEnv) postJSON(subject, path string, body any, status int) map[string]any {
	e.t.Helper()
	return e.do("POST", path, body, subject, status)
}

func (e *counterEnv) putJSON(subject, path string, body any, status int) map[string]any {
	e.t.Helper()
	return e.do("PUT", path, body, subject, status)
}

func (e *counterEnv) do(method, path string, body any, subject string, status int) map[string]any {
	e.t.Helper()
	r := e.env.call(subject, method, path, body)
	if r.status != status {
		e.t.Fatalf("%s %s: %d %s", method, path, r.status, r.body)
	}
	var out map[string]any
	if strings.HasPrefix(strings.TrimSpace(string(r.body)), "{") {
		r.decode(e.t, &out)
	}
	return out
}
