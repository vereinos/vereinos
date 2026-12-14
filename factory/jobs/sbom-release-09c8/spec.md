# Lieferkette Teil a: Lizenzhinweise der Fremdteile und Build-Images per Digest

## Ziel
Wer ein VereinOS-Release (.deb) oder ein Modul-Image weitergibt, verbreitet fremden Code (Go-Module wie modernc.org/sqlite/libc, npm-Pakete der Oberfläche). Heute fehlen deren Lizenztexte; MIT/BSD/Apache verlangen sie aber. Danach liegt jedem Release und jedem Image eine vollständige, reproduzierbar erzeugte `LICENSE-3RD-PARTY` bei, und kein Build zieht mehr ein Image über einen verschiebbaren Tag. Das ist Teil a von #30; SBOM und Signatur folgen als Teil b.

## Umfang
- **Generator `packaging/notices/`** (Go, nur Standardbibliothek, `package main`, nicht ausgeliefert):
  - `go run ./packaging/notices go <pkg>...` ruft `go list -deps -json <pkg>...` auf, nimmt jedes Fremdmodul (nicht `codeberg.org/oerm/vereinos`) mit Pfad, Version und Verzeichnis im Modul-Cache und hängt alle Dateien im Modul-Wurzelverzeichnis an, deren Name (ohne Groß/Klein) mit `LICENSE`, `LICENCE`, `COPYING`, `NOTICE` oder `PATENTS` beginnt – damit auch `LICENSE-3RD-PARTY.md` von modernc.org/libc und modernc.org/sqlite. Dazu die Lizenz der Go-Standardbibliothek aus `$(go env GOROOT)/LICENSE`.
  - `… npm <list.json>` liest die Ausgabe von `pnpm list --prod --json --depth Infinity --filter <paket>` (Felder `path`, `version`, Abhängigkeiten rekursiv), überspringt Workspace-Pakete (`@vereinos/*`) und hängt deren Lizenzdateien nach derselben Regel an.
  - Ausgabe auf stdout: Klartext, je Komponente ein Kopf `== <name> <version> (go|npm)` und die Dateien mit Namen; nach Name und Version sortiert, ohne Zeitstempel und Pfade des Rechners → byte-gleich bei gleichem Commit.
  - Komponente ohne Lizenzdatei → Exit 1 mit Name und Version auf stderr (keine stille Lücke). Bewusste Ausnahmen nur in `packaging/notices/exceptions.txt` (Name, Lizenz, Begründung, Fundstelle des Texts); anfangs leer, wenn alles gefunden wird.
- **Release (`scripts/release`):** im Node-Schritt `pnpm list …` für `@vereinos/app` in eine Datei; im Go-Schritt Generator für `./core/cmd/vos-core ./core/cmd/vos ./core/cmd/vos-supervisor` plus npm-Teil → `dist/<version>/LICENSE-3RD-PARTY`, in `SHA256SUMS` aufgenommen. `packaging/build-deb` legt sie zusätzlich nach `/usr/share/doc/vereinos/LICENSE-3RD-PARTY` und verweist im `Comment:` von `copyright` darauf (lintian bleibt grün).
- **Modul-Images:** `modules/chat/Dockerfile` und `modules/imkerei/Dockerfile` erzeugen im Build-Stage dieselbe Datei für ihr Programm und ihre Oberfläche (`@vereinos/chat` bzw. `@vereinos/imkerei`) und kopieren sie nach `/LICENSE-3RD-PARTY`; `Dockerfile.dockerignore` lässt `packaging/notices` durch. Chat bekommt wie Imkerei `/LICENSE` und ein `modules/chat/NOTICE` (nur Kopf: EUPL, keine übernommene Vorlage).
- **Digests überall:** `scripts/go-run` nutzt `golang:1-alpine@sha256:…` (derselbe Digest wie in `modules/imkerei/Dockerfile`, Kommentar mit Stand und Update-Weg wie in den Dockerfiles). Alle `FROM`-Zeilen und Image-Konstanten in `scripts/`, `modules/*/Dockerfile`, `web/e2e/Dockerfile` und `core/internal/supervisor` tragen einen Digest (fehlende nachziehen).
- **Wächter:** Go-Test in `packaging/` (läuft in `./scripts/check`) durchsucht diese Dateien nach Image-Referenzen (`FROM`, `*_IMAGE=`, `docker run … <image>`) und schlägt fehl, wenn eine ohne `@sha256:` vorkommt (Ausnahme: `scratch`, Stage-Namen).
- **Doku:** `docs/installation.md` (Release-Inhalt, Lizenzhinweise, Signatur/SBOM weiter offen), `CONTRIBUTING.md` (wie man einen Digest aktualisiert, gilt jetzt auch für go-run). Keine Migration.

## Nicht im Umfang
- SBOM (CycloneDX) und Signatur von `SHA256SUMS` – Teil b, siehe „Später“.
- Lizenz-Kompatibilitätsprüfung (Allowlist der Lizenzen) und SPDX-Erkennung.
- Image-Signaturen, Upload auf Codeberg, APT-Repository.
- Lizenzen von Debian-Paketen der Laufzeit (kommen über apt mit eigener `copyright`).

## Akzeptanzkriterien
1. Tabellengetriebene Tests für den Generator mit Test-Modulverzeichnissen: findet `LICENSE`, `LICENSE-3RD-PARTY.md`, `COPYING`, `NOTICE`; ignoriert eigene Module und `@vereinos/*`; sortiert stabil; fehlende Lizenz → Exit 1 mit Namen; Ausnahme aus `exceptions.txt` wird übernommen.
2. `go run ./packaging/notices go ./core/cmd/vos-core` enthält Abschnitte für modernc.org/sqlite und modernc.org/libc samt deren `LICENSE-3RD-PARTY*`-Inhalt sowie die Go-Lizenz.
3. `./scripts/release 2026.11.0` legt `dist/2026.11.0/LICENSE-3RD-PARTY` an, sie steht in `SHA256SUMS`, enthält react (npm) und golang.org/x/crypto (go); das amd64-.deb enthält `/usr/share/doc/vereinos/LICENSE-3RD-PARTY`; lintian ohne neue Overrides grün.
4. Zwei Release-Läufe auf demselben Commit ergeben identische `SHA256SUMS` (Reproduzierbarkeit bleibt).
5. `docker build -f modules/chat/Dockerfile .` und dasselbe für Imkerei: Image enthält `/LICENSE`, `/NOTICE`, `/LICENSE-3RD-PARTY` (prüfbar mit `docker create` + `docker cp`).
6. `scripts/go-run` ohne lokales Go startet `golang:1-alpine@sha256:…`; `./scripts/check` bleibt grün.
7. Wächter-Test: eine eingefügte Zeile `FROM node:22` in einem Test-Fixture lässt ihn fehlschlagen; der echte Baum besteht.

## Sicherheit & Datenschutz
- Keine personenbezogenen Daten; Generator liest nur Modul-Cache und `node_modules`, kein Netzzugriff über das bestehende `pnpm install`/Modul-Download hinaus.
- Keine neue Abhängigkeit, kein neues Fremdwerkzeug: Go-Standardbibliothek, `go list`, `pnpm list` sind schon im Build.
- Generator ist Build-Werkzeug, wird nicht ausgeliefert und nicht von Modulen importiert (Modulgrenze unverändert).
- Digests verhindern, dass ein verschobener Tag unbemerkt anderen Code in Build oder Tests bringt.

## Vorbild
Debian `copyright`/`/usr/share/doc` (Lizenztexte im Paket, haben wir schon) und das Vorgehen von go-licenses/Go-Projekten mit `THIRD_PARTY_NOTICES`: Texte aus dem Modul-Cache sammeln statt pflegen. Wir übernehmen nur die Idee, nicht das Werkzeug (Lieferkette).

## Später
- **Teil b – SBOM:** CycloneDX 1.6 JSON je Release und je Modul-Image, selbst erzeugt ohne Fremdwerkzeug: Go-Teil aus `go version -m` der gebauten Programme (Module, Versionen, `h1:`-Hashes), npm-Teil aus `pnpm list --prod --json` bzw. `pnpm-lock.yaml` (Integrität). Kann den Generator aus Teil a erweitern (`packaging/notices` → `packaging/sbom`). Datei in `SHA256SUMS`.
- **Teil b – Signatur:** `ssh-keygen -Y sign -n vereinos-release` über `SHA256SUMS` → `SHA256SUMS.sig`; `install.sh`/Doku prüfen mit `ssh-keygen -Y verify` und `allowed_signers` im Repo. Begründung: OpenSSH ist auf allen Zielsystemen (auch Git Bash, macOS) schon da, kein neues Werkzeug wie minisign/cosign, kein zentraler Dienst (Sigstore), Schlüssel bleibt beim Menschen (Datei oder ssh-agent, Skript bekommt `VOS_SIGNING_KEY`), Release-Bau bleibt ohne Schlüssel möglich (Signieren als eigener Schritt `scripts/release-sign`).
- Signierte Modul-Images und Digest-Pins im Katalog (#20).
- Lizenz-Allowlist mit Fehlschlag bei unbekannten/copyleft-inkompatiblen Lizenzen.
