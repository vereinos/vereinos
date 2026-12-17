# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (Web-Teil übersprungen, pnpm/node_modules fehlt im Worktree; der Commit ändert keinen Web-Code)

## Commit eb5ff0e39 gegen spec.md
- AK 1–2: kein „Unveröffentlicht“; fünf `module.json` auf 2026.12.0, passend zu den Protokollen; Kern `## 2026.12.6`.
- AK 3: Imkerei-Satz, fünf Modulversionen, „Überholt durch 2026.12.6“ vorhanden. Alle neu eingefügten relativen Links zeigen auf vorhandene Dateien.
- AK 4: keine alten Formulierungen; `@v1.202612.0` in allen vier Dateien. Der Tag `sdk/v1.202612.0` liegt auf dem Remote `github` auf 6409bbe99.
- AK 5: Diff der Bau-Eingaben außer den Protokollen ist leer.
- AK 6: grün.
- Kern-Changelog gegen die Commits `v2026.12.5..HEAD` (Commit-Liste und geänderte Dateien in core, web, packaging, sdk): keine für Vereine, Administration oder Anbieter sichtbare Änderung fehlt. Nicht genannt und zu Recht: CI, Wiki-Sync, Test-Korrekturen (auch `printout.ts`, Verhalten im Browser gleich), zod (betrifft nur die Imkerei, steht in ihrem Protokoll).

## Befunde
Keine zum Commit.

## Befunde zu ablauf.md (gesondert, blockieren den Commit nicht)
1. [hoch] ablauf.md Schritt 2 – `git ls-remote origin refs/tags/sdk/v1.202612.0` prüft das falsche Remote: `origin` ist Codeberg und hat den Tag nicht, das Ergebnis ist leer. Der Agent hielte den Tag für fehlend und der Maintainer würde unnötig gebeten, ihn zu pushen. GitHub ist das Remote `github` → `git ls-remote github …`.
2. [mittel] ablauf.md Schritte 12 und 16 – Das Remote fehlt. Der Tag `v2026.12.6` muss nach `github` (`git push github v2026.12.6`), sonst schlagen `get.sh`, der `allowed_signers`-Abruf und das Release fehl bzw. GitHub legt beim Release einen Tag auf einem anderen Commit an. Vor Schritt 16 `git fetch github tag v2026.12.6`.
3. [niedrig] ablauf.md Schritte 4, 6, 8 – `scripts/release` bricht bei nicht sauberem Arbeitsbaum ab. Der Hauptcheckout hat zurzeit Änderungen an `factory/backlog.md` und `factory/board.json` → als Vorbedingung nennen (vorher per `factory/tools/land --files …` einbringen oder aus frischem Klon bauen).
4. [niedrig] ablauf.md Schritt 15 und Tabelle – Das Kern-Update von 2026.12.5 braucht eine Stand-Datei mit Zielversion 2026.12.6 (Export aus einer 2026.12.6-Installation), ausgelöst über Verwaltung → Transport oder `vos stand apply`. Diese Vorbedingung und wie der „Rückweg“ geprüft werden soll, fehlen.
5. [niedrig] ablauf.md Schritte 13–15a – Das Pre-release ist unter „Releases“ sichtbar, und `docs/installation.md` sagt „gibt es schon eine neuere, nimm deren Nummer“. Im Pre-release-Text oben „noch in der Abnahme, nicht installieren“ vermerken.

Ohne Befund gegen `scripts/release`, `scripts/release-sign`, `packaging/get.sh` und `docs/installation.md` geprüft: Ausgabeordner und `--no-publish`, Löschen der OCI-Archive, „already published with this digest“ und „pins differ“, Pins-Übernahme und Neubau (`module-images.json` ist keine Bau-Eingabe der Module), `release-sign` nur bei `Module-Images: published`, die von `get.sh` geladenen Dateien (Zeilen 187–195), Kern-Update lädt `<release_url>/v<version>/` und funktioniert damit auch mit einem Pre-release, Stellen der Untergrenze in Schritt 16.

Nichts veröffentlicht, nichts gepusht.

Urteil: OK
