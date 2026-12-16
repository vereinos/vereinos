## Runde 1
Status: FERTIG
Commits: 0ab54fefc Move CI to GitHub Actions with CODEOWNERS and issue forms
Geändert:
- `scripts/ci` (neu): ganze CI-Logik – `./scripts/check`, dann `GOOS=windows` vet/build über `scripts/go-run`, dann Web-Teil im Node-Image (Digest wie `NODE_IMAGE` in `scripts/release`, Kommentar mit Datum), eigener Benutzer, `HOME=/tmp`, Corepack, `pnpm install --frozen-lockfile`, typecheck, test, e2e unit, build. pnpm-Store in `.cache/pnpm-store` (sonst legt pnpm `.pnpm-store/` ins Repo-Wurzelverzeichnis, da `/tmp` ein anderes Dateisystem ist).
- `scripts/go-run`: reicht ein gesetztes `GOOS` per `-e GOOS=…` an den Container weiter (`go-run env GOOS=… go` hätte nicht funktioniert: `env` gibt es lokal, `go` nicht).
- `scripts/check`: `scripts/ci` in der shellcheck-Liste; neuer Schritt `fab scan .github` (mit expliziten Dateien, weil `fab scan <dir>` nur `*.md` nimmt).
- `.github/workflows/check.yml` (neu): `pull_request` + `push` auf main, kein Pfadfilter, `permissions: contents: read`, `concurrency` je Ref (Abbruch nur bei PRs), ein Job `check`/`name: check`, `ubuntu-24.04`, 45 min; Checkout per `git init`/`git fetch --depth 1`, dann `./scripts/ci`.
- `packaging/workflow_test.go` (neu): Wächter für Workflows (Gegenbeispiele `pull_request_target`, `workflow_run`, `@v4`, kurze SHA, `write-all`, `write` auf oberster und Job-Ebene, fehlende `permissions`, `secrets.X`/`secrets['X']`, `paths:`, `paths-ignore:`, fehlender Job `check`) und Zeilentest der Issue-Formulare/`config.yml`.
- `packaging/digest_test.go`: Muster `.github/workflows/*.yml` statt `.forgejo/…`.
- `.github/CODEOWNERS`, `.github/ISSUE_TEMPLATE/{fehler,wunsch,config}.yml`, `.github/pull_request_template.md` (neu) nach Spec.
- `.forgejo/` entfernt; `CONTRIBUTING.md` (Digest-Abschnitt, grep-Befehl, Vier-Augen-Regel, Satz zur CI) und `.claude/skills/factory/SKILL.md` (Deployment `.github/`) angepasst.
- `core/internal/supervisor/{backups,datakey,ingress,terminal}_test.go`: Hilfsfunktionen `errorCode` und `testIngress` aus `//go:build unix`-Dateien in ungetaggte Testdateien verschoben – sie wurden auch von ungetaggten Tests benutzt, `GOOS=windows go vet ./...` schlug deshalb fehl (lief seit dem Ende der Codeberg-CI nirgends mehr).
- `web/finanzen/vite.config.ts`: `test.env.TZ = 'Europe/Berlin'` – vier finanzen-Tests erwarteten Berliner Uhrzeiten und scheiterten im Container (UTC), ebenso auf dem GitHub-Runner.
Prüfungen: `./scripts/check` – grün (als Teil von `scripts/ci`). `./scripts/ci` – grün, lokal ohne Go und ohne pnpm im PATH (wie der Runner), frischer Checkout ohne `node_modules`, ca. 3,5 min; Ausgabe zeigt „→ test release-sign …“, „→ windows vet and build“ und den Web-Teil (alle Pakete grün, e2e unit `# pass 102`, Build). Probe AK 3: `NODE_IMAGE` ohne Digest in `scripts/ci` → `TestImagesPinned` rot, zurückgesetzt → grün. `fab scan` über `.github/*`, `scripts/ci`, `packaging/workflow_test.go` zusätzlich mit der privaten Liste des Hauptcheckouts: keine Treffer in neuen Dateien (die drei Treffer in `CONTRIBUTING.md` sind das vorhandene die SSH-Adresse von GitHub).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Checkout nutzt `$GITHUB_SERVER_URL/$GITHUB_REPOSITORY` und `$GITHUB_SHA` (Umgebungsvariablen) statt `${{ github.sha }}`-Ausdrücken im Skript – gleiche Werte, aber ohne Ausdrucks-Einsetzung in Shell-Code.
- Issue-Formulare ohne `labels:`, weil die Labels auf GitHub noch nicht existieren.
- `pull_request_template.md` verlinkt `CONTRIBUTING.md` absolut, da relative Links in PR-Beschreibungen nicht auflösen.
- Lokaler Lauf mit einem vom Host-pnpm installierten `web/node_modules` kann mit `ERR_PNPM_UNEXPECTED_STORE` abbrechen (Kommentar in `scripts/ci`); auf dem Runner und in frischen Worktrees tritt das nicht auf.
- Nicht prüfbar vor dem Merge: echter Lauf auf GitHub (AK 8), Team `@vereinos/maintainers` anlegen, Ruleset mit Pflicht-Check `check`.
- Nachprüfzeile (Deployment: `.claude/`, `scripts/`, `packaging/`, `.github/`) nach dem Merge.

## Runde 2
Status: FERTIG
Commits: 91b8a7277 Pin Go and shellcheck in CI, fetch floor tag, widen guards
Geändert:
- `scripts/go-run`: neuer Schalter `VOS_PINNED_TOOLS=1` – überspringt Go/gofmt aus dem PATH und nimmt immer das Image mit Digest.
- `scripts/check`: `local_go()` (Go im PATH und kein `VOS_PINNED_TOOLS`) als gemeinsame Bedingung der drei Host-Test-Blöcke, damit sie genau dann laufen, wenn go-run das Image nimmt. shellcheck nimmt mit `VOS_PINNED_TOOLS` das gepinnte 0.11.0-Image. Der Web-Teil wird dann übersprungen, weil ihn `scripts/ci` im Node-Image ausführt (so kein doppelter Lauf, auch lokal mit pnpm).
- `scripts/ci`: `export VOS_PINNED_TOOLS=1`, Kommentar zum Grund (der Runner hat Go 1.26 und shellcheck 0.9.0).
- `.github/workflows/check.yml`: holt nach dem Checkout nur lesend den Tag aus `packaging/catalog-floor` (`git fetch --depth 1 origin refs/tags/v<floor>:refs/tags/v<floor>`, ohne Token, öffentliche URL).
- `packaging/workflow_test.go`: prüft `*.yml` und `*.yaml`. `wfWrite` erkennt jetzt `write` auch in der Flow-Schreibweise (`{ contents: write }`, `{contents: write, issues: read}`). `wfSecrets` erkennt jetzt auch `toJSON(secrets)` und `secrets: inherit`. Neue Gegenbeispiele für alle diese Fälle, außerdem ein Positivfall: `run: echo write` ist kein Fund.
- `packaging/digest_test.go`: `TestImagesPinned` prüft jetzt auch `.github/workflows/*.yaml`.
Prüfungen:
- `./scripts/check` im Worktree: grün.
- Nachstellung des ubuntu-24.04-Runners: Go 1.26 und shellcheck 0.9.0 im PATH, kein pnpm, keine git-Identität, leeres HOME ohne Go-Cache. Checkout genau wie im Workflow (`git init`, `fetch --depth 1 <sha>`, Floor-Tag holen; das Repo ist flach). Ergebnis: `./scripts/ci` ist grün in 5:50 min. Die Ausgabe zeigt gofmt, vet, Tests und Fuzz über das Image, außerdem „→ test release-sign, catalog-sign“, „→ test factory tools“, „→ test wiki-sync“, „→ shellcheck (Docker)“, Windows-Build und den Web-Teil (e2e unit `# pass 102`).
- Die dort gebauten Host-Testbinaries habe ich danach mit `-test.v` erneut laufen lassen. Alle PASS ohne SKIP: TestReleaseSign, TestInstallGuide, TestGetSh, TestInstallShTerminal, TestCatalogFloor (Tag geprüft), TestCatalogSign einschließlich `floor sources` und `floor tag` (Katalog vom Supervisor v2026.11.14 importiert), TestVerifySSHSigOpenSSH, TestToolsFlow und TestWikiSync.
Review-Punkte:
- Code 1 (Go des Runners): behoben über `VOS_PINNED_TOOLS`; mit Go 1.26 im PATH geprüft.
- Code 2 (shellcheck 0.9.0): behoben, gleicher Schalter; die Skripte selbst sind unverändert.
- Code 3 und die `*.yaml`-Lücke: behoben.
- Code 4 und Security 1 (Flow-Schreibweise bei `write`): behoben.
- Code 4 und Security 2 (`secrets: inherit`, `toJSON(secrets)`): behoben.
- Code 5 (keine Tags im flachen Checkout): direkt im Workflow behoben statt als Backlog-Folge, denn die Änderung ist klein und holt nur lesend einen Tag.
Hinweise für Reviewer:
- `VOS_PINNED_TOOLS` wirkt auch auf Skripte, die `scripts/ci` über go-run aufruft (z. B. catalog-sign im Test). Das ist gewollt.
- Den Floor-Tag-Namen liest der Workflow aus dem ausgecheckten PR-Inhalt. Das ist kein neues Risiko, denn der PR bestimmt `scripts/ci` ohnehin selbst. Der Wert steht in Anführungszeichen und wird nur als git-Refspec benutzt.
- Ohne Cache dauert der Lauf etwa 6 min, also deutlich unter AK 8 (30 min).
