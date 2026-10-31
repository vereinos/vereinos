package main

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"
)

// The self-test page proves that the browser check finds what it should
// (docs/browserpruefung.md): it is served like a module, through the real
// ingress with its default CSP, and holds exactly four mistakes on
// purpose: an inline script (CSP), a console.error, a field without a
// label (axe, critical) and an element 500 px wide (overflow at 360 px).
const selftestPage = `<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Selbsttest der Browserprüfung</title>
<link rel="stylesheet" href="/selftest.css">
<script src="/selftest.js"></script>
<script>document.documentElement.dataset.inline = "ran";</script>
</head>
<body>
<main>
<h1>Selbsttest</h1>
<p>Diese Seite enthält absichtlich vier Fehler.</p>
<input type="text" name="ohne-label">
<div class="wide">500 px</div>
</main>
</body>
</html>
`

const (
	selftestScript = "console.error('Selbsttest: absichtlicher Konsolenfehler');\n"
	selftestStyle  = "body { margin: 0; font-family: sans-serif; }\n.wide { width: 500px; }\n"
)

// selftestHandler serves the page, its script and its style sheet.
func selftestHandler() http.Handler {
	mux := http.NewServeMux()
	file := func(typ, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", typ)
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write([]byte(body))
		}
	}
	mux.HandleFunc("GET /{$}", file("text/html; charset=utf-8", selftestPage))
	mux.HandleFunc("GET /selftest.js", file("text/javascript; charset=utf-8", selftestScript))
	mux.HandleFunc("GET /selftest.css", file("text/css; charset=utf-8", selftestStyle))
	return mux
}

// serveSelftest serves the self-test page on a unix socket at path, so
// the test core still listens on Addr only, and returns the upstream for
// the ingress.
func serveSelftest(path string, log *slog.Logger) (string, func(), error) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", nil, fmt.Errorf("self-test socket: %w", err)
	}
	ln, err := net.Listen("unix", path)
	if err != nil {
		return "", nil, fmt.Errorf("self-test socket: %w", err)
	}
	srv := &http.Server{Handler: selftestHandler(), ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second}
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("vos-testcore: self-test page stopped", "err", err)
		}
	}()
	return "unix:" + path, func() { _ = srv.Close() }, nil
}
