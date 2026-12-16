## Runde 1
Status: FERTIG
Commits:
- be53ab7b6 Move module UIs from web/<id> to modules/<id>/web (nur `git mv`, 759 Umbenennungen, sonst nichts)
- c25c19f3e Point workspace, builds and docs at modules/<id>/web (alle inhaltlichen Änderungen)
- aef308db8 Merge branch 'main' into factory/ein-modul-ist-ein-ordner-110e

Geändert:
- `web/{chat,imkerei,beitraege,spenden,finanzen}` → `modules/<id>/web` – reine Verschiebung mit `git mv`, `git log --follow` zeigt die alte Historie (z. B. `modules/imkerei/web/src/app.tsx`: 27 Commits bis d1d19e95a).
- `web/pnpm-workspace.yaml` – Module einzeln als `../modules/<id>/web` (kein Glob). Annahme der Spec geprüft: pnpm 12.14.0 akzeptiert Pakete außerhalb der Wurzel (`pnpm -r` findet sie), die Wurzel bleibt `web/`.
- `web/pnpm-lock.yaml` – mit pnpm 12.14.0 neu erzeugt; per Skript verglichen: Kopf, `packages` und `snapshots` byte-gleich, je Importer nur der Schlüssel (`chat` → `../modules/chat/web`) und die `link:`-Pfade auf ui/topbar anders, keine Version, keine Integrität.
- `modules/*/web/vite.config.ts` – `outDir` → `../internal/webui/static`; neu `server.fs.allow` mit dem Workspace `web/` (Vite sucht den Workspace nur oberhalb des Pakets und fände ihn nicht mehr; ohne das würde `pnpm dev` `@vereinos/ui` sperren). spenden/finanzen: `'..'` ist jetzt der Modulordner (README), finanzen zusätzlich `docs/hilfe` mit neuer Tiefe.
- `modules/*/web/src/index.css` – `@source '../../../../web/ui/src'`.
- Tests in den Modul-Oberflächen (`*.test.ts(x)`, `lib/rights.test.ts`) – Importe von `module.json`, `README.md`, `docs/hilfe/*.md`, `testdata` mit neuer Tiefe (einheitlich von der Repo-Wurzel aus).
- Kommentare in `modules/*/web/**` und `web/ui/src/lib/languages.ts` – Verweise `web/<id>` → `modules/<id>/web`.
- `web/app/src/vocabulary.test.ts` – Locale-Glob auch über `../../../modules/*/web/src/locales`, Oberflächen heißen jetzt nach ihrem Ordner (`web/app`, `modules/finanzen/web`).
- `web/e2e/src/i18n.ts` (+ Test) – `texts('<paket>')`: `app`, `topbar`, `ui` unter `web/`, alles andere unter `modules/<p>/web`; Paketname wird geprüft (kein `../`).
- `web/e2e/src/icons.test.ts` – findet die Oberflächen mit Manifest unter `web/*` und `modules/*/web` (sonst nur noch `app`).
- `modules/*/Dockerfile`, `Dockerfile.inputs`, `Dockerfile.dockerignore` – Layout im Image spiegelt das Repo (`/src/web`, `/src/modules/<id>/web`); Go-Stage kopiert `modules/<id>` weiter ganz und ersetzt `static` wie bisher. Inputs: eigene Oberfläche über `modules/<id>` abgedeckt, fremde `package.json` (chat/imkerei, wie bisher kopiert) einzeln; Testausschlüsse `modules/<id>/web/**/*.test.ts(x)` und `modules/<id>/web/src/test`. dockerignore bleibt Allowlist, alte `web/<id>`-Zeilen raus.
- `core/cmd/vos-core/Dockerfile.browsercheck`, `core/cmd/vos-testcore/Dockerfile`, `web/e2e/Dockerfile` (+ dockerignore) – `package.json` bzw. Locales der Module aus `modules/<id>/web`.
- `scripts/check` – i18ncheck mit den neuen Pfaden (sieben Locale-Ordner + Kern). `scripts/i18ncheck/main_test.go` – Pfade.
- `scripts/flaky-repeat` – sucht `web/<p>`, sonst `modules/<p>/web`; Paketname wird geprüft. `scripts/brand-icons` – Glob auch über `modules/*/web/public/manifest.webmanifest`. `scripts/ci` – nur Kommentar.
- Go-Tests: `docs/hilfe/hilfe_test.go`, `modules/finanzen/internal/printout/{audit,wording}_test.go` (lesen jetzt `../../web/src/locales/de.json`), Kommentare in `ui_echo_test.go`, `approvalactions_test.go`, `testdata/may_decide.json`, `modules/*/internal/webui/webui.go`, `packaging/{notices,sbom}` (nur Kommentar).
- Doku: `docs/architektur.md` (Module, Material 3, Repository-Baum; Modulgrenze: nur `@vereinos/ui`/`@vereinos/topbar` über den Paketnamen), `docs/projektfuehrung.md` (Punkt „Fabrik“), `docs/browserpruefung.md`, `docs/tests-unter-last.md`, `docs/konzept-{beitraege,finanzen,spenden}.md` (auch `web/ehrenamt` → `modules/ehrenamt/web`), `docs/marke/README.md`, `CONTRIBUTING.md` (Aufbau, i18n-Dateien, i18ncheck-Aufruf wie in `scripts/check`, Weblate-Tabelle), Modul-READMEs, `modules/imkerei/NOTICE`, `.gitignore` (nur Kommentare).
- Geprüft, nicht geändert: `.github/CODEOWNERS` (nennt keine Modul-Oberfläche), `.github/workflows/check.yml` (keine Pfade), `scripts/release` (mountet das ganze Repo, Workspace bleibt `web/`), `scripts/browsercheck` (baut über `modules/<id>/Dockerfile` und `web/e2e/Dockerfile`), `.claude/agents/reviewer-ui.md` und `factory/README.md` (beschreiben den Ort nicht), Beispiel-Fixtures in `packaging/epoch_test.go`.

**Nicht umgesetzt (braucht ein Ja des Menschen):** `CLAUDE.md` („Aufbau“) und `.claude/skills/factory/SKILL.md` (Regel für `reviewer-ui`/`reviewer-ux`, Akzeptanzkriterium 10). Das ist Claude-Code-Konfiguration; die darf ich nicht auf Grund eines Agent-Auftrags ändern. Der fertige Patch liegt in `JOB/claude-config.patch` (`git apply --check` sauber), Anwenden im Worktree mit `git -C WT apply ../../factory/jobs/ein-modul-ist-ein-ordner-110e/claude-config.patch` bzw. absolutem Pfad, dann committen. Inhalt: `reviewer-ui` läuft bei Dateien unter `web/` **oder** `modules/*/web/` (außer reinen Übersetzungen und Tests), `reviewer-ux` ebenso; CLAUDE.md: `modules/<id>/` = Go-Code, `module.json`, Oberfläche in `web/`; `web/` = Kern-Oberfläche, `ui`, `topbar`, `e2e`, pnpm-Workspace.

Prüfungen:
- `./scripts/check` – grün (mit installierten `node_modules` in `web/` und `modules/*/web`; i18ncheck über alle sieben Locale-Ordner; `go list ./...` enthält nichts unter `node_modules`).
- `cd web && pnpm install --frozen-lockfile && pnpm typecheck && pnpm test && pnpm build` – grün; `git status` danach sauber. Build schreibt nach `modules/<id>/internal/webui/static` und `core/internal/webui/static`. Gegenprobe: der Build von imkerei aus `main` (alte Pfade) und aus diesem Branch ist byte-gleich (`diff -r` der `static`-Ordner), Tailwind-`@source` greift also wie vorher.
- `./scripts/ci` im nachgestellten GitHub-Runner (Scratchpad `emu/run.sh`, flacher Checkout, ohne pnpm und Git-Identität) – grün („✓ ci passed“, 5 min 43 s).
- `docker build -f modules/<id>/Dockerfile .` für alle fünf Module – durch; Build-Kontext 0,6–5,3 MB (kein `node_modules`); SBOM und LICENSE-3RD-PARTY enthalten die npm-Pakete.
- Reproduzierbarkeit imkerei: zwei Builds mit `--no-cache`, `vereinos-release`-Builder, gleichem `SOURCE_DATE_EPOCH` und den Optionen aus `scripts/release` (OCI, `rewrite-timestamp`) → beide `sha256:7f80e0710b2eaa9644cd4c214c8f0199ad1d20409fcf8c304e621d6f3d146be0`.
- `packaging/epoch_test.go` (Inputs ↔ COPY-Quellen ↔ dockerignore) und übrige Wächter – grün (Teil von `./scripts/check`).
- Akzeptanzkriterium 9 (grep) – außer den historischen Fabrik-Dateien nur der bewusst ergänzte Hinweis in `docs/browserpruefung.md` (`web/<paket>` für den Kern, `modules/<paket>/web` für Module).
- `./scripts/browsercheck --module imkerei` – Exit 0 (408 s, `.cache/browsercheck/20261216T174413Z`); `./scripts/browsercheck --core` – Exit 0 (855 s, `.cache/browsercheck/20261216T175102Z`).
- Nach dem Merge von `main` (aef308db8, ohne Konflikte; main brachte nur `web/ui/src/lib/printout*`, einen spenden-Go-Test und Fabrik-Dateien) `./scripts/check` erneut grün.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Commit 1 ist reine Verschiebung (`git show --stat -M be53ab7b6`); alle Inhalte stehen in Commit 2.
- `server.fs.allow` in den fünf Vite-Konfigurationen ist die einzige Verhaltensänderung über Pfade hinaus; nur der Entwicklungsserver ist betroffen.
- In beitraege/spenden/chat/imkerei kopieren die Dockerfiles wie bisher zusätzlich die `package.json` von chat/imkerei; dafür stehen sie einzeln in Inputs und Allowlist. Das habe ich nicht aufgeräumt (würde den Bau ändern, nicht im Umfang).
- Akzeptanzkriterium 5, zweiter Teil (GitHub-Prüfung im PR) kann erst nach dem Push durch `merge-job` grün werden; lokal ist der nachgestellte Runner grün.

## Runde 2
Status: FERTIG
Commits: 7a138c11a Find flaky-repeat packages by package.json, not folder
Geändert: scripts/flaky-repeat – wählt das Paket über `package.json` statt über den Ordner, weil ältere Checkouts ein ignoriertes `web/<modul>/node_modules` behalten.
Prüfungen: ./scripts/check – grün. Gegenprobe mit leerem `web/chat/node_modules`: `scripts/flaky-repeat chat src/i18n.test.tsx 1` → „1/1 grün“; unbekanntes Paket → Exit 2. Den Testrest `web/chat` habe ich danach entfernt.
Review-Punkte: review-code-1, niedrig (flaky-repeat, Ordnertest) – behoben. 4849fbcb3 (CLAUDE.md/SKILL.md, vom Orchestrator nach Zustimmung des Maintainers) unverändert.
Hinweise für Reviewer: nur diese eine Datei geändert.
