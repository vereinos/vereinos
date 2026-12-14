# Lieferkette Teil b: SBOM (CycloneDX) und Signatur je Release

## Ziel
Der CRA verlangt eine SBOM je Produkt, und wer ein Release lädt, kann heute nur kaputte Downloads erkennen, keinen manipulierten Server (docs/installation.md sagt das offen). Danach liegt jedem Release je Programm eine reproduzierbare CycloneDX-SBOM bei, jedes Modul-Image trägt seine SBOM in sich, und `SHA256SUMS` ist mit dem Release-Schlüssel des Maintainers signiert und mit `ssh-keygen -Y verify` prüfbar. Teil a (Lizenzhinweise, Digests) ist gemergt (sbom-release-09c8).

## Umfang
- **Generator `packaging/sbom/`** (Go, nur Standardbibliothek, `package main`, Build-Werkzeug, nicht ausgeliefert; eigener Befehl neben `packaging/notices`, kleine Doppelung beim Lesen von `pnpm list` ist in Ordnung):
  - `go run ./packaging/sbom -name <programm> -version <v> -time <unix> [go <binary>...] [npm <pnpm-list.json> -lock <pnpm-lock.yaml>]`, Ausgabe CycloneDX **1.6 JSON** auf stdout.
  - Go-Teil: `go version -m <binary>` (Text) je Binary; `mod`, `dep` und `=>` (replace) auswerten, eigenes Modul `codeberg.org/oerm/vereinos` wird `metadata.component`, nicht Komponente. Mehrere Binaries (amd64 + arm64) werden vereinigt (gleicher Pfad+Version = eine Komponente). Komponente: `type: library`, `name`, `version`, `purl` `pkg:golang/<pfad>@<version>`, `h1:`-Hash als `properties` (`{"name":"go:h1","value":"h1:…"}`; er ist kein Datei-Hash und gehört nicht in `hashes`). Dazu die Standardbibliothek als `pkg:golang/stdlib@<go-version>` aus der ersten Zeile.
  - npm-Teil: Pakete aus `pnpm list --prod --json --depth Infinity` (wie Teil a, `@vereinos/*` übersprungen), `purl` `pkg:npm/<name>@<version>` (Scope `@` als `%40`), `licenses` aus dem Feld `license` der `package.json` (sonst weglassen), `hashes` SHA-512 (hex) aus `integrity` im `pnpm-lock.yaml` (zeilenweiser Leser für Lockfile v9, Abschnitt `packages:`, kein YAML-Paket); fehlt die Integrität, Komponente ohne `hashes`.
  - `metadata`: `timestamp` aus `-time` (RFC 3339 UTC, im Release = `SOURCE_DATE_EPOCH`), `component` (`type: application`, Name, Version, `purl` `pkg:generic/vereinos/<programm>@<v>`), `tools` = `packaging/sbom`. Kein `serialNumber` (wäre Zufall). `dependencies`: das Programm hängt flach von allen Komponenten ab (`go version -m` kennt keinen Graphen). Komponenten nach purl sortiert, `bom-ref` = purl, JSON mit festen Einrückungen → byte-gleich bei gleichem Commit.
  - Fehler (Binary ohne Build-Info, kaputtes JSON) → Exit 1; falscher Aufruf → Exit 2.
- **Release (`scripts/release`):** im Go-Schritt nach dem Bau je Programm `vos-core.cdx.json` (Go aus `.bin/amd64` + `.bin/arm64`, dazu npm wie bei LICENSE-3RD-PARTY für die eingebaute Oberfläche), `vos.cdx.json`, `vos-supervisor.cdx.json` (nur Go) nach `dist/<version>/`; alle drei in `SHA256SUMS`. Am Ende Hinweis „signieren: scripts/release-sign <version>“.
- **Modul-Images (Entscheidung: SBOM im Image unter `/sbom.cdx.json`):** chat und imkerei erzeugen sie im Build-Stage genau wie `/LICENSE-3RD-PARTY` (`go version -m /out/vos-<id>` + npm-Liste + Lockfile), `ARG VERSION=dev` für die Version. Begründung: derselbe Weg wie Teil a, kein zweiter Verteilweg (OCI-Referrer/Registry-Anhänge brauchen Fremdwerkzeug wie oras/cosign), die SBOM ist durch den Image-Digest mit abgesichert und bleibt beim Image, wohin es auch kopiert wird; der CRA verlangt die SBOM in der technischen Dokumentation, nicht als eigene Datei im Netz. `docker cp` holt sie heraus.
- **Signatur:**
  - `packaging/allowed_signers` (neu): Kopfkommentar (Format, Namensraum, wie der Maintainer seine Zeile einträgt), anfangs **ohne** Schlüsselzeile. Format je Zeile: `release@vereinos namespaces="vereinos-release" ssh-ed25519 AAAA… [kommentar]`. Den echten Schlüssel trägt der Orchestrator nach.
  - `scripts/release-sign <version> [schlüssel]` (POSIX sh, in die Shell-Liste von `scripts/check`): Schlüssel Standard `~/.ssh/vereinos-release`; ist es eine `.pub`-Datei, signiert `ssh-keygen` über den ssh-agent. Prüft: `dist/<version>/SHA256SUMS` da; `ssh-keygen` kann `-Y` (sonst Meldung „OpenSSH 8.1 or newer needed“); öffentlicher Schlüssel (`<schlüssel>.pub` bzw. die `.pub` selbst) steht in `allowed_signers` – sonst Abbruch mit Fingerabdruck und Hinweis, die Zeile per Pull Request einzutragen (auch bei leerer Datei). Dann `ssh-keygen -Y sign -f <schlüssel> -n vereinos-release SHA256SUMS` → `SHA256SUMS.sig` und sofort `ssh-keygen -Y verify -f allowed_signers -I release@vereinos -n vereinos-release -s SHA256SUMS.sig < SHA256SUMS`. Passphrase fragt `ssh-keygen` selbst. Für Tests: `VOS_RELEASE_DIR` (statt `dist/<version>`) und `VOS_ALLOWED_SIGNERS` überschreibbar. `scripts/release` bleibt ohne Schlüssel; `SHA256SUMS` ändert sich durch das Signieren nicht.
- **Doku:** `docs/installation.md`: Release-Inhalt (SBOMs, `SHA256SUMS.sig`), Schritt „Signatur prüfen“ vor `sha256sum -c` mit `allowed_signers` aus dem Repo am Tag `v<version>` und Abgleich des Fingerabdrucks (steht auch in `SECURITY.md`, sobald der Schlüssel da ist), ehrlicher Hinweis zum Vertrauensanker; Maintainer-Abschnitt „Signieren“; Absatz „Was die Prüfsumme schützt“ aktualisieren. `packaging/install.sh`: nur Kommentar/Usage anpassen (prüft die Signatur nicht selbst – es kommt vom selben Server). `docs/architektur.md` Abschnitt 9 unverändert. Keine Migration.

## Nicht im Umfang
- Signierte Modul-Images, SBOM als OCI-Anhang, Upload auf Codeberg, APT-Repository.
- Lizenzerkennung für Go-Module (SPDX) in der SBOM, Abhängigkeitsgraph statt flacher Liste, VEX/Schwachstellen.
- `allowed_signers` im .deb, Prüfung von Updates gegen den installierten Schlüssel.
- Erzeugen des echten Release-Schlüssels (macht der Maintainer).

## Akzeptanzkriterien
1. Tabellengetriebene Tests für `packaging/sbom` mit Fixture-Texten von `go version -m` (inkl. `=>`-Replace und zwei Architekturen mit unterschiedlichen Deps), `pnpm list`-JSON und Lockfile-Ausschnitt: richtige purls (auch `%40scope`), `go:h1`-Property, SHA-512-hex aus `integrity`, eigenes Modul und `@vereinos/*` nicht als Komponente, stabile Sortierung, zwei Läufe byte-gleich, `bomFormat`/`specVersion` `CycloneDX`/`1.6`.
2. Ein Test baut `./core/cmd/vos` in ein Temp-Verzeichnis und erzeugt dessen SBOM: enthält `pkg:golang/stdlib@…` und alle Module aus `go list -m all`, die im Binary stecken (mindestens die aus `go version -m`).
3. `./scripts/release 2026.11.0` legt die drei `*.cdx.json` an, sie stehen in `SHA256SUMS`; `vos-core.cdx.json` enthält `pkg:npm/react@…` mit SHA-512 und `pkg:golang/modernc.org/sqlite@…`. Zwei Läufe auf demselben Commit: identische `SHA256SUMS`.
4. `docker build -f modules/chat/Dockerfile .` (und Imkerei): `/sbom.cdx.json` im Image, gültiges JSON mit `metadata.component.name` `vos-chat` bzw. `vos-imkerei`.
5. Go-Test für `packaging/allowed_signers`: jede Nicht-Kommentarzeile hat Principal, `namespaces="vereinos-release"`, Typ `ssh-ed25519` und gültiges Base64; leere Datei (nur Kommentare) besteht.
6. Go-Test für `scripts/release-sign` (übersprungen ohne `ssh-keygen`/`sh`): Wegwerf-Ed25519-Schlüssel ohne Passphrase zur Laufzeit in `t.TempDir()`, eigene `allowed_signers` und Release-Ordner über die Umgebungsvariablen: signiert, `SHA256SUMS.sig` besteht `ssh-keygen -Y verify`; geänderte `SHA256SUMS` fällt durch; fremder Schlüssel bzw. leere `allowed_signers` → Exit ≠ 0 mit Meldung, keine `.sig` angelegt; fehlender Release-Ordner → Exit 2.
7. `./scripts/check` grün (gofmt, vet, Tests, Shell-Prüfung inkl. `scripts/release-sign`, Digest-Wächter).

## Sicherheit & Datenschutz
- Keine personenbezogenen Daten. Kein neues Fremdwerkzeug und keine neue Go-Abhängigkeit: Standardbibliothek, `go version -m`, `pnpm list`, OpenSSH.
- Privater Schlüssel verlässt nie den Rechner des Maintainers; das Skript liest ihn nicht, gibt ihn nicht aus, legt keine Kopie an, setzt keine Passphrase per Argument. Tests nutzen nur Wegwerf-Schlüssel im Temp-Verzeichnis, nie `~/.ssh`.
- Namensraum `vereinos-release` verhindert, dass eine Git- oder Login-Signatur mit demselben Schlüssel als Release-Signatur durchgeht; `allowed_signers` beschränkt den Schlüssel auf diesen Namensraum.
- Vertrauensanker ist `allowed_signers` aus Git (Historie, Review), nicht eine Datei neben dem Download.

## Vorbild
OpenSSH-Signaturen wie bei signierten Git-Commits (`gpg.format=ssh`, `allowed_signers`); CycloneDX-Aufbau wie `cyclonedx-gomod`/`syft` (purl, `go:`-Properties), nur die Idee übernommen.

## Später
- `allowed_signers` ins .deb und `install.sh`/Updates prüfen dagegen; Fingerabdruck in `SECURITY.md` und README, sobald der Schlüssel existiert.
- Signierte Modul-Images und Digest-Pins im Katalog (#20); SBOM als OCI-Referrer.
- SPDX-Lizenzen der Go-Module in der SBOM, echter Abhängigkeitsgraph aus `go mod graph`/Lockfile.
