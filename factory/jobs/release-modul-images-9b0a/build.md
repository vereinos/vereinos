## Runde 1
Status: FERTIG
Commits: 5562956 Build, publish and pin module images in scripts/release … 982aa11 Build module images without cache for stable digests
Geändert:
- `modules/chat/Dockerfile`, `modules/imkerei/Dockerfile`: Stufen `web` und `build` mit `FROM --platform=$BUILDPLATFORM`, Go mit `GOOS=linux GOARCH=$TARGETARCH` und `-buildid=`, `notices -platforms linux/$TARGETARCH`; imkerei nutzt jetzt `golang:1.27@sha256:f20d…` wie chat und `GO_IMAGE`.
- `packaging/write-pins` (neu, POSIX-sh): `<id> <digest>`-Zeilen → kanonische `module-images.json` auf stdout; Exit 1 bei fehlendem Digest für ein Modul mit `image`, falschem Digest-Format, unbekannter/ungültiger ID, Modul ohne `image`, doppelter ID; Exit 2 bei falscher Benutzung.
- `scripts/release`: `[--no-publish]`, `BUILDKIT_IMAGE` (moby/buildkit v0.35.0 per Digest), Builder `vereinos-release` (docker-container, angelegt wenn fehlend; Abbruch, wenn ein vorhandener ein anderes BuildKit hat), Schritt „→ module images“ als erster Bauschritt (aus dem frischen `git archive`, vor den Paketen): lokaler OCI-Bau mit `--no-cache`, bei Veröffentlichung Abgleich mit `imagetools inspect` (gleicher Digest → kein Push, anderer → Abbruch vor Push, „not found“ → Push mit gleichen Exporter-Optionen und Digest-Vergleich danach; andere Fehler → Abbruch mit Hinweis `docker login <registry>`), `write-pins` → `$work/src/packaging/module-images.json` (vor `build-deb`) und `dist/…/module-images.json` (in `SHA256SUMS`), `BUILDINFO` mit `Image-Buildkit`, `Module-Images: published|unpublished`, `Image-Module-<id>`; `--no-publish` → `dist/<version>-unpublished/` und Abschlussmeldung; PR-Hinweis, wenn die Pins vom Checkout abweichen (nur bei Veröffentlichung).
- `scripts/release-sign`: verweigert Ordner mit `Module-Images: unpublished` in `BUILDINFO` (Exit 1, vor dem Signieren, gilt auch für `VOS_RELEASE_DIR`).
- `scripts/check`: `packaging/write-pins` in der shellcheck-Liste.
- `packaging/pins_test.go`: `TestWritePins` (tabellengetrieben, Ausgabe besteht `checkPins`), `TestReleaseBuildsModuleImages` (Text: `write-pins` vor `build-deb`, `--provenance=false`, `rewrite-timestamp=true`, `linux/amd64,linux/arm64`, `--no-cache`, `BUILDKIT_IMAGE` gepinnt, Dockerfiles mit zwei `$BUILDPLATFORM`-Stufen).
- `packaging/signing_test.go`: Fälle „published“ (signiert) und „unpublished“ (Exit 1, keine `.sig`).
- Doku: `docs/installation.md` (neuer Abschnitt „Modul-Images“, Anmeldung, `--no-publish`, Reproduzierbarkeit, Abnahme; „Noch nicht enthalten“ nennt nur noch Upload der Pakete; Signieren verweigert unpublished), `CONTRIBUTING.md` („Modul-Image festlegen“: Release erzeugt die Datei, Handweg für Module zwischen Releases; Dockerfile-Konvention `$BUILDPLATFORM`; `golang:1.27` an drei Stellen gemeinsam aktualisieren), `docs/supervisor-schnittstelle.md` „Pin“ verweist auf das Release.
Prüfungen: ./scripts/check – grün (# skipped 0; web-Teil nach `pnpm install` im Worktree mitgelaufen)
- `./scripts/release --no-publish 2026.11.1` auf amd64 ohne QEMU: Exit 0, `dist/2026.11.1-unpublished/module-images.json` mit chat 2026.11.4 und imkerei 2026.11.3; das amd64-`.deb` (per `dpkg-deb -x` in debian:13) enthält `catalog/{chat,imkerei}/image.json` mit denselben Digests. OCI-Index enthält linux/amd64 und linux/arm64.
- Zwei Läufe auf 982aa11: gleiche `SHA256SUMS`, gleiche Pins (chat `sha256:b352a9a9…`, imkerei `sha256:7db77b4f…`).
- Kaputtes chat-Dockerfile (Wegwerf-Klon): Exit 1 „the image of chat did not build“, kein `dist/<version>…` angelegt.
- Kein Push, kein `docker login`, keine Zugangsdaten gelesen. `imagetools inspect` nur anonym lesend gegen Codeberg (Tags existieren noch nicht: „not found“).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Reproduzierbarkeit: Im ersten Versuch unterschied sich der chat-Digest zwischen zwei Läufen. Ursache: `rewrite-timestamp` setzt nur Zeiten **nach** `SOURCE_DATE_EPOCH` zurück; Schichten aus dem Cache eines Baus eines älteren Commits behalten ihre früheren mtimes. Deshalb baut der lokale (maßgebliche) Bau mit `--no-cache`; der Push-Bau im selben Lauf nutzt dessen Schichten, das Skript vergleicht danach den Digest.
- Gleicher Digest von `type=oci` und `type=image` mit denselben Optionen habe ich lokal mit `type=image,push=false` geprüft (identisch). Ein echter Push ist nicht getestet (Abnahme 8 durch den Maintainer).
- Die Unterscheidung „Tag fehlt“ vs. andere Registry-Fehler beruht auf „not found“ in der Meldung von `imagetools inspect` (so meldet Codeberg fehlende Tags und fehlende Repos anonym). Alles andere bricht ab, statt blind zu pushen.
- `{{.Manifest.Digest}}` lässt buildx 0.30 die Standardansicht ausgeben; deshalb `{{printf "%s" .Manifest.Digest}}` plus Formatprüfung.
- Die Abschlussmeldung ist englisch („module images NOT published – do not sign, do not distribute …“) wie alle Ausgaben von `scripts/release`; die Spec nennt den Text sinngemäß auf Deutsch.
- Der Image-Schritt läuft vor Oberfläche/Programmen (Spec verlangt nur „vor den Paketen“), damit der Build-Kontext das unveränderte `git archive` ist und Anmeldefehler früh auffallen.
- Der Builder `vereinos-release` bleibt auf dem Rechner des Maintainers bestehen (wiederverwendet); bei mir ist er angelegt.

## Runde 2
Status: FERTIG
Commits: 2bc1d78 Sign only published releases, detect a missing tag exactly
Geändert:
- `scripts/release-sign`: signiert nur, wenn `BUILDINFO` existiert und genau die Zeile `Module-Images: published` hat (fail-closed); eigene Meldungen für „BUILDINFO fehlt“, `unpublished` (--no-publish) und „Zeile fehlt“, alle Exit 1 vor jedem Signaturschritt.
- `scripts/release`: neue Funktion `tag_missing <ref> <datei>` (awk, exakter Zeichenvergleich, kein Regex mit der Referenz): „Tag fehlt“ nur bei `ERROR: <ref>: not found` / `<ref>: not found` als ganze Zeile oder einer Zeile mit `<ref>: …` die auf `manifest unknown`/`name unknown` endet; ersetzt `grep -qi 'not found'`. Jeder andere Fehler von `imagetools inspect` bricht wie bisher mit `docker login <registry>`-Hinweis ab.
- `packaging/signing_test.go`: Standard-`BUILDINFO` ist jetzt `published` (alle bisherigen Fälle unverändert grün); neue Fälle „without BUILDINFO“, „without Module-Images line“, „Module-Images line not exact“ (`published-ish`).
- `packaging/pins_test.go`: `TestReleaseTagMissing` führt `tag_missing` aus dem Skript mit `sh` aus (13 Fälle: Codeberg-Meldung, ohne `ERROR:`, CRLF, manifest/name unknown – gilt; Credential-Helper „executable file not found“, andere Referenz `…:2026.11.40`, anderes Image, manifest unknown für fremde Referenz, unauthorized, Netzfehler, „not found, retrying“, leer – gilt nicht); `TestReleaseBuildsModuleImages` prüft den Aufruf als Text.
- `docs/installation.md`: Signieren nur mit `Module-Images: published`; ohne `BUILDINFO` oder ohne Zeile Exit 1.
Prüfungen: ./scripts/check – grün (# skipped 0). `TestReleaseSign` überspringt sich im Docker-Go-Image ohne ssh-keygen; deshalb zusätzlich `go test ./packaging/` in `golang:1-alpine` (gleicher Digest) mit `apk add openssh-keygen`: alle 14 Fälle von `TestReleaseSign` und 13 von `TestReleaseTagMissing` PASS. Echte Codeberg-Meldung anonym gelesen (`ERROR: codeberg.org/oerm/vereinos-chat:2026.11.4: not found`) – `tag_missing` erkennt sie. Kein Push, kein `docker login`, keine Zugangsdaten.
Review-Punkte:
- Security 1 (release-sign fail-open): behoben.
- Security 2 (`not found` zu grob): behoben.
- Code-Review: keine Befunde.
Hinweise für Reviewer:
- Folge von Punkt 1: Releases ohne `Module-Images`-Zeile (vor dieser Änderung gebaut) lassen sich nicht mehr signieren – laut Review gewollt, sie werden nicht neu signiert.
- `manifest unknown`/`name unknown` gelten nur, wenn die Zeile die Referenz gefolgt von `: ` enthält; `name unknown` (Repo fehlt) ist für ein neues Modul gleichbedeutend mit „Tag fehlt“.
