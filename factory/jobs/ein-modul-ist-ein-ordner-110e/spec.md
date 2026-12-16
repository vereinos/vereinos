# Ein Modul ist ein Ordner: Modul-Oberflächen nach modules/<id>/web

## Ziel
Heute liegt ein Modul an zwei Stellen: Go-Code und `module.json` unter `modules/<id>/`, die Oberfläche unter `web/<id>/`. Wer ein Modul baut, prüft, übernimmt oder später in ein eigenes Repository auslagert, muss beide Stellen kennen. Danach ist `modules/<id>/` alles, was zum Modul gehört. `web/` enthält nur noch Kern-Oberfläche, gemeinsame Pakete und die Browserprüfung (Plan 2026.12.6, Zeilen 11 und 12).

## Umfang
- **Verschieben mit `git mv`** (die Historie bleibt erhalten): `web/{chat,imkerei,beitraege,spenden,finanzen}` → `modules/<id>/web`. `web/app`, `web/ui`, `web/topbar`, `web/e2e` und `core/` bleiben, wo sie sind.
- **pnpm-Workspace:** Die Wurzel bleibt `web/` (`package.json`, `pnpm-lock.yaml`, `.npmrc`, `pnpm-workspace.yaml`). In `packages` stehen die Module als `../modules/chat/web` usw., einzeln aufgezählt und nicht als Glob, damit ein Modul ohne Oberfläche nicht stört. Der Lockfile wird mit derselben pnpm-Version neu erzeugt. Es dürfen sich nur die Pfade der Importer ändern, keine Paketversionen. `web/package.json` `build` bleibt bei Filtern über Paketnamen. Die Befehle `cd web && pnpm …` bleiben gleich.
  - Annahme, die zuerst geprüft wird: pnpm 12 akzeptiert Workspace-Pakete außerhalb der Wurzel. Wenn nicht: Die Workspace-Wurzel wandert in die Repo-Wurzel. Der Bericht nennt das, und CLAUDE.md, CONTRIBUTING.md, `scripts/ci` und die Dockerfiles werden entsprechend angepasst.
- **Pfade in den verschobenen Paketen:** `vite.config.ts` `outDir` → `../internal/webui/static`. `@source` in `index.css` → `web/ui/src` über den neuen relativen Pfad. Tests, die `module.json`, `docs/hilfe/*.md` oder `sdk/` lesen, bekommen die neue Tiefe. Importe von `@vereinos/ui` und `@vereinos/topbar` bleiben Paketnamen (`workspace:*`). Wo `tsconfig.json` auf etwas außerhalb des Pakets zeigt, wird das angepasst.
- **Gemeinsame Pakete, die Module lesen:** `web/app/src/vocabulary.test.ts` (Locale-Glob über `modules/*/web/src/locales`) und `web/e2e/src/i18n.ts` (`texts('<paket>')` findet Kern-Pakete unter `web/<p>`, Module unter `modules/<p>/web`).
- **Dockerfiles (reproduzierbar):** `modules/*/Dockerfile`, `core/cmd/vos-core/Dockerfile.browsercheck`, `core/cmd/vos-testcore/Dockerfile` und `web/e2e/Dockerfile`. Das Layout im Image spiegelt das Repo (`/src/web`, `/src/modules/<id>/web`). Das Go-Stage kopiert `modules/<id>` weiterhin ganz. Die alte Oberfläche wird vorher wie bisher durch den frischen Build ersetzt. Ebenso werden jedes `Dockerfile.inputs` (keine Globs, `packaging/epoch_test.go`) und `Dockerfile.dockerignore` nachgeführt: `**/node_modules`, Tests (`modules/<id>/web/**/*.test.ts(x)`, `modules/<id>/web/src/test`), alte `web/<id>`-Zeilen raus.
- **Skripte:** In `scripts/check` die `i18ncheck`-Pfade. `scripts/ci`: Nur Kommentare prüfen, der Arbeitsordner bleibt `web/`. `scripts/release`: Pfade prüfen. `scripts/browsercheck`: Image-Builds prüfen. `scripts/flaky-repeat`: Das Paket wird in `web/<p>` oder `modules/<p>/web` gesucht. `scripts/brand-icons`: Der Glob umfasst auch `modules/*/web/public/manifest.webmanifest`.
- **CI und Wächter:** `.github/workflows/check.yml` prüfen. `packaging/*_test.go`, `packaging/notices` und `packaging/sbom` werden nachgeführt, wo sie `web/<modul>` voraussetzen. Die Beispiel-Fixtures in `epoch_test.go` dürfen bleiben. Go-Tests der Module mit Pfaden nach `web/<id>` (z. B. `ui_echo_test.go`, `approvalactions_test.go`, `printout/*_test.go`) sowie `docs/hilfe/hilfe_test.go` werden umgestellt. In `.gitignore` werden nur die Kommentare angepasst.
- **CODEOWNERS:** Prüfen. Es nennt heute keine Modul-Oberfläche, deshalb wird nichts geändert, solange nichts auf `web/<id>` zeigt.
- **Fabrik-Regeln:** `.claude/skills/factory/SKILL.md`: `reviewer-ui`/`reviewer-ux` laufen bei Änderungen unter `web/` **oder** `modules/*/web/`. `.claude/agents/reviewer-ui.md` und `factory/README.md` werden nur angepasst, wo sie den Ort beschreiben.
- **Doku:** `docs/projektfuehrung.md` (Punkt „Fabrik“: Oberfläche = `web/` und `modules/<id>/web`; die Stränge bleiben). `docs/architektur.md` (Abschnitte zu Modulen und Material 3: „React unter `modules/<id>/web`“). Außerdem `docs/browserpruefung.md`, `docs/tests-unter-last.md`, `docs/konzept-{beitraege,finanzen,spenden}.md`, `docs/marke/README.md`, `CONTRIBUTING.md` (i18n-Dateien, Aufbau), die Modul-READMEs und `NOTICE` sowie die Kommentare in `modules/*/internal/webui/webui.go`.
- **CLAUDE.md, Abschnitt „Aufbau“:** Kurz und sachlich: `modules/<id>/` = Go-Code, `module.json`, Oberfläche in `web/`. `web/` = Kern-Oberfläche, `ui`, `topbar`, `e2e`, pnpm-Workspace. Sonst nichts an CLAUDE.md ändern.

## Nicht im Umfang
- Modulversionen und neue Images (Phase 3, Zeile 20). Kein Release.
- Eigene Lockfiles je Modul oder Bau eines Moduls ohne Workspace (kommt mit `templates/module/`, Zeile 17).
- Die Abläufe der Browserprüfung `web/e2e/flows/<modul>` bleiben in `web/e2e`.
- Historische Texte in `factory/backlog*.md`, `factory/ideen.md`, `factory/board.json`, `factory/jobs/`.
- Inhaltliche Änderungen an Oberflächen, Go-Code oder Verträgen.

## Akzeptanzkriterien
1. `git ls-files web/` enthält nur noch `web/{app,ui,topbar,e2e}` und die Workspace-Dateien. Jedes Modul mit Oberfläche hat `modules/<id>/web/package.json`. `git log --follow` auf eine verschobene Datei zeigt die alte Historie.
2. `cd web && pnpm install --frozen-lockfile` läuft durch. Der Diff von `pnpm-lock.yaml` ändert nur Importer-Pfade, keine Versionen und keine Integritätswerte.
3. `cd web && pnpm typecheck && pnpm test && pnpm build` sind grün. Der Build schreibt wie bisher nach `modules/<id>/internal/webui/static` und `core/internal/webui/static`, und `git status` bleibt sauber.
4. `./scripts/check` ist grün, auch mit installierten `node_modules`. `go vet ./...` findet keine Go-Dateien unter `node_modules`. `scripts/i18ncheck` prüft alle sieben Locale-Ordner.
5. `./scripts/ci` ist grün. Die GitHub-Prüfung ist im Pull Request grün.
6. Für jedes der fünf Module läuft `docker build -f modules/<id>/Dockerfile .` durch. `packaging/epoch_test.go` und die übrigen Wächter sind grün: `Dockerfile.inputs` deckt genau die COPY-Quellen ab.
7. Reproduzierbarkeit: Zwei Builds desselben Commits mit gleichem `SOURCE_DATE_EPOCH` ergeben für mindestens ein Modul (`imkerei`) gleiche Image-Digests.
8. `./scripts/browsercheck --module imkerei` und `./scripts/browsercheck --core` enden mit Exit 0.
9. `grep -rnE "web/(chat|imkerei|beitraege|spenden|finanzen)\b|web/<id>|web/<modul>"` außerhalb der historischen Fabrik-Dateien findet nichts mehr, außer bewusst ersetzten Hinweisen.
10. Die Fabrik-Regel ist prüfbar: Eine Änderung nur unter `modules/imkerei/web/src/` löst laut `SKILL.md` `reviewer-ui` aus.

## Sicherheit & Datenschutz
Reine Verschiebung, keine neuen Daten, Rechte oder Endpunkte. Wichtig ist der Build-Kontext: `Dockerfile.dockerignore` bleibt eine Allowlist, `node_modules`, Testschlüssel (`vosauthtest`), `fakecore` und Tests kommen nicht ins Image. Modulgrenze: Modul-Oberflächen importieren aus `web/` nur `@vereinos/ui` und `@vereinos/topbar` über den Paketnamen, nie über relative Pfade in Kern-Pakete (`web/app`). Einzige Ausnahme ist `@source` für Tailwind auf `web/ui/src`.

## Vorbild
Home Assistant Add-ons und YunoHost-Apps: Ein Paket ist ein Ordner mit Manifest, Code und Oberfläche. Wir übernehmen nur die Ordnerregel, der gemeinsame Workspace bleibt.

## Später
- Eigenständiger Bau eines Moduls aus seinem Ordner (eigener Lockfile, für `templates/module/` und Module in fremden Repos).
- E2E-Abläufe je Modul nach `modules/<id>/web/e2e`.
- Den geparkten Finanzen-Job auf die neuen Pfade umstellen (siehe Plan, „Gut zu wissen“).
