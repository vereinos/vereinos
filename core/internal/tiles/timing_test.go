package tiles

import (
	"bytes"
	"encoding/json"
	"maps"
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
	first := e.beekeeper()
	for range 4 {
		e.account()
	}
	e.lock(e.beekeeper())
	c := &countingClients{fakeClients: fakeClients{e}}
	e.s.clients = c
	if r := e.post(countBody(first, nil), auth); r.status != http.StatusAccepted || e.rows(first) != 1 {
		t.Fatalf("%d %s, rows %d", r.status, r.raw, e.rows(first))
	}
	if c.n != 5 {
		t.Fatalf("subjects computed: %d, want 5 (all active accounts)", c.n)
	}
}

// A miss (unknown subject, locked account, no right) waits for the write
// lock like a hit, for storing and for removing a tile: while another
// connection holds the lock, no call answers.
func TestModuleMissWaitsForWriteLock(t *testing.T) {
	e := newEnv(t)
	seeing := e.beekeeper()
	blind := e.account()
	locked := e.beekeeper()
	e.lock(locked)
	unknown := map[string]any{"to": map[string]any{"subject": strings.Repeat("A", 43)}}
	removal := map[string]any{"tile": json.RawMessage("null")}
	both := maps.Clone(unknown)
	maps.Copy(both, removal)
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"hit", countBody(seeing, nil)},
		{"unknown subject", countBody(seeing, unknown)},
		{"locked account", countBody(locked, nil)},
		{"no module right", countBody(blind, nil)},
		{"remove hit", countBody(seeing, removal)},
		{"remove unknown subject", countBody(seeing, both)},
		{"remove locked account", countBody(locked, removal)},
		{"remove no module right", countBody(blind, removal)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.body)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", ModulePath, bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			auth(req)
			pacetest.CheckWaitsForWriteLock(t, e.st.DB(), e.s.ModuleHandler(), req, http.StatusAccepted)
		})
	}
	if e.rows(seeing) != 0 || e.rows("") != 0 {
		t.Fatalf("rows %d of %d, want none after the removal", e.rows(seeing), e.rows(""))
	}
}

// A body over the limit closes the connection, also behind the floor.
func TestModuleTooLargeCloses(t *testing.T) {
	e := newEnv(t)
	pacetest.CheckTooLargeCloses(t, e.s.ModuleHandler(), "POST", ModulePath, maxBody, auth)
}
