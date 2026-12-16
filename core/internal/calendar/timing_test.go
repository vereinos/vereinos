package calendar

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
)

// countingClients counts the computed subjects.
type countingClients struct {
	fakeClients
	n int
}

func (c *countingClients) Subject(clientID, accountID string) string {
	c.n++
	return c.fakeClients.Subject(clientID, accountID)
}

// The subject is computed for every active account, even if the first one
// is the hit.
func TestModuleSubjectComparesAll(t *testing.T) {
	e := newEnv(t)
	first := e.account()
	for range 4 {
		e.account()
	}
	e.lock(e.account())
	c := &countingClients{fakeClients: fakeClients{e}}
	h, err := NewModuleHandler(e.s, c)
	if err != nil {
		t.Fatal(err)
	}
	h.floor = pacetest.None()
	body := eventBody(map[string]any{"to": map[string]any{"subject": subject("imkerei", first)}})
	if r := serve(t, h, "PUT", EventsPath+"/k-1", "", body, imkerAuth); r.status != http.StatusOK {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if n := e.count(`SELECT count(*) FROM calendar_events WHERE account_id = ?`, first); n != 1 {
		t.Fatalf("events of the hit = %d, want 1", n)
	}
	if c.n != 5 {
		t.Fatalf("subjects computed: %d, want 5 (all active accounts)", c.n)
	}
}

// A hit (Put) and a miss (Withdraw) both wait for the write lock, so a busy
// database does not tell them apart.
func TestModuleMissWaitsForWriteLock(t *testing.T) {
	e := newEnv(t)
	hit := e.account()
	locked := e.account()
	e.lock(locked)
	h := e.moduleHandler()
	for i, tc := range []struct {
		name    string
		subject string
	}{
		{"hit", subject("imkerei", hit)},
		{"unknown subject", strings.Repeat("A", 43)},
		{"locked account", subject("imkerei", locked)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(eventBody(map[string]any{"to": map[string]any{"subject": tc.subject}}))
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("PUT", fmt.Sprintf("%s/k-%d", EventsPath, i), bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			imkerAuth(req)
			pacetest.CheckWaitsForWriteLock(t, e.st.DB(), h, req, http.StatusOK)
		})
	}
}

// A body over the limit closes the connection, also behind the floor.
func TestModuleTooLargeCloses(t *testing.T) {
	e := newEnv(t)
	pacetest.CheckTooLargeCloses(t, e.moduleHandler(), "PUT", EventsPath+"/k-1", maxBody, imkerAuth)
}
