package modcall

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"vereinos.org/vereinos/sdk/vosconform"
)

const (
	secretCell    = "Geheime Zelle"
	secretSubject = "subject-of-anna"
	secretMessage = "Nachricht des Moduls"
	importState   = "c3RhdGUtMDEyMzQ1Njc4OQ"
)

func importCall(up string, save bool) ImportCall {
	cell := secretCell
	call := ImportCall{Module: vecModule, Upstream: up, Subject: secretSubject, Request: vosconform.ImportRequest{
		Kind: "hives", Rights: []string{"imkerei.pflegen"}, Columns: []string{"name", "since"},
		Rows: []vosconform.ImportRow{{Row: 2, Cells: []*string{&cell, nil}}, {Row: 3, Cells: []*string{&cell, nil}}},
	}}
	if save {
		call.Request.State = importState
	}
	return call
}

func saveAnswer(status string, created, existing int) string {
	return fmt.Sprintf(`{"contract":"vos-import-save.v1","module":"imkerei","kind":"hives","status":%q,"created":%d,"existing":%d}`, status, created, existing)
}

// importServer checks every call like a module and hands it to h. It
// counts the requests.
func importServer(t *testing.T, s *signer, h func(w http.ResponseWriter, r *http.Request, body []byte)) (string, *atomic.Int32) {
	t.Helper()
	keys, err := ParseJWKS(jwksJSON(t, s.key))
	if err != nil {
		t.Fatal(err)
	}
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		c, err := Verify(r, keys, vecIssuer, vecModule, time.Now())
		if err != nil || c.BodySHA256 == "" {
			Reject(w)
			return
		}
		body, _ := io.ReadAll(r.Body)
		h(w, r, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &n
}

func noSecret(t *testing.T, what, text string) {
	t.Helper()
	for _, s := range []string{secretCell, secretSubject, secretMessage, importState, "Bearer"} {
		if strings.Contains(text, s) {
			t.Errorf("%s holds %q: %s", what, s, text)
		}
	}
}

func TestImportSave(t *testing.T) {
	s := &signer{key: newTestKey(t, "k1")}
	var logs bytes.Buffer
	// ResponseHeaderTimeout stands for the 15 s of other calls: an answer
	// whose headers come later still counts.
	c := New(s, Options{
		ResponseHeaderTimeout: 20 * time.Millisecond, TotalTimeout: 20 * time.Millisecond, ImportTimeout: 700 * time.Millisecond,
		Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	reply := func(status int, body string) func(http.ResponseWriter, *http.Request, []byte) {
		return func(w http.ResponseWriter, _ *http.Request, _ []byte) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		}
	}
	abort := func(http.ResponseWriter, *http.Request, []byte) { panic(http.ErrAbortHandler) }
	hang := func(_ http.ResponseWriter, r *http.Request, _ []byte) { <-r.Context().Done() }
	for _, tc := range []struct {
		name   string
		h      func(http.ResponseWriter, *http.Request, []byte)
		cancel time.Duration
		// want.Err, if set, is what the error must be.
		want ImportSaveResult
	}{
		{"saved", reply(200, saveAnswer("saved", 1, 1)), 0, ImportSaveResult{Outcome: ImportSaved, Created: 1, Existing: 1}},
		{"saved, headers after the limit of other calls", func(w http.ResponseWriter, r *http.Request, b []byte) {
			time.Sleep(150 * time.Millisecond)
			reply(200, saveAnswer("saved", 2, 0))(w, r, b)
		}, 0, ImportSaveResult{Outcome: ImportSaved, Created: 2}},
		{"changed", reply(200, saveAnswer("changed", 0, 0)), 0, ImportSaveResult{Outcome: ImportChanged}},
		{"timeout before the headers", hang, 0, ImportSaveResult{Outcome: ImportUnclear, Err: context.DeadlineExceeded}},
		{"timeout in the body", func(w http.ResponseWriter, r *http.Request, b []byte) {
			_, _ = io.WriteString(w, "{")
			w.(http.Flusher).Flush()
			hang(w, r, b)
		}, 0, ImportSaveResult{Outcome: ImportUnclear, Err: context.DeadlineExceeded}},
		{"cancelled by the caller", hang, 100 * time.Millisecond, ImportSaveResult{Outcome: ImportUnclear, Err: context.Canceled}},
		{"connection closed", abort, 0, ImportSaveResult{Outcome: ImportUnclear, Err: ErrConnectionLost}},
		{"400", reply(400, `{"error":"invalid"}`), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"401", reply(401, RejectBody), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"403", reply(403, `{"error":"forbidden"}`), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"500", reply(500, secretMessage), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"201 with a valid answer", reply(201, saveAnswer("saved", 2, 0)), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"redirect", func(w http.ResponseWriter, r *http.Request, _ []byte) {
			http.Redirect(w, r, "/vos/elsewhere", http.StatusTemporaryRedirect)
		}, 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"not JSON", reply(200, secretMessage), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"wrong sum", reply(200, saveAnswer("saved", 1, 0)), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"changed with rows", reply(200, saveAnswer("changed", 1, 1)), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"other module", reply(200, strings.Replace(saveAnswer("saved", 2, 0), "imkerei", "chat", 1)), 0, ImportSaveResult{Outcome: ImportUnclear}},
		{"answer too large", reply(200, saveAnswer("saved", 2, 0)+strings.Repeat(" ", vosconform.MaxImportSaveAnswer)), 0, ImportSaveResult{Outcome: ImportUnclear}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs.Reset()
			up, requests := importServer(t, s, tc.h)
			ctx := t.Context()
			if tc.cancel > 0 {
				var stop context.CancelFunc
				ctx, stop = context.WithCancel(ctx)
				defer stop()
				time.AfterFunc(tc.cancel, stop)
			}
			got := c.ImportSave(ctx, importCall(up, true))
			if got.Outcome != tc.want.Outcome || got.Created != tc.want.Created || got.Existing != tc.want.Existing {
				t.Fatalf("%+v, want %+v", got, tc.want)
			}
			if (got.Err != nil) != (got.Outcome == ImportUnclear) {
				t.Fatalf("%s with error %v", got.Outcome, got.Err)
			}
			if tc.want.Err != nil && !errors.Is(got.Err, tc.want.Err) {
				t.Fatalf("error %v, want %v", got.Err, tc.want.Err)
			}
			if got.Err != nil {
				noSecret(t, "error", got.Err.Error())
			}
			noSecret(t, "log", logs.String())
			if n := requests.Load(); n != 1 {
				t.Fatalf("the module saw %d requests, want 1", n)
			}
		})
	}
}

// A broken module that sends back the rows it got instead of HTTP: net/http
// quotes what it cannot parse, the error and the log must not.
func TestImportNotHTTP(t *testing.T) {
	s := &signer{key: newTestKey(t, "k1")}
	var logs bytes.Buffer
	c := New(s, Options{ImportTimeout: 5 * time.Second, Logger: slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))})
	for name, tc := range map[string]struct {
		before string
		want   error
	}{
		"no HTTP":            {"", ErrInvalidAnswer},
		"rows as status":     {"HTTP/1.1 ", ErrInvalidAnswer},
		"rows as header":     {"HTTP/1.1 200 OK\r\n", ErrInvalidAnswer},
		"rows as length":     {"HTTP/1.1 200 OK\r\nContent-Length: ", ErrInvalidAnswer},
		"rows as chunk size": {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n", ErrInvalidAnswer},
		"answer cut off":     {"HTTP/1.1 200 OK\r\nContent-Length: 9999\r\n\r\n", ErrConnectionLost},
	} {
		t.Run(name, func(t *testing.T) {
			logs.Reset()
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			go func() {
				for {
					conn, err := l.Accept()
					if err != nil {
						return
					}
					if r, err := http.ReadRequest(bufio.NewReader(conn)); err == nil {
						_, _ = io.Copy(io.Discard, r.Body)
						_, _ = io.WriteString(conn, tc.before+secretCell+" "+secretSubject+"\r\n\r\n")
					}
					conn.Close()
				}
			}()
			up := "http://" + l.Addr().String()
			_, checkErr := c.ImportCheck(t.Context(), importCall(up, false))
			save := c.ImportSave(t.Context(), importCall(up, true))
			if save.Outcome != ImportUnclear {
				t.Errorf("save: %s", save.Outcome)
			}
			for step, err := range map[string]error{"check": checkErr, "save": save.Err} {
				if !errors.Is(err, tc.want) {
					t.Errorf("%s: error %v, want %v", step, err, tc.want)
					continue
				}
				noSecret(t, step, err.Error())
			}
			noSecret(t, "log", logs.String())
		})
	}
}

func TestImportSaveNotSent(t *testing.T) {
	s := &signer{key: newTestKey(t, "k1")}
	c := New(s, Options{})
	up, requests := importServer(t, s, func(w http.ResponseWriter, _ *http.Request, _ []byte) {})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closed := "http://" + l.Addr().String()
	l.Close()
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	noState := importCall(up, true)
	noState.Request.State = ""
	long := strings.Repeat("x", 1000)
	large := importCall(up, true)
	large.Request.Rows = nil
	for i := range vosconform.MaxImportRows {
		large.Request.Rows = append(large.Request.Rows, vosconform.ImportRow{Row: i + 1, Cells: []*string{&long, nil}})
	}
	for name, tc := range map[string]struct {
		ctx  context.Context
		call ImportCall
		want error
	}{
		"nobody listens":            {t.Context(), importCall(closed, true), ErrNoConnection},
		"no socket":                 {t.Context(), importCall("unix:"+filepath.Join(t.TempDir(), "m.sock"), true), ErrNoConnection},
		"cancelled before the call": {gone, importCall(up, true), context.Canceled},
		"no state":                  {t.Context(), noState, nil},
		"more than 4 MiB":           {t.Context(), large, nil},
	} {
		got := c.ImportSave(tc.ctx, tc.call)
		if got.Outcome != ImportNotSent || got.Err == nil {
			t.Errorf("%s: %+v", name, got)
			continue
		}
		if tc.want != nil && !errors.Is(got.Err, tc.want) {
			t.Errorf("%s: error %v, want %v", name, got.Err, tc.want)
		}
		noSecret(t, name, got.Err.Error())
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("the module saw %d requests", n)
	}
}

func TestImportCheck(t *testing.T) {
	s := &signer{key: newTestKey(t, "k1")}
	c := New(s, Options{ResponseHeaderTimeout: 20 * time.Millisecond, ImportTimeout: 5 * time.Second})
	answer := func(new int, failed int, errs, state string) string {
		return fmt.Sprintf(`{"contract":"vos-import-check.v1","module":"imkerei","kind":"hives","new":%d,"existing":[],"failed":%d,"errors":%s,"state":%s}`, new, failed, errs, state)
	}
	rowError := `[{"row":3,"column":"name","message":{"de":"` + secretMessage + `","en":"x"}}]`
	for _, tc := range []struct {
		name, body string
		status     int
		wantErr    bool
	}{
		{"new", answer(2, 0, `[]`, `"`+importState+`"`), 200, false},
		{"errors", answer(1, 1, rowError, `null`), 200, false},
		{"wrong sum", answer(1, 0, `[]`, `"`+importState+`"`), 200, true},
		{"403", `{"error":"forbidden"}`, 403, true},
	} {
		up, requests := importServer(t, s, func(w http.ResponseWriter, r *http.Request, body []byte) {
			if r.URL.RequestURI() != "/vos/import/hives/check?subject="+secretSubject {
				t.Errorf("target %s", r.URL.RequestURI())
			}
			var req vosconform.ImportRequest
			if err := json.Unmarshal(body, &req); err != nil || req.Contract != vosconform.ImportRows || len(req.Rows) != 2 || *req.Rows[0].Cells[0] != secretCell {
				t.Errorf("body %s", body)
			}
			time.Sleep(50 * time.Millisecond)
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		})
		got, err := c.ImportCheck(t.Context(), importCall(up, false))
		if (err != nil) != tc.wantErr || (err == nil && got == nil) || requests.Load() != 1 {
			t.Errorf("%s: %+v, %v, %d requests", tc.name, got, err, requests.Load())
		}
		if err != nil {
			noSecret(t, tc.name, err.Error())
		}
		var se *StatusError
		if tc.status != 200 && (!errors.As(err, &se) || se.Status != tc.status) {
			t.Errorf("%s: %v is no StatusError", tc.name, err)
		}
	}
	if ImportTimeout != 35*time.Second || ImportTimeout <= ResponseHeaderTimeout {
		t.Errorf("ImportTimeout = %v", ImportTimeout)
	}
}
