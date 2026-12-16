## Runde 1
Status: FERTIG
Commits:
- 536a41d29 Move Go module path to github.com/vereinos/vereinos
- 5f444babc Guard version ldflags against a stale module path

Geändert:
- Commit 1 (1027 Dateien, 2921+/2921-): rein mechanisch, Befehl in der Commit-Nachricht: `git grep -lz 'codeberg\.org/oerm/vereinos' -- ':!factory' ':!dist' | xargs -0 sed -i 's#\(^\|[^/]\)codeberg\.org/oerm/vereinos#\1github.com/vereinos/vereinos#g'`, danach `./scripts/go-run gofmt -w core sdk modules packaging docs scripts`. Erfasst `go.mod`, alle Importe, Präfix-Konstanten der Import-Tests, `ownModule`/Testdaten in `packaging/notices` und `packaging/sbom`, ldflags in `scripts/release:249` und `core/cmd/vos-core/Dockerfile.browsercheck:41`, Kommentar in `version.go`, Doku in `docs/architektur.md`, `sdk/pflicht-endpunkte.md`, `sdk/datenschluessel.md`, `modules/imkerei/README.md`. Hilfsskript: [geschwärzt]
- gofmt hat nur in 3 Dateien Importe umsortiert (6 Hunks): `core/cmd/vos-core/notify_wiring_test.go`, `core/internal/supervisor/publishers_test.go`, `core/internal/supervisor/signedcatalog.go`. `git diff --word-diff=porcelain main 536a41d29` enthält außer dem Pfadtausch keine einzige geänderte Zeichenfolge.
- `packaging/ldflags_test.go` (neu): liest die `module`-Zeile aus `go.mod`, verlangt in `scripts/release` und `Dockerfile.browsercheck` mindestens ein `-X <modul>/core/internal/version.Version=` und lehnt jedes andere `-X`-Ziel ab (auch ein zweites veraltetes neben einem richtigen). Prüft zusätzlich, dass `version.go` noch `var Version = ` hat. Tabellengetriebene Tests für Prüffunktion und `modulePath`. Der alte Pfad steht als Testdatum bewusst nicht im Test (stattdessen `example.org/old/vereinos`), damit AK 2 sauber bleibt.
- `sdk/pflicht-endpunkte.md`: Absatz zum Beziehen von `vosauth` (`go get …@main` oder `@<commit>`, Tags sind keine gültigen Go-Modulversionen, daher Pseudo-Version).

Prüfungen:
- `./scripts/check` – grün (nach Commit 1 und nach Commit 2; beim zweiten Lauf einschließlich Oberfläche: im Worktree vorher `pnpm install --frozen-lockfile --offline` aus dem lokalen Store, sonst wäre `web` übersprungen worden; `web/` ist nicht geändert).
- `./scripts/go-run go mod tidy`: kein Unterschied an `go.mod`/`go.sum`. `go.sum` ist unverändert.
- Gegenprobe AK 4: `scripts/release` von Hand auf den alten Pfad zurückgesetzt → `TestVersionLDFlagsUseModulePath` FAIL (`../scripts/release: -X codeberg.org/oerm/vereinos/core/internal/version.Version=$VERSION, want -X github.com/vereinos/vereinos/…`); wiederhergestellt → PASS.
- ldflags-Wirkung (Docker, `./scripts/go-run`): `vos` mit `-trimpath -buildvcs=false -ldflags "-s -w -buildid= -X github.com/vereinos/vereinos/core/internal/version.Version=2099.1.0"` gebaut → `vos version` gibt `2099.1.0` aus. Dasselbe mit altem Pfad im `-X` → `dev` (Go ignoriert es stillschweigend, genau der Fall, den der Test abfängt). Probe-Binaries gelöscht.
- AK 6: `git diff --name-only main..HEAD` enthält nichts unter `factory/`, `dist/` und keine `module.json`.
- Nicht gelaufen: AK 7 (`go get` von außen) geht erst nach dem Push; `scripts/release` und `./scripts/browsercheck` habe ich nicht vollständig laufen lassen (die ldflags-Zeilen sind durch Test und Probe-Build abgedeckt).

Verbleibende Vorkommen (`git grep codeberg.org/oerm/vereinos -- ':!factory'`), alle erlaubt:
- `sdk/contracts/*.json`: 25 Dateien, je die `"$id": "https://codeberg.org/oerm/vereinos/sdk/contracts/…"`-Zeile
- `sdk/module.schema.json`: `$id`-Zeile
- `sdk/vosconform/validate_test.go:203`: erwartete `$id`

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Widerspruch in der Spec: AK 2 Teil 1 (`git grep … -- '*.go' …` findet nichts) trifft `sdk/vosconform/validate_test.go:203`, den AK 2 Teil 2 und „Bleibt bewusst unverändert“ ausdrücklich als erlaubt nennen. Ich bin der Spec-Begründung gefolgt (`$id` veröffentlichter v1-Verträge, nur additiv) und habe die Zeile nicht geändert.
- Commit-Trailer lautet `Co-Authored-By: Claude Opus 5.5`, nicht wie im Auftrag `Claude Sonnet 5.5`, weil das Modell tatsächlich Opus 5.5 ist.
- Die Modulversionen bleiben bei 2026.12.0 (laut Spec unveröffentlicht); `epoch_test`/`pins_test` sind grün.

## Runde 2
Status: FERTIG
Commits: d5e658a72 docs: say which go.mod gets the pseudo-version
Geändert: `sdk/pflicht-endpunkte.md` – der Satz zur Pseudo-Version nennt jetzt klar das `go.mod` des eigenen Moduls („Deshalb steht im `go.mod` deines Moduls eine Pseudo-Version.“).
Prüfungen: ./scripts/check – grün
Review-Punkte:
- review-code-1 Befund 1 (Doku-Satz `go.mod`): behoben.
- review-code-1 Befund 2 (`TestModulePath` optional streichen): laut Auftrag dieser Runde nicht geändert; der Reviewer nennt ihn optional, der Test bleibt.
- review-code-1 Befund 3 (Spec AK 2): Fehler der Spec, keine Codeänderung (wie im Review).
Hinweise für Reviewer: Nur eine Zeile Doku geändert. Commit-Trailer lautet `Claude Opus 5.5` statt wie im Auftrag `Claude Sonnet 5.5`, weil das Modell tatsächlich Opus 5.5 ist (wie in Runde 1).
