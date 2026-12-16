# Go-Modulpfad auf github.com/vereinos/vereinos

## Ziel
`go.mod` heißt noch `codeberg.org/oerm/vereinos`. Das Repo dort ist archiviert und privat, und der Go-Proxy antwortet mit 404. Deshalb können Modulanbieter `sdk/vosauth`, `sdk/vosdatakey` und `sdk/vosconform` nicht einbinden, obwohl unsere Doku genau das empfiehlt. Danach heißt das Modul `github.com/vereinos/vereinos`, wie das öffentliche Repo, und fremde Go-Module können die SDK-Pakete per `go get` beziehen.

## Umfang
Annahmen: Der Pfad wird zur Laufzeit nirgends gespeichert oder signiert. Gezielt geprüft wurden Krypto-Domänen, HKDF-Infos, Namensräume, Migrationen, User-Agent, Katalog und Signatur-Namensraum, und keiner dieser Werte enthält den Pfad. `version.go` liest per `debug.ReadBuildInfo` nur `vcs.*` und nicht `Main.Path`. Laufzeitwirkung hat der Pfad nur an zwei Stellen: in `-X` der ldflags und in den Konstanten `ownModule` in `packaging/notices` und `packaging/sbom`.

**Commit 1: mechanisch, per Skript (Befehl in der Commit-Nachricht):**
- Ersetzt wird `codeberg.org/oerm/vereinos` → `github.com/vereinos/vereinos`, und zwar nur dort, wo **kein `//` direkt davor steht** (also kein URL-Teil): `sed -i 's#\(^\|[^/]\)codeberg\.org/oerm/vereinos#\1github.com/vereinos/vereinos#g'`. Das gilt für alle Treffer von `git grep -l` **außer** `factory/`.
- Damit erfasst: `go.mod` und alle Importe in `core/`, `modules/`, `sdk/`, `packaging/`, `docs/` (Go). Dazu die Präfix-Konstanten in Tests (`sdk/vosauth/imports_test.go`, `modules/chat/cmd/vos-chat/imports_test.go`, `modules/*/cmd/*/main_test.go`, `core/internal/supervisor/imports_test.go`, `core/internal/members/departments_test.go`), die `go build <pfad>` in den Integrationstests, `ownModule` und die Testdaten in `packaging/notices` und `packaging/sbom` sowie die ldflags in `scripts/release:249` und `core/cmd/vos-core/Dockerfile.browsercheck:41`. Ebenso die Kommentare in `core/internal/version/version.go`, `docs/architektur.md:121`, `sdk/pflicht-endpunkte.md:46`, `sdk/datenschluessel.md:43` und `modules/imkerei/README.md:24`.
- Danach `./scripts/go-run gofmt -w core sdk modules packaging docs scripts`. gofmt sortiert die Importe innerhalb jedes Blocks neu, die Gruppen bleiben, wie sie sind. `go.sum` ändert sich nicht, denn das eigene Modul steht nicht darin. `go mod tidy` darf keinen Unterschied ergeben.

**Commit 2: Nacharbeit, von Hand:**
- Neuer Test `packaging/ldflags_test.go`: Er liest die `module`-Zeile aus `go.mod` und verlangt, dass `scripts/release` und `core/cmd/vos-core/Dockerfile.browsercheck` genau `-X <modul>/core/internal/version.Version=` enthalten. Warum: Ein `-X` mit falschem Pfad ignoriert Go stillschweigend. Ein Release meldet dann `dev`, und `vos-upgrade` vergleicht falsche Versionen.
- `sdk/pflicht-endpunkte.md` beim Paket `vosauth` bekommt einen Satz zum Beziehen: `go get github.com/vereinos/vereinos/sdk/vosauth@main` oder `@<commit>`. Die Tags `vYYYY.M.N` sind **keine** gültigen Go-Modulversionen, weil Hauptversion 2026 ohne `/v2026` im Pfad nicht geht. Go nimmt deshalb eine Pseudo-Version.

**Bleibt bewusst unverändert, mit Grund:**
- `factory/` (Jobs, `board.json`, `backlog.md`, `stand.md`, sonstige `*.md`): Das ist Archiv und Historie. Die Backlog-Zeile pflegt der Orchestrator.
- `"$id": "https://codeberg.org/oerm/vereinos/sdk/…"` in `sdk/contracts/*.json` und `sdk/module.schema.json` sowie die erwartete `$id` in `sdk/vosconform/validate_test.go`. Grund: `$id` ist die Kennung veröffentlichter v1-Verträge und kein Link, und für diese Verträge gilt „nur additiv“ (`docs/versionen.md`). `vosconform` löst nur `#/$defs/…` auf, Laufzeitwirkung gibt es also keine. Zusätzlich hätte `https://github.com/vereinos/vereinos/sdk/…` auch keine auflösbare Adresse. Die Regel „kein `//` davor“ lässt diese Stellen von selbst aus.
- Weitere Codeberg-Erwähnungen, die nichts mit dem Modulpfad zu tun haben: Codeberg Translate (lebender Dienst), `.forgejo/workflows/check.yml` (CI-Umzug ist ein eigener Auftrag), Stockkarte-Herkunft in `modules/imkerei/NOTICE` und `README.md` (Lizenzherkunft), „Codeberg #46“ in `docs/abnahme-debian-vm.md` (historischer Verweis) sowie Testdaten wie `codeberg.org/x/y`, `codeberg.org/acme/…` und der Wiki-Test.
- `dist/` und bereits signierte Dateien.

**Modulversionen:** Alle fünf Module stehen auf `2026.12.0`. Veröffentlicht sind nur Versionen 2026.11.x, das zeigen die Pins von v2026.12.5. `packaging/module-images.json` ist `{}`, und `unreleased-modules` ist leer. `go.mod` ist Bau-Eingabe aller fünf Module, und mit `-trimpath` ändert der Pfad die Digests. Weil 2026.12.0 noch nicht erschienen ist, ist **keine weitere Erhöhung** nötig: `epoch_test` und `pins_test` prüfen nur die Inputs-Listen und Pins, nicht die Historie der Versionen. Den Abbruch bei schon veröffentlichter Version macht erst `scripts/release` gegen die Registry. Die `SOURCE_DATE_EPOCH` der Module rückt auf diesen Commit.

## Nicht im Umfang
Vanity-Pfad auf `vereinos.org` (go-import-Antwort), eigenes `go.mod` für `sdk/` mit semver-Tags, neue `$id` für Verträge, CI auf GitHub Actions, Codeberg-Projekt entfernen.

## Akzeptanzkriterien
1. `./scripts/check` ist grün, gofmt, vet, Go-Tests, Manifeste und Oberfläche eingeschlossen.
2. `git grep -n 'codeberg.org/oerm/vereinos' -- '*.go' go.mod go.sum scripts packaging 'Dockerfile*' '**/Dockerfile*'` findet nichts. Die übrigen Treffer von `git grep codeberg.org/oerm/vereinos -- ':!factory'` sind nur die `$id`-Zeilen in `sdk/contracts/*.json`, `sdk/module.schema.json` und `sdk/vosconform/validate_test.go`.
3. `./scripts/go-run go mod tidy` lässt `go.mod` und `go.sum` unverändert.
4. Der neue ldflags-Test schlägt fehl, wenn in `scripts/release` der alte Pfad steht (einmal von Hand gegengeprüft), und ist mit dem neuen Pfad grün.
5. `git diff --stat main` von Commit 1 enthält nur Ersetzungen und von gofmt umsortierte Importzeilen: Unter `git diff --word-diff` ist jede Änderung ein Tausch des Pfads.
6. Keine Datei unter `factory/` und `dist/` ist geändert, keine `module.json`-Version ist geändert.
7. **Erst nach dem Push (Schritt für den Orchestrator bzw. Maintainer):** In einem leeren Ordner außerhalb des Repos `go mod init example.com/probe` ausführen, dann ein `main.go`, das `github.com/vereinos/vereinos/sdk/vosauth` und `…/sdk/vosdatakey` importiert, danach `go get github.com/vereinos/vereinos/sdk/vosauth@main && go build ./...`. Das muss gelingen, notfalls mit `GOPROXY=direct`, solange der Proxy noch 404 zwischenspeichert. Optional: `docker buildx imagetools inspect ghcr.io/vereinos/vereinos-chat:2026.12.0` schlägt fehl, die Version ist also wirklich unveröffentlicht.

## Sicherheit & Datenschutz
- Personenbezogene Daten sind nicht betroffen. Es gibt keine Änderung an Rechten, Verträgen, Krypto oder persistierten Daten.
- Lieferkette: Der neue Pfad muss dem öffentlichen Repo entsprechen, das wir kontrollieren (`github.com/vereinos`). Sonst könnte jemand unter dem Namen fremden Code ausliefern. Es kommt keine neue Abhängigkeit hinzu.
- Installierte Server (2026.12.5) sind nicht betroffen, denn die Binärdateien sind fertig gebaut, und der Supervisor pinnt nach Digest. Das nächste Paket (2027.4.0) und die nächsten Modul-Images tragen den neuen Pfad in Buildinfo und SBOM. Ältere SBOMs bleiben gültig.
- Module anderer Anbieter: Sie konnten den alten Pfad nie beziehen, es bricht also nichts. Ab jetzt gilt der neue Pfad mit Pseudo-Version.
- Modulgrenzen: Die Präfixprüfungen in den Import-Tests bleiben inhaltlich gleich, sie bekommen nur den neuen Präfix.
- Prüfer: **security** und **code**. ux/ui werden nicht gebraucht: `core/cmd/vos` ändert sich nur bei Importen, es gibt keine Texte, Ausgaben oder Oberflächen, und `web/` und `docs/hilfe` sind unberührt.

## Später
- Vanity-Pfad `vereinos.org/…` mit go-import-Antwort, stabil bei künftigen Umzügen.
- SDK als eigenes Go-Modul mit semver-Tags (`sdk/vX.Y.Z`), damit Anbieter nicht auf Pseudo-Versionen angewiesen sind.
- `$id` der Verträge auf eine auflösbare Projektadresse umstellen, mit einer neuen Vertragsversion oder per Entscheidung im Halbjahres-Release.
