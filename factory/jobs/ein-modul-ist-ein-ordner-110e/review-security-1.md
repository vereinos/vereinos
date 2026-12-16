# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff, Modulgrenzen zur Laufzeit, DSGVO: Es gibt keine neuen Endpunkte, Rechte, Daten oder Logs. Commit be53ab7b6 verschiebt nur Dateien. In c25c19f3e ändern sich nur Pfade, Kommentare und Tests.
- Modulgrenze in der Oberfläche: `modules/*/web/src` importiert Kern-Pakete nur über `@vereinos/ui` und `@vereinos/topbar` (Paketname). Kein Code-Import geht über relative Pfade nach `web/app` oder `web/ui`. Einzige Ausnahme ist wie in der Spec `@source '../../../../web/ui/src'` in `index.css`. Die `tsconfig.json` der Module umfassen nur `src`.
- Build-Kontext aller fünf Module (`modules/*/Dockerfile.dockerignore`):
  - Die Dateien bleiben Allowlists (`*` zuerst). Die alten Zeilen `!web/<id>` sind entfernt, neu sind nur einzelne `package.json` von chat und imkerei.
  - Weiter ausgeschlossen: `**/node_modules`, `sdk/vosauth/vosauthtest`, `modules/<id>/internal/fakecore`, `*_test.go`, `testdata`, der `static`-Ordner vom Host (bis auf `.gitkeep`) und neu `modules/<id>/web/**/*.test.ts(x)` sowie `modules/<id>/web/src/test`.
  - `Dockerfile.inputs` passen dazu (`packaging/epoch_test.go` und die übrigen Wächter sind grün, lokal ausgeführt).
- Image-Inhalt: Das Endimage ist weiter `FROM scratch`. Es enthält nur Binary, `/data`, LICENSE, NOTICE, LICENSE-3RD-PARTY und SBOM und läuft mit `USER 65532:65532`.
  - Die Go-Stage kopiert `modules/<id>` jetzt samt `web/`-Quellen. Das betrifft nur die Build-Stage.
  - `static` wird wie bisher gelöscht und durch den frischen Build ersetzt.
- Legacy-Builder ohne `Dockerfile.dockerignore`: Hier würde `COPY modules/<id>` in der Go-Stage auch `modules/<id>/web/node_modules` vom Host mitnehmen. Das landet nur in der Build-Stage, nicht im scratch-Image, und ist daher kein Sicherheitsbefund.
- `core/cmd/vos-core/Dockerfile.browsercheck`, `core/cmd/vos-testcore/Dockerfile`, `web/e2e/Dockerfile`: Neu sind nur `package.json` und Locales der Module, einzeln in der jeweiligen Allowlist. Es sind keine Globs über `modules/`.
- `web/pnpm-lock.yaml`: Mit einem Skript normalisiert verglichen (Importer-Schlüssel `../modules/<id>/web` → `<id>`, `link:../../../web/` → `link:../`):
  - beide YAML-Dokumente, `settings`, `packages` und `snapshots` sind byte-gleich;
  - die Importer stimmen inhaltlich überein;
  - keine Version und keine Integrität hat sich geändert.
  Neue Abhängigkeiten gibt es nicht (CRA/Lizenz unverändert).
- `pnpm-workspace.yaml`: Die Module sind einzeln aufgezählt, ohne Glob, sodass kein fremder Ordner ins Workspace gerät.
- Vite `server.fs.allow`:
  - Betrifft nur den Entwicklungsserver (Standard-Host localhost). Erlaubt sind `web/` (vorher der automatisch gefundene Workspace-Root, also gleichwertig) und der eigene Paketordner.
  - spenden/finanzen: `'..'` ist jetzt der Modulordner statt `web/`, die Freigabe ist also enger als vorher. finanzen gibt zusätzlich nur `docs/hilfe` frei.
  - Im Modulordner liegen keine Geheimnisse, die Test-Schlüssel liegen unter `sdk/`.
- `outDir` und `cleanOutDir`: Der Zielordner ist fest `../internal/webui/static`, das Löschen geschieht nur mit Node-Mitteln ohne Shell.
- Eingaben in Skripten:
  - `scripts/flaky-repeat` prüft den Paketnamen neu auf `[a-z0-9-]`, kein Pfad-Traversal.
  - `web/e2e/src/i18n.ts` prüft `pkg` per Regex `^[a-z][a-z0-9-]*$` und `lang` wie bisher.
  - `scripts/brand-icons` erweitert nur den Glob, `scripts/check` nur die i18ncheck-Pfade, `scripts/ci` nur Kommentare.
- Geheimnisse: Keine Schlüssel oder Zugangsdaten im Diff. `.gitignore` hat nur Kommentaränderungen, die `static`-Ordner bleiben ignoriert.
- `JOB/claude-config.patch` wie vereinbart nicht angewendet und nicht bewertet.

Urteil: OK
