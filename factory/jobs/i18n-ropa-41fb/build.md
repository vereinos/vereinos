## Runde 1
Status: FERTIG
Commits: 486808d Add golden tests for the record of processing activities; 505cbd1 Take the texts of the register from the core's locale files
Geändert:
- `core/internal/ropa/register_golden_test.go` + `testdata/register-{de,en}.golden.{md,json}`, `testdata/register-empty-{de,en}.golden.md` (Commit 1, nur Test): festes Register je Sprache, `records.Core` per `t.Cleanup` ersetzt, Erzeugen mit `-update`; deckt alle 3 Fehlerstatus, v1/v2 mit/ohne eigene Maßnahmen, alle 5 Kategorien + 4 Garantien + je einen unbekannten Wert, 0/1/5 Drittlandübermittlungen, Teil ohne Verarbeitungen (Modul `delta`, leerer Kern), DSB vollständig/`dpo_appointed=false` unvollständig, `<`, `|`, `#` in Modul- und Vereinsnamen sowie eine ungültige Modul-ID ab.
- `core/internal/i18n/locales/{de,en}.json`: Namensraum `ropa` mit den bisherigen `labels` (Umbenennungen laut Spec: `toms_title`, `enum.category.*`, `enum.safeguard.*`, `status.*`) und `core_toms.*` mit `{{help}}`; per Skript 1:1 aus den Go-Literalen übernommen.
- `core/internal/ropa/markdown.go`: `labels` entfernt; Helfer `l(lang, key)` (`i18n.T`), `label(lang, kind, v)` (`i18n.Lookup`, sonst `escape(v)`); `section`/`categories`/`transfers` nehmen die Sprache; unbekannte `r.Lang` → `Languages[0]` über `Lang()`.
- `core/internal/ropa/toms.go`: `toms` wird beim Paketstart aus `tomKeys` über `i18n.T("de"/"en", …)` mit `{{help}}` = `HelpPath` gebaut.
- `core/internal/ropa/markdown_test.go`: Tests von `labels` auf Helfer/`i18n.Has` umgestellt; `TestLabelsInBothLanguages` liest die Schlüssel aus `markdown.go` (Regex auf `l(lang, "…")` und die Zeilentabellen) plus Status und `core_toms` und prüft `i18n.Has` in de und en; neu `TestTOMs` (kein `{{`, letzter enthält `HelpPath`).
- `CONTRIBUTING.md`: Verarbeitungsverzeichnis in der Liste der Go-Texte des Kerns ergänzt.
Prüfungen: ./scripts/check – grün (auf Commit 1 und vor Commit 2; Commit 2 danach nur um die Doku-Zeile ergänzt). `git diff 486808d -- core/internal/ropa/testdata` leer; `i18ncheck` de 100 %.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AK 2: `grep -vE '^\s*//'` auf Umlaute/`DSGVO`/`GDPR`/`the`/`der` in `markdown.go`/`toms.go` trifft nur Importpfade (`vereinos`) und Schlüssel.
- Golden-Register ruft `Markdown` mit festem `Register` auf (Kern über `Register.Core`); `records.Core` wird zusätzlich wie in der Spec getauscht, damit nichts aus dem Paket die echten Kern-Texte zieht.
- `TestLabelsInBothLanguages` stützt sich auf eine Regex über den Quelltext; sie verlangt mindestens 30 Treffer, damit ein Umbau der Aufrufe nicht still nichts prüft.
