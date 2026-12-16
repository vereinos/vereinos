package main

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"slices"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// "For me" in the browser check (flow sdk/selfservice,
// web/e2e/flows/sdk/selfservice.spec.ts): the manifests of
// sdk/testdata/selfservice, "meinbereich" with a right of its own nobody
// holds and a page for every member, are served like modules through the
// self-test upstream. The right keeps the module out of the app grid of
// every flow; only its page shows under "For me", to the accounts with a
// member (anna, ida, kai), never to the guests. Its ID belongs to no real
// module; should one be under test, its own manifest takes the place of
// the fixture of the same name.

// loadSelfServiceFixtures reads the manifests *.json of dir, sorted by
// name.
func loadSelfServiceFixtures(dir string) ([]*manifest.Manifest, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("self-service manifests: %w", err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("self-service manifests: no *.json in %s", dir)
	}
	slices.Sort(paths)
	var out []*manifest.Manifest
	for _, p := range paths {
		m, err := manifest.Load(p)
		if err != nil {
			return nil, err
		}
		if m.Ingress == nil || m.Provides.SelfService == nil || len(m.Provides.Rights) == 0 {
			return nil, fmt.Errorf("self-service manifest %s: needs ingress, provides.self_service and a right of its own", p)
		}
		out = append(out, m)
	}
	return out, nil
}

var selfServiceTemplate = template.Must(template.New("selfservice").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>Mein Bereich – Prüfseite Für mich</title>
<link rel="stylesheet" href="/nav.css">
<script src="{{.Core}}/sdk/topbar.v1.js" defer></script>
</head>
<body>
<vos-topbar core="{{.Core}}" current="meinbereich" app-name="Mein Bereich"></vos-topbar>
<main>
<h1 id="title">Mein Bereich</h1>
<p>Prüfseite von „Für mich“: eine Seite für alle Mitglieder, ohne Recht im Modul.</p>
</main>
</body>
</html>
`))

func selfServicePage(w http.ResponseWriter, _ *http.Request) {
	var buf bytes.Buffer
	if err := selfServiceTemplate.Execute(&buf, struct{ Core string }{PublicURL}); err != nil {
		http.Error(w, "template", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}
