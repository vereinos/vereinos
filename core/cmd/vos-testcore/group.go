package main

import (
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"path/filepath"
	"slices"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// The menu group "Finanzen" in the browser check (flow sdk/group,
// web/e2e/flows/sdk/group.spec.ts): the manifests of sdk/testdata/group,
// "finanzen" (the anchor, two pages) and "gruppentest" (one page), both
// without rights, are served like modules through the self-test upstream,
// so every page of the group is the test page below. When the module under
// test is "finanzen" itself, it keeps its host; only the paths below the
// fixture's ingress path (/group/) on that host go to the test page
// (TestCore.groupProxy), so the flow runs unchanged for every module.

// loadGroupFixtures reads the manifests *.json of dir, sorted by name.
func loadGroupFixtures(dir string) ([]*manifest.Manifest, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("group manifests: %w", err)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("group manifests: no *.json in %s", dir)
	}
	slices.Sort(paths)
	var out []*manifest.Manifest
	for _, p := range paths {
		m, err := manifest.Load(p)
		if err != nil {
			return nil, err
		}
		if m.Ingress == nil || m.Provides.Group == nil || len(m.Provides.Rights) > 0 {
			return nil, fmt.Errorf("group manifest %s: needs ingress and provides.group, and no rights", p)
		}
		out = append(out, m)
	}
	return out, nil
}

// groupEntries are the own links of the test page: "/group/" has the
// address of a group page on the hosts of both fixtures, so it gives way
// to that page and hands on its aria-current.
var groupEntries = []navEntry{
	{"", "people", "Gruppentest"},
	{"notizen", "description", "Notizen"},
}

// groupTitles are the pages the test page answers for: its own links and
// the second page of "finanzen".
var groupTitles = map[string]string{"": "Gruppentest", "notizen": "Notizen", "bericht": "Kassenbericht"}

var groupTemplate = template.Must(template.New("group").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
<title>{{.Title}} – Prüfseite Menügruppe</title>
<link rel="stylesheet" href="/group/nav.css">
<script src="{{.Core}}/sdk/topbar.v1.js" defer></script>
<script src="{{.Core}}/sdk/nav.v1.js" defer></script>
</head>
<body>
<vos-topbar core="{{.Core}}" current="finanzen" app-name="Finanzen"></vos-topbar>
<vos-nav group="finanzen">
{{- range .Entries}}
<a href="/group/{{.Path}}" icon="{{.Icon}}"{{if .Current}} aria-current="page"{{end}}>{{.Label}}</a>
{{- end}}
</vos-nav>
<main>
<h1 id="title">{{.Title}}</h1>
<p>Prüfseite der Menügruppe „Finanzen“: Seiten zweier Module im selben Menü.</p>
</main>
</body>
</html>
`))

func groupPage(w http.ResponseWriter, r *http.Request) {
	rest := r.PathValue("rest")
	title, ok := groupTitles[rest]
	if !ok {
		http.NotFound(w, r)
		return
	}
	type entry struct {
		navEntry
		Current bool
	}
	data := struct {
		Core, Title string
		Entries     []entry
	}{Core: PublicURL, Title: title}
	for _, e := range groupEntries {
		data.Entries = append(data.Entries, entry{e, e.Path == rest})
	}
	var buf bytes.Buffer
	if err := groupTemplate.Execute(&buf, data); err != nil {
		http.Error(w, "template", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}
