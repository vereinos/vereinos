# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Exit 0, inkl. Oberfläche); `go mod tidy` ohne Unterschied

Nachgeprüft (Stand 5f444babc, Merge-Basis = main e1dcf4a5e):
- Ersetzung vollständig: `codeberg.org/oerm/vereinos` steht außerhalb von `factory/` nur noch in den `$id`-Zeilen (25 Verträge, `module.schema.json`) und in `sdk/vosconform/validate_test.go:203`. Keine weiteren Formen ohne Schema, keine geteilten oder kodierten Schreibweisen in Dockerfiles, Skripten oder Testdaten. Die übrigen `oerm`-Treffer (Stockkarte, Entscheidungsvermerk) sind kein Modulpfad.
- Commit 1 rein mechanisch: alte Zeilen nach der Ersetzung und neue Zeilen sind als sortierte Mengen identisch. Keine Datei unter `factory/` oder `dist/` und keine `module.json` geändert.
- Import-Prüftests: Alle Präfixe tragen den vollen neuen Pfad mit gleicher Tiefe wie vorher (`…/core/internal/`, `…/modules/<id>/`, `…/sdk/`, Repo-Wurzel mit `/`), keines ist leer oder weiter als vorher. `notices` und `sbom` vergleichen `== ownModule` oder `ownModule+"/"`, also ohne Fehltreffer auf `vereinos-…`.
- Fremdbezug (Teil von AK 7 vorab, `golang:1`, Repo-Pfad per `insteadOf` auf einen lokalen Klon gelenkt): `go get …/sdk/vosauth@5f444babc` und `go build` mit `vosauth`, `vosconform`, `vosdatakey` gelingen (`v0.0.0-20261216072826-5f444babc769`). `@v2026.12.5` wird mit "module path must match major version" abgelehnt. Der Doku-Satz in `sdk/pflicht-endpunkte.md` ist damit sachlich richtig. Der echte Abruf von GitHub bleibt nach dem Push zu prüfen.

## Befunde
1. [niedrig] sdk/pflicht-endpunkte.md:48 – "deshalb trägt `go.mod` eine Pseudo-Version" lässt offen, welches `go.mod` (gemeint ist das des beziehenden Moduls). → "deshalb steht im `go.mod` deines Moduls eine Pseudo-Version".
2. [niedrig] packaging/ldflags_test.go:61-64, 85-114 – Mehr als nötig: die `var Version`-Prüfung und Tests für die Testhelfer (`TestModulePath`). Außerdem schlägt jedes künftige, berechtigte zweite `-X`-Ziel fehl. Der Test ist aussagekräftig (fängt alten Pfad, fehlendes `-X`, veraltetes zweites `-X`) und kann so bleiben. → Optional `TestModulePath` streichen.
3. [niedrig] spec.md AK 2 – Der erste Teil (`'*.go'` findet nichts) widerspricht der erlaubten `$id` in `validate_test.go:203`. Fehler der Spec, nicht des Codes; der Builder ist der Begründung richtig gefolgt. → Keine Codeänderung.

## Offene Job-Branches (für den Orchestrator, kein Befund)
Einziger Job-Branch mit eigenen Commits: `factory/finanzen-f8-ii-c-sammeluebernahme-4ab0` (geparkt, 1 Commit voraus, 428 hinter main, Worktree sauber).
- Probe-Merge: 6 Konfliktdateien (`inboxdecide_test.go`, `server.go`, `inbox.ts`, `de.json`, `en.json`, `inbox.tsx`), dieselben wie schon gegen das heutige main. Die Umbenennung bringt keine weitere Konfliktdatei.
- Stille Falle: `modules/finanzen/internal/api/inboxbulk.go` und `inboxbulk_test.go` sind neu und behalten 4 alte Importzeilen. Sie mergen ohne Konflikt, bauen danach aber nicht.
- Beim Wiederaufnehmen: main in den Branch mergen (oder rebasen), Konflikte lösen (Importe auf den neuen Pfad), dann den `sed`-Befehl aus der Nachricht von 536a41d29 noch einmal laufen lassen, `./scripts/go-run gofmt -w core sdk modules packaging`, `git grep 'codeberg.org/oerm/vereinos' -- '*.go'` (nur `validate_test.go` darf übrig sein) und `./scripts/check`.
- `stash@{0}` (finanzen-f1b-ii) stammt ebenfalls aus der Zeit vor der Umbenennung; falls er noch gebraucht wird, gilt nach dem Anwenden dasselbe.

Urteil: OK
