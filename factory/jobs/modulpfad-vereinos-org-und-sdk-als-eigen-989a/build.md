## Runde 1
Status: FERTIG
Commits:
- fca4c8dad Rename Go module path to vereinos.org/vereinos (mechanisch: sed aus der Spec plus `gofmt -w`, 1028 Dateien)
- 39ff19101 Make sdk/ its own Go module vereinos.org/vereinos/sdk (strukturell)

Geändert:
- `go.mod`: `module vereinos.org/vereinos`, `require vereinos.org/vereinos/sdk v0.0.0-00010101000000-000000000000` und `replace … => ./sdk`; `go.sum` unverändert.
- alle `.go`-Importe, `ownModule` in `packaging/notices` und `packaging/sbom`, ldflags in `scripts/release` und `Dockerfile.browsercheck`, `version.go`, Doku (mechanischer Commit). Repository-URLs (`https://…`, `http://…` in den Config-Tests) und ghcr-Namen blieben unverändert.
- `sdk/go.mod` (neu, `go 1.27`, kein require/replace) und `sdk/LICENSE` (Kopie der EUPL-1.2): das SDK wird ein eigenes Modul, der Modul-Zip braucht seine eigene Lizenz.
- `sdk/vosauth/vosauthtest/guard_test.go` → `packaging/vosauthtest_test.go` (`git mv`): liest Programme und Dockerignores der Wurzel. Inhalt gleich; `root` → `repoRoot = ".."`, im Paket `packaging` umbenannt, damit nichts kollidiert: `shippedPrograms`, `ignoreExcluded`, `TestTestKeysNotInPrograms`, `TestTestKeysNotInBuildContexts`, `TestIgnoreExcluded`.
- `sdk/vosauth/vosauthtest/imports_test.go`: Mindestzahl der Go-Dateien 3 → 2, weil der Wächter dort weg ist.
- `packaging/sdkmodule_test.go` (neu): der neue Wächter (`TestSDKModule` am echten Baum, dazu Tabellentests `TestCheckSDKGoMod`, `TestCheckRootReplace` und `TestCheckSDKSource`). Ein kleiner go.mod-Leser (Standardbibliothek, keine Abhängigkeit auf `x/mod`); er verbietet `require`, `replace` und `tool`. Prüft außerdem Importe, die mit `vereinos.org/vereinos` beginnen, aber nicht mit `…/sdk`, und String-Literale mit einem `..`-Segment, die aufgelöst aus `sdk/` hinausführen.
- `scripts/check`: `go -C sdk vet ./...` und `go -C sdk test ./...` nach den Wurzel-Tests. `scripts/ci`: zusätzlich `GOOS=windows … go -C sdk vet ./...`. `scripts/go-run` reicht `-C` ohnehin durch (Docker-`-w /src`, relative Pfade), daher keine Änderung.
- `modules/*/Dockerfile`, `core/cmd/vos-testcore/Dockerfile`: `COPY sdk/go.mod sdk/LICENSE ./sdk/`; die Pfade stehen in `modules/*/Dockerfile.inputs` und als `!sdk/go.mod`, `!sdk/LICENSE` in den `Dockerfile.dockerignore`. `Dockerfile.browsercheck` kopiert schon ganz `sdk/` (`!sdk` erlaubt), dort keine Änderung.
- Verweise auf den alten Ort des Wächters: Kommentare in `modules/*/Dockerfile.dockerignore`, `modules/*/internal/fakecore/fakecore.go`, `sdk/vosauth/vosauthtest/vosauthtest.go`, `sdk/vosconform/conformtest/conformtest.go`.
- `packaging/sbom/sbom_test.go`: beide Build-Info-Fixtures enthalten jetzt `dep vereinos.org/vereinos/sdk v0.0.0-… ` plus `=> ./sdk (devel)`, genau wie `go version -m` eines echten Imkerei-Binaries. `TestParseBuildInfo` erwartet den Eintrag, `TestBOM` (kein Bestandteil mit „vereinos“) belegt den Ausschluss.
- `packaging/notices/notices_test.go`: Das SDK-Paket im `TestRun`-Fixture ist jetzt ein lokales Replace (`Replace: ./sdk`). Der veraltete Abwesenheitstext `codeberg.org` wurde durch `vereinos.org/vereinos` ersetzt.
- `$id` in `sdk/module.schema.json` und `sdk/contracts/*.json` → `https://vereinos.org/vereinos/sdk/…`; die Erwartung in `sdk/vosconform/validate_test.go` angepasst. Außer im Validierer (ignoriert `$id`) wertet nichts `$id` aus.
- Doku: `sdk/pflicht-endpunkte.md` (SDK-Modul, `go get vereinos.org/vereinos/sdk@main`, Tags `sdk/v1.JJJJMM.N`, neuer Ort des Wächters), `docs/module-anbieten.md` (Voraussetzung: Bezug des SDK), `docs/architektur.md` („nur ein Go-Modul“ → Wurzelmodul plus SDK-Modul, Verweis auf den Wächter; deckt auch die Nachricht des Koordinators ab), `CONTRIBUTING.md` (zwei Module, `go -C sdk test ./...` ist Teil von `./scripts/check`).

Prüfungen:
- `./scripts/check` – grün (Endlauf auf 39ff19101, exit 0, „✓ all checks passed“). Er zeigt `→ go -C sdk vet` und `→ go -C sdk test`.
- `./scripts/ci` – grün (`✓ ci passed`), mit `GOOS=windows` vet für Wurzel und SDK, Windows-Build und Web-UI im Node-Image.
- Hinweis: Im ersten Lauf nach dem Umbenennen fiel `modules/spenden/internal/session TestLoginNext` einmal aus. Der zufällige Nonce `…MadJevilE80…` enthielt „evil“, und der Test prüft `strings.Contains(RawQuery, "evil")`. Das ist ein flakiger Test, der schon vorher bestand und mit diesem Job nichts zu tun hat (`-count=3` grün). Er wurde nicht geändert.

Akzeptanzkriterien:
1. `git grep -n '[^/]github\.com/vereinos/vereinos' -- ':!factory' ':!dist'` findet 0 Treffer. `git grep -n 'https://github.com/vereinos/vereinos'` findet dieselben 101 Zeilen wie vorher, nur die Zeilennummern in `CONTRIBUTING.md` und `docs/module-anbieten.md` sind wegen der neuen Absätze verschoben.
2. `codeberg.org/oerm/vereinos` außerhalb von factory/dist: 0 Treffer. In `modules/imkerei` gibt es nur `codeberg.org/oerm/stockkarte`.
3. `go -C sdk list -m` → `vereinos.org/vereinos/sdk`. `go -C sdk list -deps ./...` enthält nur die Standardbibliothek (darunter `vendor/golang.org/x/…` der Standardbibliothek) und `vereinos.org/vereinos/sdk/...`.
4. `go mod tidy` in der Wurzel und in `sdk/` ergibt keinen Diff, `sdk/go.sum` entsteht nicht, `go mod verify` meldet „all modules verified“.
5. Gegenproben für den Wächter:
   - `_ "vereinos.org/vereinos/core/internal/version"` in `sdk/vosdatakey/vosdatakey.go` ergibt `TestSDKModule` FAIL mit „imports vereinos.org/vereinos/core/internal/version from outside the SDK module“.
   - `require golang.org/x/crypto v0.57.0` in `sdk/go.mod` ergibt FAIL mit „sdk/go.mod: require …: the SDK may depend on the standard library only“.
   - Beide Änderungen wurden danach zurückgenommen. Der Fall `"../../.."` aus `sdk/vosauth/vosauthtest` (der alte Wächter) ist ein Tabellenfall in `TestCheckSDKSource` und schlägt an.
6. `TestTestKeysNotInPrograms` und `TestTestKeysNotInBuildContexts` laufen in `packaging` (Wurzelmodul) und sind grün.
7. Gegenprobe: `TestDeliberateFail` in `sdk/vosdatakey/zz_fail_test.go` macht `./scripts/check` rot (exit 1, `FAIL vereinos.org/vereinos/sdk/vosdatakey` nach `→ go -C sdk test`). Die Datei wurde danach gelöscht.
8. `./scripts/ci` ist grün.
9. Lokal gebaut (nicht veröffentlicht, nicht gepusht) wurden `docker build -f modules/<id>/Dockerfile .` für finanzen, beitraege, chat, imkerei und spenden sowie `core/cmd/vos-testcore/Dockerfile`, alle mit exit 0. `LICENSE-3RD-PARTY` und `sbom.cdx.json` aller fünf Modul-Images enthalten 0-mal `vereinos.org/vereinos`. `packaging/epoch_test.go` ist grün. Die Tags `vereinos-factory-test/*` existieren nur lokal und können gelöscht werden.
10. Kein voller `./scripts/release`-Lauf (baut .deb und Multi-Arch-Images). Stattdessen wurde `vos-core` mit der ldflags-Zeile aus `scripts/release` gebaut (`-X vereinos.org/vereinos/core/internal/version.Version=2026.12.99`): `--version` gibt `2026.12.99` aus. `packaging/ldflags_test.go` ist grün.
11. `vosconform` prüft `$id` mit dem Präfix `https://vereinos.org/vereinos/sdk/contracts/`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Die Images der Module ändern sich, weil sich Dockerfile, Dockerignore und Inputs ändern; damit ändert sich ihr `SOURCE_DATE_EPOCH`. Modulversionen bleiben laut Spec unverändert (Phase 3). Vor dem nächsten Release müssen die Modulversionen steigen, sonst bricht `scripts/release` bei schon veröffentlichten Versionen ab.
- Die Literal-Prüfung in `checkSDKSource` ist eine Heuristik: Sie erkennt `..` in einem einzelnen String-Literal, nicht aber zusammengesetzte Pfade wie `filepath.Join("..", "..")` aus mehreren Literalen, die einzeln innerhalb von `sdk/` bleiben.
- Der notices-Fall steht in `TestRun` (Fixture mit Abwesenheitsliste) und nicht in einer eigenen Tabelle. Die Gegenprobe ohne Präfix-Prüfung in `ownModule` macht `TestRun` rot (EUPL erscheint), ebenso `TestBOM` für das SBOM.
- Die go-import-Seite auf vereinos.org fehlt noch (nicht im Umfang). Bis es sie gibt, kann außerhalb niemand `go get vereinos.org/vereinos/sdk` ausführen. Im Repository wirkt das replace.
