package main

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"
)

// The self-test page proves that the browser check finds what it should
// (docs/browserpruefung.md): it is served like a module, through the real
// ingress with its default CSP, and holds five kinds of mistakes on
// purpose: an inline script (CSP), a console.error, a field without a
// label (axe, critical), an element 500 px wide (overflow at 360 px) and
// two buttons of 32 px (target, under 48 px but above the 24 px of axe),
// one of them with opacity 0 until hover or focus. The skip link, the
// stretched link, the checkbox in its label and the small input with
// opacity 0 (as the one of xterm) are no mistakes: the check must leave
// them out (flows/selftest.spec.ts).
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
<a class="skip" href="#main">Zum Inhalt springen</a>
<main id="main">
<h1>Selbsttest</h1>
<p>Diese Seite enthält absichtlich fünf Arten von Fehlern.</p>
<input type="text" name="ohne-label">
<div class="wide">500 px</div>
<button type="button" class="tiny">Klein</button>
<button type="button" class="reveal">Mehr</button>
<div class="card"><a href="#main">Karte öffnen</a></div>
<label class="choice"><input type="checkbox" name="ja"> Ja</label>
<textarea class="ghost" aria-label="Eingabe"></textarea>
</main>
</body>
</html>
`

const (
	selftestScript = "console.error('Selbsttest: absichtlicher Konsolenfehler');\n"
	selftestStyle  = `body { margin: 0; font-family: sans-serif; }
.wide { width: 500px; }
input[type=text] { box-sizing: border-box; min-height: 48px; }
.tiny { box-sizing: border-box; width: 32px; height: 32px; padding: 0; overflow: hidden; }
.reveal { box-sizing: border-box; width: 32px; height: 32px; padding: 0; overflow: hidden; opacity: 0; }
.reveal:hover, .reveal:focus { opacity: 1; }
.skip { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }
.skip:focus { position: static; width: auto; height: auto; clip: auto; display: inline-flex; align-items: center; min-height: 48px; }
.card { position: relative; min-height: 64px; }
.card a::after { content: ""; position: absolute; inset: 0; }
.choice { display: flex; align-items: center; gap: 8px; min-height: 48px; }
.ghost { opacity: 0; width: 8px; height: 16px; padding: 0; border: 0; resize: none; }
`
)

// ceilingPage proves the ceiling CSP of the ingress (docs/ingress.md): its
// own CSP (ceilingPageCSP) allows everything, yet the browser blocks a
// request to a foreign address (flows/selftest.spec.ts, "Obergrenze"). It
// has no mistakes of its own.
const ceilingPage = `<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Obergrenze – Selbsttest der Browserprüfung</title>
</head>
<body>
<main>
<h1>Obergrenze</h1>
<p>Die eigene Richtlinie dieser Seite erlaubt alles. Die Obergrenze des Kerns sperrt Anfragen an fremde Adressen trotzdem.</p>
</main>
</body>
</html>
`

// ceilingPageCSP is the CSP of ceilingPage: as loose as a module could
// make it.
const ceilingPageCSP = "default-src * data: blob: 'unsafe-inline' 'unsafe-eval'; connect-src *"

// selftestWorker is the web worker of the self-test (flows/selftest.spec.ts,
// "Web Worker"): every module may start workers of its own origin, and the
// ceiling holds in them too, since a worker takes its policy from the
// headers of its script. It reports by postMessage what it tried, so the
// check does not depend on whether the runner sees CSP reports of workers:
// a request to the core's own address goes through, one to a foreign
// address does not, nor compiling the smallest WebAssembly module (no
// 'wasm-unsafe-eval') or a nested worker from a blob: or data: URL.
const selftestWorker = `const violations = [];
self.addEventListener('securitypolicyviolation', (e) => violations.push(e.effectiveDirective));
const attempt = async (f) => {
  try {
    await f();
    return 'erlaubt';
  } catch {
    return 'gesperrt';
  }
};
const nested = (url) =>
  new Promise((resolve) => {
    let w;
    try {
      w = new Worker(url);
    } catch {
      resolve('gesperrt');
      return;
    }
    const t = setTimeout(() => resolve('gesperrt'), 3000);
    w.onmessage = () => (clearTimeout(t), resolve('erlaubt'));
    w.onerror = () => (clearTimeout(t), resolve('gesperrt'));
  });
(async () => {
  const report = { started: true };
  report.self = await attempt(() => fetch('/selftest.js'));
  report.foreign = await attempt(() => fetch('https://evil-test2345.localhost:8399/'));
  report.wasm = await attempt(() => WebAssembly.compile(new Uint8Array([0, 0x61, 0x73, 0x6d, 1, 0, 0, 0])));
  report.blob = await nested(URL.createObjectURL(new Blob(['postMessage(1)'], { type: 'text/javascript' })));
  report.data = await nested('data:text/javascript,postMessage(1)');
  report.violations = violations;
  postMessage(report);
})();
`

// cachePage and cacheScript are the attack on the HTTP cache
// (flows/selftest.spec.ts, "Cache-Angriff"; docs/ingress.md): the page
// loads cacheScript as an ordinary script, which the browser may keep for
// a day, and the test then registers the same address as a service worker
// with updateViaCache 'all'. Without Vary: Service-Worker the browser may
// install the copy from its cache and never ask the server, which would
// have answered with the script of the core that unregisters the worker.
// As a worker the script answers /cache/probe itself, so the test sees
// whether a worker of the module took over.
const cachePage = `<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Cache-Angriff – Selbsttest der Browserprüfung</title>
<script src="/cache/sw.js"></script>
</head>
<body>
<main>
<h1>Cache-Angriff</h1>
<p>Diese Seite lädt ein Skript, das der Browser einen Tag aufheben darf.</p>
</main>
</body>
</html>
`

const cacheScript = `if (typeof ServiceWorkerGlobalScope !== 'undefined' && self instanceof ServiceWorkerGlobalScope) {
  self.addEventListener('install', () => self.skipWaiting());
  self.addEventListener('activate', (e) => e.waitUntil(self.clients.claim()));
  self.addEventListener('fetch', (e) => {
    if (new URL(e.request.url).pathname === '/cache/probe') e.respondWith(new Response('worker-des-moduls'));
  });
} else {
  document.documentElement.dataset.cacheScript = 'geladen';
}
`

// selftestHandler serves the page, its script and its style sheet, the
// menu test page (navPage) with its own, the test page of the menu group
// (groupPage), that of "For me" (selfServicePage), the page of the
// ceiling (ceilingPage), the web worker (selftestWorker) and the attack on
// the cache (cachePage, cacheScript).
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
	mux.HandleFunc("GET /selftest-worker.js", file("text/javascript; charset=utf-8", selftestWorker))
	mux.HandleFunc("GET /cache/{$}", file("text/html; charset=utf-8", cachePage))
	mux.HandleFunc("GET /cache/sw.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write([]byte(cacheScript))
	})
	mux.HandleFunc("GET /cache/probe", file("text/plain; charset=utf-8", "server"))
	mux.HandleFunc("GET /obergrenze/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", ceilingPageCSP)
		file("text/html; charset=utf-8", ceilingPage)(w, r)
	})
	mux.HandleFunc("GET /nav/{rest...}", navPage)
	mux.HandleFunc("GET /group/{rest...}", groupPage)
	mux.HandleFunc("GET /selfservice/{$}", selfServicePage)
	mux.HandleFunc("GET /nav.js", file("text/javascript; charset=utf-8", navScript))
	mux.HandleFunc("GET /nav.css", file("text/css; charset=utf-8", navStyle))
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

// The menu test page has no mistakes: <vos-topbar> and <vos-nav> with six
// entries (four and "More"), long content and only scripts from files.
// The flow sdk/nav (web/e2e/flows/sdk/nav.spec.ts) checks it in all four
// projects, so a finding there is one of the menu (docs/browserpruefung.md).
type navEntry struct{ Path, Icon, Label string }

var navEntries = []navEntry{
	{"", "home", "Übersicht"},
	{"liste", "list", "Liste"},
	{"karte", "map", "Karte"},
	{"kalender", "calendar", "Kalender"},
	{"auswertung", "chart", "Auswertung"},
	{"einstellungen", "settings", "Einstellungen"},
}

var navTemplate = template.Must(template.New("nav").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>{{.Title}} – Prüfseite Modul-Menü</title>
<link rel="stylesheet" href="/nav.css">
<script src="{{.Core}}/sdk/topbar.v1.js" defer></script>
<script src="{{.Core}}/sdk/nav.v1.js" defer></script>
<script src="/nav.js" defer></script>
</head>
<body>
<vos-topbar core="{{.Core}}" current="selftest" app-name="Prüfseite"></vos-topbar>
<vos-nav>
{{- range .Entries}}
<a href="/nav/{{.Path}}" icon="{{.Icon}}"{{if .Current}} aria-current="page"{{end}}>{{.Label}}</a>
{{- end}}
</vos-nav>
<main>
<h1 id="title">{{.Title}}</h1>
{{- range .Paragraphs}}
<p>Absatz {{.}}: Diese Seite ist lang, damit sie scrollt und die Leiste unten den Inhalt überdecken könnte.</p>
{{- end}}
<p id="last">Letzter Absatz der Prüfseite.</p>
</main>
</body>
</html>
`))

func navPage(w http.ResponseWriter, r *http.Request) {
	rest := r.PathValue("rest")
	type entry struct {
		navEntry
		Current bool
	}
	data := struct {
		Core, Title string
		Entries     []entry
		Paragraphs  []int
	}{Core: PublicURL}
	for _, e := range navEntries {
		if e.Path == rest {
			data.Title = e.Label
		}
		data.Entries = append(data.Entries, entry{e, e.Path == rest})
	}
	if data.Title == "" {
		http.NotFound(w, r)
		return
	}
	for i := 1; i <= 40; i++ {
		data.Paragraphs = append(data.Paragraphs, i)
	}
	var buf bytes.Buffer
	if err := navTemplate.Execute(&buf, data); err != nil {
		http.Error(w, "template", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}

// navScript takes over the entry "Karte" like a single-page app: it
// cancels vos-nav-navigate, changes the address without loading and moves
// aria-current itself.
const navScript = `document.addEventListener('vos-nav-navigate', function (e) {
  var path = new URL(e.detail.href).pathname;
  if (path !== '/nav/karte') return;
  e.preventDefault();
  history.pushState(null, '', path);
  document.querySelectorAll('vos-nav > a').forEach(function (a) {
    if (new URL(a.href).pathname === path) a.setAttribute('aria-current', 'page');
    else a.removeAttribute('aria-current');
  });
  document.getElementById('title').textContent = 'Karte';
});
`

// navStyle is the one rule of sdk/nav.md and a plain page in both colour
// schemes. The reset before it is like Tailwind's Preflight, and the page
// even sets the margin of the bar: the bar must still span the whole width.
const navStyle = `:root { color-scheme: light dark; }
*, ::before, ::after { margin: 0; }
vos-topbar { margin: 0; }
body {
  margin: 0;
  padding: 0 0 var(--vos-nav-inset-bottom, 0) var(--vos-nav-inset-left, 0);
  font-family: system-ui, sans-serif;
  line-height: 1.5;
}
main { padding: 0 16px 16px; }
`
