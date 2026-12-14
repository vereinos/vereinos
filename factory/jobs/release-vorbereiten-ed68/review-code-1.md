# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Exit 0, „all checks passed“; Web-Teil übersprungen, kein `web/node_modules` im Worktree). Teiltest `TestCatalogSign/floor_tag` mit `VOS_TEST_RELEASE_SIGN=1` einzeln nachgeprüft: PASS (3,2 s), läuft also wirklich (Docker, ssh-keygen, Tag v2026.11.14 vorhanden).

Akzeptanzkriterien:
1. `packaging/unreleased-modules` enthält nur noch den Kommentarkopf; pins/unreleased-Tests grün. Erfüllt.
2. chat 2026.11.10 und imkerei 2026.11.21 in `module.json`. Die READMEs haben keine Zeile mit der aktuellen Version, und ein Änderungsverzeichnis gibt es nicht; dass sie unverändert bleiben, ist vertretbar. Den wörtlichen Versionsvergleich in `modules/imkerei/internal/api/mcptool_test.go` hat der Builder nachgezogen. Erfüllt.
3. `./scripts/check` grün. Erfüllt.
4. `dist/2026.12.0-unpublished/module-images.json` im Worktree enthält beitraege 2026.11.24, chat 2026.11.10, finanzen 2026.11.78, imkerei 2026.11.21 und spenden 2026.11.20. Erfüllt (Lauf laut build.md auf dem sauberen Commit 4697cd97).
5. Im Diff steht nichts, was etwas veröffentlicht; laut build.md kein Login, kein Push und kein Tag. Erfüllt.

Weitere Punkte:
- `packaging/module-images.json` = `{}` passt zu CONTRIBUTING.md, Z. 217 („… mitziehen oder bis zur Veröffentlichung entfernen“), und zu `scripts/catalog-sign`: `{}` wird übersprungen, ohne Pins gilt „nothing“, Exit-Code 2, wie CONTRIBUTING.md, Z. 231 es beschreibt. `packaging/catalog-floor` (2026.11.14 9c0a6852…) ist unverändert und hängt nicht an den Pins. docs/installation.md beschreibt nur, was das Release tut, und stimmt weiter.
- Robustheit des umgebauten Tests: `git show <commit>:…` läuft erst, wenn `commitOf("refs/tags/v2026.11.14")` den Tag gefunden hat. Ohne Tag (Teilklon oder CI ohne `--tags`) wird der Teiltest wie bisher übersprungen. Ist der Tag da, sind auch Commit und Tree vorhanden. In einem blobless Partial Clone holt `git show` die fehlenden Blobs nach. Das braucht Netz, aber der Katalog-Lauf über `tagRepo` (Alternates auf dieselben Objekte) braucht sie ohnehin. Kein neues Ausfallrisiko.

## Befunde
1. [niedrig] core/internal/supervisor/catalogsign_test.go:758 – Bei leeren Pins prüft der Teiltest nur noch die Manifeste des Floor-Tags selbst, die der Kern 2026.11.14 trivialerweise lesen kann. Ob die heutigen Manifeste für den alten Kern lesbar sind, deckt er zwischen zwei Releases also nicht ab (abgesehen davon, dass spenden ausgelassen wird). Das ist hinnehmbar, weil das nächste Release wieder Pins schreibt. → Optional im Kommentar vermerken, dass die Abdeckung dann schwächer ist, oder ersatzweise die heutigen Manifeste mit Test-Digests pinnen.
2. [niedrig] core/internal/supervisor/catalogsign_test.go:749 – `pinsOf` erkennt Pin-Zeilen am Präfix mit zwei Leerzeichen. Das ist an die Form gekoppelt, die `pins_test.go` erzwingt, also korrekt, aber implizit. → Keine Änderung nötig.

Urteil: OK
