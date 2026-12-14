# Release baut und pinnt die Modul-Images (Codeberg #47)

## Ziel
Im Release 2026.11.0 ist `packaging/module-images.json` leer, jede Katalog-Installation von chat und imkerei endet mit `not_pinned`. Danach baut `scripts/release` die Images aller Katalog-Module reproduzierbar für amd64/arm64 mit, veröffentlicht sie in der Codeberg-Registry und schreibt die Digests der Multi-Arch-Indizes ins Paket. Ohne Pin für ein Katalog-Modul entsteht kein Release mehr.

## Umfang
- **Dockerfiles** `modules/chat/Dockerfile`, `modules/imkerei/Dockerfile`: Die Stufen `web` und `build` laufen mit `FROM --platform=$BUILDPLATFORM`, Go übersetzt per `GOOS=linux GOARCH=$TARGETARCH` (kein QEMU nötig). imkerei bekommt dasselbe Go-Bild wie chat und `scripts/release` (`golang:1.27@sha256:…`), `-buildid=` in den ldflags beider Module. Endstufe bleibt `scratch`.
- **`packaging/write-pins <root> <digests>`** (neu, POSIX-sh wie `write-catalog`): liest Zeilen `<id> <digest>` und schreibt `module-images.json` in der kanonischen Form (eine Zeile je Modul, nach ID sortiert, Version aus `modules/<id>/module.json`) auf stdout. Bricht mit Exit 1 ab, wenn ein Modul mit `"image"` in `module.json` keinen Digest hat, ein Digest nicht `sha256:<64 hex klein>` ist oder eine ID kein Modul ist.
- **`scripts/release [--no-publish] <YYYY.M.N>`**, neuer Schritt „→ module images“ vor den Paketen:
  - je `modules/*/module.json` mit `image`: `docker buildx build --platform linux/amd64,linux/arm64 -f modules/<id>/Dockerfile` aus `$work/src`, `--build-arg VERSION=<Modulversion> --build-arg SOURCE_DATE_EPOCH`, `--provenance=false --sbom=false`, Ausgabe `type=image,name=<image>:<Modulversion>,oci-mediatypes=true,compression=gzip,force-compression=true,rewrite-timestamp=true`; Digest des Index über `--metadata-file` (`containerimage.digest`).
  - Builder: eigener buildx-Builder `vereinos-release` (Treiber `docker-container`) mit `moby/buildkit` per Digest gepinnt (`BUILDKIT_IMAGE=…@sha256:…`, `digest_test.go` erfasst die Variable); angelegt, wenn er fehlt.
  - **Veröffentlichen** (Standard): `push=true`. Vorher: Gibt es `<image>:<Modulversion>` schon in der Registry (`docker buildx imagetools inspect`) mit **anderem** Digest, Abbruch ohne Push (Tag einer veröffentlichten Version wird nie verschoben; Hinweis: Modulversion erhöhen). Gleicher Digest: kein erneuter Push nötig, Pin übernehmen.
  - **Anmeldung**: Annahme – der Maintainer meldet sich vorab mit `docker login codeberg.org` an (Token mit Paket-Schreibrecht, über `--password-stdin`). Das Skript liest, setzt oder gibt nie Zugangsdaten aus; scheitert der Push an fehlender Anmeldung, nennt die Meldung `docker login codeberg.org`.
  - **`--no-publish`**: baut dieselben Images als OCI-Ausgabe nach `$work` (gleiche Exporter-Optionen, damit der Digest dem veröffentlichten entspricht), pusht nichts. Kennzeichnung: Ausgabeordner `dist/<version>-unpublished/`, `BUILDINFO` mit `Module-Images: unpublished`, Abschlussmeldung „NICHT veröffentlicht – nicht signieren, nicht verteilen“; `scripts/release-sign` verweigert jeden Ordner, dessen `BUILDINFO` `Module-Images: unpublished` enthält (auch über `VOS_RELEASE_DIR`).
  - Digests → `packaging/write-pins` → `$work/src/packaging/module-images.json` (vor `build-deb`, landet als `image.json` im Paket) und `dist/<version>/module-images.json` (in `SHA256SUMS`). `BUILDINFO` bekommt je Modul `Image-Module-<id>: <image>:<Modulversion>@<digest>` sowie `Image-Buildkit`.
  - Annahme: Das Skript ändert den Checkout nicht. Weicht die erzeugte Datei von der committeten ab, gibt es am Ende den Hinweis, `dist/<version>/module-images.json` per Pull Request nach `packaging/module-images.json` zu übernehmen (CONTRIBUTING „Modul-Image festlegen“); für die Pakete des Release gilt immer die frisch erzeugte Datei.
- **Doku**: `docs/installation.md` „Release bauen“ (neuer Spiegelstrich Modul-Images, Anmeldung, `--no-publish`, Reproduzierbarkeit der Images, „Noch nicht enthalten“ ohne „Upload“ für Images), `CONTRIBUTING.md` „Modul-Image festlegen“ (Release erzeugt die Datei; Handweg bleibt für Module zwischen Releases), Verweis in `docs/supervisor-schnittstelle.md` „Pin“.

## Nicht im Umfang
- Upload der `.deb`-Dateien auf Codeberg, APT-Repository, CI-Pipeline.
- Signaturen an Images (cosign), SLSA-Provenance-Attestierungen.
- Automatisches Commit/Push von `packaging/module-images.json`.
- Andere Registries als die im `image` des Manifests.

## Akzeptanzkriterien
1. `packaging/pins_test.go`, tabellengetrieben für `write-pins`: vollständige Digests → Ausgabe besteht `checkPins` und ist sortiert; fehlender Digest für ein Modul mit `image` → Exit ≠ 0, Meldung nennt die ID; Großbuchstaben/kurzer Digest/unbekannte ID → Exit ≠ 0.
2. Ein Test in `packaging` stellt sicher, dass `scripts/release` `write-pins` vor `build-deb` aufruft und `--provenance=false`, `rewrite-timestamp=true` und `--platform linux/amd64,linux/arm64` setzt (Text-Prüfung wie `TestWriteCatalogRepository`).
3. `digest_test.go` ist grün mit dem neuen `BUILDKIT_IMAGE`; die `FROM --platform=$BUILDPLATFORM`-Zeilen bleiben per Digest gepinnt.
4. `./scripts/release --no-publish 2026.11.1` auf amd64 ohne QEMU: endet mit 0, `dist/2026.11.1-unpublished/module-images.json` hat Einträge für `chat` und `imkerei` mit den Versionen aus `module.json`; das amd64-`.deb` enthält `/usr/share/vereinos/catalog/<id>/image.json` mit denselben Digests.
5. Zwei Läufe `--no-publish` auf demselben Commit ergeben gleiche Modul-Digests und gleiche `SHA256SUMS`.
6. Ein Modul-Image ohne Digest (z. B. Build eines Moduls schlägt fehl) bricht das Release mit Exit ≠ 0 ab, `dist/<version>/` entsteht nicht.
7. Test zu `scripts/release-sign` (wie in `signing_test.go`, über `VOS_RELEASE_DIR`): ein Ordner mit `Module-Images: unpublished` in `BUILDINFO` wird mit Exit ≠ 0 abgelehnt, nichts signiert.
8. Abnahme durch den Maintainer (manuell, Ablauf in `docs/installation.md`): nach `docker login codeberg.org` liefert `./scripts/release <v>` Images, deren `docker buildx imagetools inspect …:<Modulversion>` denselben Digest wie `module-images.json` zeigt, mit Manifesten für `linux/amd64` und `linux/arm64`; auf der Debian-VM installiert der Katalog imkerei ohne `not_pinned`. Ein zweiter Lauf bricht nicht ab (gleicher Digest); ein geänderter Build bei gleicher Modulversion bricht vor dem Push ab.
9. `./scripts/check` ist grün (shellcheck-Liste um `packaging/write-pins` ergänzt).

## Sicherheit & Datenschutz
- Registry-Token nie im Repo, in Argumenten, Umgebungsvariablen des Skripts oder im Log; nur Docker-Credential-Store des Maintainers.
- Pins kommen weiter nur aus der Paketdatei bzw. dem signierten Katalog; das Release erzeugt sie, statt sie von Hand zu übernehmen – der Supervisor-Weg ist unverändert.
- Kein Verschieben veröffentlichter Tags: Verein und Paket sehen für eine Modulversion immer denselben Code.
- Unveröffentlichte Builds sind am Ordnernamen erkennbar und nicht signierbar.
- Keine personenbezogenen Daten betroffen.

## Vorbild
Home Assistant (Add-on-Builder: multi-arch, Images per Version in der Registry, Supervisor zieht feste Versionen); reproduzierbare Images nach BuildKit `rewrite-timestamp` + `SOURCE_DATE_EPOCH`.

## Später
- cosign-Signaturen und Provenance-Attestierung der Images.
- Release-Lauf in CI (Codeberg Actions/Woodpecker) mit Secret statt Maintainer-Rechner.
- Lokale Registry für eine End-to-End-Probe des Supervisors ohne Codeberg.
