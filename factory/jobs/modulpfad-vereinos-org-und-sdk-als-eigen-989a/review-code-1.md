# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

Geprüft (Stand 39ff19101):
- `./scripts/check` im Worktree: grün, führt `go -C sdk vet` und `go -C sdk test` aus.
- `./scripts/ci` in einem frischen flachen Klon (`--depth 1`, dazu nur der Tag aus `packaging/catalog-floor`, wie in `.github/workflows/check.yml`): grün, mit Host-Tests (release-sign, catalog-sign, factory tools, wiki-sync), Windows-vet für Wurzel und SDK, Windows-Build und Web-UI im Node-Image. Ein echter Lauf auf einem GitHub-Runner ist das nicht.
- `scripts/catalog-sign` baut den Floor-Tag aus dessen eigenen Quellen (alter Modulpfad) ohne `-X` auf den Modulpfad; die Umbenennung berührt das nicht.
- Commit fca4c8dad nachgestellt (Eltern-Commit, sed aus der Spec, `gofmt -w` im gepinnten Go-Image): identisch, keine Handänderung darin.
- `sdk/` allein (ohne Wurzelmodul, ohne Netz) kopiert: `go test ./...` grün, die Modulgrenze hält also auch praktisch.
- `sdk/LICENSE` ist identisch mit `LICENSE`.
- Nicht selbst nachgestellt: die Image-Builds (AK 9) und ein `scripts/release`-Lauf (AK 10, laut build.md nicht gelaufen, ersetzt durch Build mit der ldflags-Zeile und `packaging/ldflags_test.go`).

## Befunde
1. [niedrig] packaging/sdkmodule_test.go:111-145 – Die Pfadprüfung sieht nur einzelne String-Literale. `filepath.Join("..", "..", "core")` aus `sdk/vosauth` bleibt unentdeckt, weil jedes `".."` für sich in `sdk/` bleibt; genau diese Schreibweise nutzen die SDK-Tests (`sdk/vosconform/ledger_test.go:13`). → Bei `filepath.Join`/`path.Join` die aufeinanderfolgenden Literal-Argumente zusammensetzen und als einen Pfad prüfen, mit einem Tabellenfall dazu.
2. [niedrig] docs/module-anbieten.md:14, sdk/pflicht-endpunkte.md:48 – Die Doku nennt `go get vereinos.org/vereinos/sdk@main` als funktionierenden Weg. Ohne go-import-Seite auf vereinos.org (nicht im Umfang) schlägt er fehl. → Die Seite als Maintainer-Schritt vor dem Merge oder spätestens vor dem Release festhalten.
3. [niedrig] CLAUDE.md:13 – `./scripts/go-run go test ./...` erreicht `sdk/` nicht mehr; wer nur diese Befehlsliste liest, übersieht die SDK-Tests. → Zeile `./scripts/go-run go -C sdk test ./...` ergänzen (CONTRIBUTING.md erklärt es schon).

Urteil: OK
