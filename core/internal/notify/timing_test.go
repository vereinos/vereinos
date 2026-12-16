package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
)

// A hit and every miss (unknown subject, locked account, no right) wait
// for the write lock, so a busy database does not tell them apart.
func TestModuleMissWaitsForWriteLock(t *testing.T) {
	e := newEnv(t)
	seeing, _ := e.account(false)
	e.rights[seeing] = []access.Right{"imkerei.staende.lesen"}
	blind, _ := e.account(false)
	locked, _ := e.account(false)
	e.rights[locked] = []access.Right{"imkerei.staende.lesen"}
	e.lock(locked)
	h := e.moduleHandler()
	auth := basic("imkerei", "secret-imkerei")
	for i, tc := range []struct {
		name    string
		subject string
	}{
		{"hit", subject("imkerei", seeing)},
		{"unknown subject", strings.Repeat("A", 43)},
		{"locked account", subject("imkerei", locked)},
		{"no module right", subject("imkerei", blind)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := moduleBody(map[string]any{"to": map[string]any{"subject": tc.subject}, "key": fmt.Sprintf("k-%d", i)})
			data, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", ModulePath, bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			auth(req)
			pacetest.CheckWaitsForWriteLock(t, e.st.DB(), h, req, http.StatusAccepted)
		})
	}
}

// A body over the limit closes the connection, also behind the floor.
func TestModuleTooLargeCloses(t *testing.T) {
	e := newEnv(t)
	pacetest.CheckTooLargeCloses(t, e.moduleHandler(), "POST", ModulePath, maxBody, basic("imkerei", "secret-imkerei"))
}
