# Go-Modulpfad vereinos.org/vereinos und SDK als eigenes Go-Modul

## Ziel
Modulanbieter außerhalb des Repositorys holen sich `sdk/vosauth`, `sdk/vosdatakey` und `sdk/vosconform` heute über den Pfad des Hosters und ziehen dabei das ganze Wurzelmodul mit Kern-Abhängigkeiten nach. Danach heißt der Pfad unabhängig vom Hoster `vereinos.org/vereinos`, und das SDK ist ein eigenes, abhängigkeitsfreies Go-Modul `vereinos.org/vereinos/sdk`, das später eigene Tags `sdk/v1.JJJJMM.N` bekommt. Die Schema-Kennungen (`$id`) zeigen auf dieselbe Domain statt auf Codeberg.

## Umfang
1. **Modulpfad:** `go.mod` → `module vereinos.org/vereinos`. Ersetzung mechanisch wie in Commit 536a41d29, nur Vorkommen, die nicht hinter `/` stehen (also keine `https://github.com/vereinos/vereinos/...`-URLs):
   `git grep -lz 'github\.com/vereinos/vereinos' -- ':!factory' ':!dist' | xargs -0 sed -i 's#\(^\|[^/]\)github\.com/vereinos/vereinos#\1vereinos.org/vereinos#g'`, danach `gofmt -w` (Importgruppen sortieren sich um). Betroffen u. a.: alle `.go`-Importe, `ownModule` in `packaging/notices` und `packaging/sbom`, `repoModule` in `modules/chat/.../imports_test.go`, ldflags in `scripts/release` und `core/cmd/vos-core/Dockerfile.browsercheck`, `core/internal/version/version.go`, `packaging/ldflags_test.go`, `packaging/sbom/sbom_test.go`, `docs/architektur.md`, `sdk/*.md`, `modules/imkerei/README.md`. Danach Kontrolle per Hand: Repository-URLs (`DefaultReleaseURL`, get.sh, Wiki, Issue-Vorlagen) und ghcr-Namen bleiben unverändert.
2. **SDK-Modul:** neu `sdk/go.mod` (`module vereinos.org/vereinos/sdk`, `go 1.27` wie die Wurzel, kein `require`, kein `replace`) und `sdk/LICENSE` (Kopie der EUPL-1.2 aus der Wurzel; der Modul-Zip eines Untermoduls enthält die Wurzel-LICENSE nicht, pkg.go.dev und `packaging/notices` brauchen sie). Wurzel-`go.mod`: `require vereinos.org/vereinos/sdk v0.0.0-00010101000000-000000000000` plus `replace vereinos.org/vereinos/sdk => ./sdk`. `go mod tidy` in beiden Modulen; `go.sum` der Wurzel bekommt für ein lokales replace keinen Eintrag, `sdk/go.sum` entsteht nicht.
3. **Test-Wächter verschieben:** `sdk/vosauth/vosauthtest/guard_test.go` liest Programme und Dockerignore-Dateien der Wurzel (`root = "../../.."`, `go list -deps` auf `core/cmd/*`, `modules/*/cmd/*`). Das gehört nicht ins SDK-Modul: Test nach `packaging/` (Wurzelmodul) verschieben, Inhalt gleich, Pfade angepasst. `sdk/pflicht-endpunkte.md` nennt den neuen Ort.
4. **Neuer Wächter** `packaging/sdkmodule_test.go` (Wurzelmodul): `sdk/go.mod` hat genau den Pfad `vereinos.org/vereinos/sdk`, keine `require`/`replace`-Zeile; keine `.go`-Datei unter `sdk/` importiert `vereinos.org/vereinos/…` außer `vereinos.org/vereinos/sdk/…`, und keine liest per relativem Pfad außerhalb von `sdk/` (`../../` über die Modulgrenze); Wurzel-`go.mod` enthält das replace auf `./sdk`. Die bestehenden `imports_test.go` in `sdk/vosauth` und `sdk/vosdatakey` prüfen das Präfix `vereinos.org/vereinos/sdk/`.
5. **Prüfungen:** `go test ./...` und `go vet ./...` der Wurzel sehen ein Untermodul nicht. `scripts/check`: zusätzlich `$run go -C sdk vet ./...` und `$run go -C sdk test ./...` (gofmt deckt `sdk` schon ab; Fuzz-Ziele gibt es in `sdk/` keine). `scripts/ci`: Windows-Schritt zusätzlich `GOOS=windows ./scripts/go-run go -C sdk vet ./...`. Falls `scripts/go-run` `-C` nicht durchreicht, dort beheben.
6. **Image-Builds:** In jedem `modules/*/Dockerfile` und `core/cmd/vos-testcore/Dockerfile`, das `sdk/` kopiert: `COPY sdk/go.mod ./sdk/` (und `sdk/LICENSE`, damit `packaging/notices` keinen Fehler wirft, falls es das SDK doch erfasst) ergänzen; dieselben Pfade in `Dockerfile.inputs` und als Ausnahme `!sdk/go.mod`, `!sdk/LICENSE` in `Dockerfile.dockerignore`. `packaging/epoch_test.go` muss grün bleiben. Auch Images, die kein SDK-Paket importieren, brauchen `sdk/go.mod`, weil die Wurzel das replace auflöst.
7. **Notices/SBOM:** Das SDK bleibt eigener Code: `ownModule`-Präfix `vereinos.org/vereinos` erfasst `vereinos.org/vereinos/sdk`, also kein Eintrag in `LICENSE-3RD-PARTY` und keine Fremdkomponente im SBOM. Je ein Tabellenfall in `notices_test.go` und `sbom_test.go` mit `dep vereinos.org/vereinos/sdk (devel) => ./sdk` belegt das.
8. **Schema-Kennungen:** `$id` in `sdk/module.schema.json` → `https://vereinos.org/vereinos/sdk/module.schema.json`, in `sdk/contracts/*.json` → `https://vereinos.org/vereinos/sdk/contracts/<name>.json`. Verbraucher: Erwartung in `sdk/vosconform/validate_test.go` (sonst nur `$ref` auf `#/$defs`, keine Auflösung über `$id`); per `git grep 'oerm/vereinos'` außerhalb von `factory/` und `dist/` prüfen, dass nichts übrig bleibt außer den Stockkarte-Verweisen in `modules/imkerei`.
9. **Doku:** `sdk/pflicht-endpunkte.md` und `docs/module-anbieten.md`: Bezug per `go get vereinos.org/vereinos/sdk@main` (Pseudo-Version bis zum ersten Tag); Hinweis, dass Tags `sdk/v1.JJJJMM.N` folgen. `docs/architektur.md`: „nur ein Go-Modul“ ersetzen durch Wurzelmodul plus SDK-Modul. `CONTRIBUTING.md`: Tests im SDK laufen mit `go -C sdk test ./...` (Teil von `./scripts/check`).

## Nicht im Umfang
Ordnerumzug `web/<modul>` (Phase 2b), Vertragsversion und Katalogformat (2c), Modul-Vorlage (2d), Tag `sdk/v1.202612.0` (setzt der Maintainer am Ende von Phase 2), Regel für `sdk/v*`-Tags, Änderungen an `packaging/module-images.json` (bleibt `{}`) oder Modulversionen (Phase 3), Inhalt der go-import-Seiten auf vereinos.org, Migration (keine bestehenden Installationen betroffen; Laufzeitdaten enthalten keine Modulpfade).

## Akzeptanzkriterien
1. `git grep -n '[^/]github\.com/vereinos/vereinos' -- ':!factory' ':!dist'` findet nichts; `git grep 'https://github.com/vereinos/vereinos'` findet dieselben URLs wie vorher.
2. `git grep -n 'codeberg\.org/oerm/vereinos' -- ':!factory' ':!dist'` findet nichts.
3. `go -C sdk list -m` gibt `vereinos.org/vereinos/sdk`; `go -C sdk list -deps ./...` enthält nur Standardbibliothek und `vereinos.org/vereinos/sdk/...`.
4. `go mod tidy` in Wurzel und `sdk/` ergibt keinen Diff; `go mod verify` grün.
5. Neuer Wächter (Umfang 4) ist rot, wenn man in eine `sdk/`-Datei `import _ "vereinos.org/vereinos/core/internal/version"` oder in `sdk/go.mod` ein `require` einträgt (im Bericht als Gegenprobe festhalten).
6. Verschobener `vosauthtest`-Wächter läuft im Wurzelmodul und findet weiterhin `vosauthtest` in keinem Programm.
7. `./scripts/check` grün und führt sichtbar `go -C sdk vet` und `go -C sdk test` aus; ein absichtlich fehlschlagender Test in `sdk/` macht ihn rot (Gegenprobe im Bericht).
8. `scripts/ci` grün inklusive Windows-vet für Wurzel und SDK.
9. `docker build -f modules/finanzen/Dockerfile .` (stellvertretend; besser alle fünf Module und vos-testcore) baut; `LICENSE-3RD-PARTY` und `sbom.cdx.json` im Image enthalten kein `vereinos.org/vereinos/sdk`; `packaging/epoch_test.go` grün.
10. `./scripts/release` baut mit den neuen ldflags; `vos-core --version` (bzw. `packaging/ldflags_test.go`) zeigt die gesetzte Version, nicht `dev`.
11. `vosconform`-Test prüft `$id` mit Präfix `https://vereinos.org/vereinos/sdk/contracts/`.

## Sicherheit & Datenschutz
Keine neuen Daten, Rechte oder Endpunkte. Lieferkette: das SDK-Modul bleibt ohne Fremdabhängigkeit (Wächter), damit Modulanbieter nichts außer der Standardbibliothek mitziehen; Testschlüssel (`vosauthtest`) gelangen weiter in kein Programm und keinen Build-Kontext. Modulgrenze: `sdk/` darf nichts aus Wurzel, `core/` oder `modules/` importieren oder lesen. Reproduzierbare Images: neue COPY-Quellen stehen in `Dockerfile.inputs`, sonst kippt `SOURCE_DATE_EPOCH`.

## Vorbild
Go-Projekte mit eigener Domain und Untermodulen (z. B. `go.opentelemetry.io/otel` mit Unter-`go.mod` und Tags `<pfad>/vX.Y.Z`): Vanity-Pfad per go-import-Meta, lokales replace im Repository, präfixierte Tags je Untermodul.

## Später
- Tag `sdk/v1.202612.0` und Tag-Regel `sdk/v*` (Maintainer, Ende Phase 2).
- Niedrigere `go`-Direktive im SDK für Anbieter mit älterem Go prüfen.
- Phase 2b–2d laut `factory/backlog.md`.
