## Runde 1
Status: FERTIG
Commits: 1de01b3 Ship third-party licence texts, pin all images by digest
Geändert:
- `packaging/notices/main.go`, `notices.go`: neuer Generator (nur Standardbibliothek, `package main`, nicht ausgeliefert). Aufruf `[-exceptions f] [-platforms os/arch,…] [go <pkg>…] [npm <list.json>…]`, go- und npm-Teil in einem Lauf möglich, eine gemeinsam sortierte Ausgabe. `-platforms` vereinigt `go list -deps` über mehrere GOOS/GOARCH (Release: linux/amd64 und linux/arm64), damit die Datei nicht von der Architektur des Bau-Rechners abhängt. Standardbibliothek als Komponente `std <GOVERSION> (go)` mit derselben Dateiregel auf `GOROOT` (LICENSE, PATENTS).
- `packaging/notices/notices_test.go`: tabellengetriebene Tests mit Test-Modulverzeichnissen (LICENSE, LICENSE-3RD-PARTY.md, COPYING, notice.md, Patents.txt; Verzeichnis `license/` und AUTHORS ignoriert; eigenes Modul und `@vereinos/*` ausgelassen, deren Abhängigkeiten aber drin; Dedupe/stabile Sortierung; fehlende Lizenz → missingError mit Name/Version, keine Ausgabe; Ausnahme übernommen; kaputte exceptions.txt; Aufruffehler). `TestRealTree` läuft mit echtem `go list` auf vos-core (AK 2).
- `packaging/notices/exceptions.txt`: Format-Kopf, keine Einträge (alle 41 Komponenten des Release und alle der Modul-Images haben Lizenzdateien).
- `packaging/digest_test.go`: Wächter. Prüft `scripts/*`, `modules/*/Dockerfile*`, `web/e2e/Dockerfile*` und zusätzlich `core/cmd/*/Dockerfile*` auf `FROM`, `*_IMAGE=`, `docker run … <image>` ohne `@sha256:` (Ausnahme scratch, Stage-Namen, Variablen); in `core/internal/supervisor` die Paket-Konstanten mit „image“ im Namen (ausgewertet, auch zusammengesetzt wie `PostgresImage`) und Registry-Literale mit Tag. Fixture-Tests inkl. `FROM node:22` (AK 7).
- `scripts/go-run`: `GO_IMAGE=golang:1-alpine@sha256:d530cf60…` (derselbe Digest wie Imkerei, lokal per `docker image inspect` bestätigt), Kommentar mit Stand und Update-Weg.
- `scripts/release`: Node-Schritt `pnpm list --prod … --filter @vereinos/app --filter @vereinos/topbar`, Go-Schritt Generator → `LICENSE-3RD-PARTY`, Paket-Schritt kopiert sie nach `dist/<version>/` und nimmt sie in `SHA256SUMS` auf.
- `packaging/build-deb`: neues Argument `<notices>` (jetzt `<version> <arch> <bindir> <notices> <outdir>`), installiert nach `/usr/share/doc/vereinos/LICENSE-3RD-PARTY`, `Comment:` in `copyright` verweist darauf.
- `modules/chat/Dockerfile`, `modules/imkerei/Dockerfile` (+ `.dockerignore`): `pnpm list` in der Node-Stufe, Generator in der Go-Stufe (kopiert dafür `node_modules/.pnpm` aus der Node-Stufe; nur Bau-Cache, das Endimage ist scratch), `/LICENSE-3RD-PARTY` im Image; Chat zusätzlich `/LICENSE` und `/NOTICE`.
- `modules/chat/NOTICE`: nur Kopf (EUPL, keine übernommene Vorlage, Verweis auf /LICENSE-3RD-PARTY).
- `CONTRIBUTING.md`: Abschnitte „Images per Digest“ (Update-Weg, gilt auch für go-run) und „Lizenzhinweise der Fremdteile“, Hinweis für neue Modul-Images. `docs/installation.md`: Release-Inhalt, Lizenzhinweise, Signatur/SBOM weiter offen (Teil b).
Prüfungen: ./scripts/check – grün (gofmt, vet, Tests, Manifeste, shellcheck, web).
- `./scripts/release 2026.11.0` lief (1 min 16 s warm): `LICENSE-3RD-PARTY` in `dist/2026.11.0/` und `SHA256SUMS`, enthält `react 19.3.1 (npm)`, `golang.org/x/crypto v0.57.0 (go)`, modernc.org/sqlite und libc samt `LICENSE-3RD-PARTY.md`, `std go1.27.3`; amd64-.deb enthält `./usr/share/doc/vereinos/LICENSE-3RD-PARTY` (0644); lintian grün, `packaging/lintian-overrides` unverändert. Zweiter Lauf auf demselben Commit: `SHA256SUMS` identisch (AK 3, 4).
- `docker build` Chat und Imkerei erfolgreich; per `docker create` + `docker cp` je `/LICENSE`, `/NOTICE`, `/LICENSE-3RD-PARTY` vorhanden (AK 5). Test-Images und -Container danach entfernt.
- Logs in WT/.cache/ (check.log, release1.log, release2.log, build-*.log).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Wächter für `docker run` ist eine Heuristik: Bild = erstes Positionswort nach den Optionen; Variablen (`"$image_core"`, `$user`) werden nicht geprüft, sondern ihre Zuweisung (`*_IMAGE=`). Lokal gebaute Tags in browsercheck sind Variablen und damit erlaubt.
- `build-deb` hat eine geänderte Signatur (einziger Aufrufer ist `scripts/release`).
- Der Release-npm-Teil nimmt zusätzlich `@vereinos/topbar` (wird ebenfalls nach `core/internal/webui/static` gebaut); heute ohne eigene Abhängigkeiten, schadet nicht.
- Unbenutzte Einträge in exceptions.txt sind kein Fehler, weil Modul-Images nur eine Teilmenge der Pakete haben.
- Das Kopieren von `node_modules/.pnpm` (~230 MB mit devDependencies) in die Go-Stufe der Modul-Images kostet einige Sekunden Bauzeit; `RUN --mount` wäre schneller, braucht aber BuildKit – bewusst die robuste Variante.

## Runde 2
Status: FERTIG
Commits: 63e2edc Pin CI images, catch COPY --from, mount and docker pull
Geändert:
- `.forgejo/workflows/check.yml` – `golang:1.27-alpine` und `node:22-bookworm` mit `@sha256:` gepinnt, Kommentar mit Stand und Herkunft des Digests.
- `packaging/digest_test.go` – Wächter erkennt zusätzlich `image:`-Zeilen (CI), `COPY/ADD --from=<image>`, `RUN --mount=…from=<image>` (Stufen-Namen und -Nummern ausgenommen) sowie `docker [container|image] create|pull`; je ein Fixture plus Gegenfälle; `.forgejo/workflows/*.yml` in `TestImagesPinned` aufgenommen.
- `CONTRIBUTING.md` – Abschnitt „Images per Digest“ nennt die neuen Fälle und die CI, grep-Befehl schließt `.forgejo` ein.
Prüfungen: ./scripts/check – grün (Protokoll WT/.cache/check-runde2.log). Gegenprobe: Digest in check.yml testweise entfernt → `TestImagesPinned` meldet `image without digest`, danach zurückgesetzt.
Review-Punkte:
- security-1 #1 (CI-Images ohne Digest): behoben. Digests verlässlich bestimmt: Die lokalen Images `golang:1.27-alpine` (RepoDigest `d530cf60…`, gleiches Image wie `golang:1-alpine` in scripts/go-run, Go 1.27.3, 2026-10-21) und `node:22-bookworm` (RepoDigest `63538dfe…`, gleich `node:22` in scripts/release) per `docker image inspect`; per `docker buildx imagetools inspect` bestätigt, dass beide Digests in der Registry als Multi-Arch-Index mit linux/amd64 existieren. Bewusst nicht der aktuelle Registry-Stand der Tags (`fa3d5968…` bzw. `7702d8aa…`) – so läuft die CI mit denselben Images wie lokal `./scripts/go-run` und `scripts/release`.
- security-1 #2 (Wächter-Lücken): behoben, mit Fixtures für COPY --from (Image, gepinnt, Stufe/Index), RUN --mount=from (Image, Stufe), docker create, docker pull, docker image pull gepinnt, Workflow-`image:` (offen, gepinnt).
Hinweise für Reviewer: `image:`-Erkennung greift auf jede Zeile, die (nach Einrückung, optional `- `) mit `image:` beginnt – in Skripten/Dockerfiles kommt das nicht vor. Werte mit `$` (z. B. `${{ … }}`) werden wie bei `*_IMAGE=` übersprungen.
