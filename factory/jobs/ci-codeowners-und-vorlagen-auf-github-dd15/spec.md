# CI, CODEOWNERS und Vorlagen auf GitHub

## Ziel
Das Projekt liegt öffentlich auf GitHub, die CI liegt aber noch als `.forgejo/workflows/check.yml` für das archivierte Codeberg-Repo da und läuft nirgends. Pull Requests von Fremden werden also nicht automatisch geprüft, Meldende landen ohne Vorlage im leeren Issue, und `CONTRIBUTING.md` verlangt eine „zweite Person“, die es nicht gibt. Danach prüft GitHub jeden Pull Request mit `./scripts/check` (ohne Schreibrechte, ohne Geheimnisse), Issues haben verständliche Vorlagen, Sicherheitsmeldungen gehen privat, und die Vier-Augen-Regel ist ehrlich formuliert.

## Umfang
1. **`scripts/ci`** (neu, POSIX sh, in die shellcheck-Liste von `scripts/check`): die ganze CI-Logik, lokal genauso lauffähig (Linux mit Docker). Ablauf: (a) `./scripts/check`; (b) Windows-Build: `GOOS=windows` vet und build von `./core/cmd/...` über `scripts/go-run` (Umgebung an den Container weiterreichen, z. B. `go-run env GOOS=windows go vet ./...`, oder go-run um `GOOS` ergänzen); (c) Oberfläche in `docker.io/library/node:22@sha256:63538dfe…` (derselbe Digest wie `NODE_IMAGE` in `scripts/release`, Kommentar mit Datum), als eigener Benutzer, `HOME=/tmp`: `corepack enable`, in `web/` `pnpm install --frozen-lockfile`, `pnpm typecheck`, `pnpm test`, `pnpm --filter @vereinos/e2e unit`, `pnpm build`. Reihenfolge (a) vor (c), damit `scripts/check` den Web-Teil nicht doppelt ausführt.
2. **`.github/workflows/check.yml`**: `name: check`; Auslöser `pull_request` und `push` auf `main`, **ohne** Pfadfilter; oberste Ebene `permissions: contents: read` (sonst nichts); `concurrency` je Ref mit `cancel-in-progress` nur für Pull Requests; **ein** Job, Schlüssel und `name: check` (stabiler Name für das Ruleset), `runs-on: ubuntu-24.04`, `timeout-minutes: 45`. Schritte: Checkout als schlichter `git init`/`git fetch --depth 1 origin ${{ github.sha }}` (wie bisher, keine fremde Action; `persist-credentials` entfällt so, es wird kein Token verwendet), dann `./scripts/ci`. Auf dem Runner gibt es Docker, git, ssh-keygen und `script`, aber kein Go im PATH: `scripts/check` nimmt also den Docker-Weg und führt zusätzlich die Host-Tests (Release-Signatur, Fabrik-Werkzeuge, wiki-sync) aus. Annahme: Werden doch Actions nötig, dann nur mit voller Commit-SHA plus Versionskommentar, SHA gegen das echte Upstream-Repo geprüft (`git ls-remote`), nie aus dem Gedächtnis.
3. **Wächter-Test `packaging/workflow_test.go`** (tabellengetrieben, mit Gegenbeispielen) über `.github/workflows/*.yml`: kein `pull_request_target`, kein `workflow_run`; `permissions:` auf oberster Ebene vorhanden und ohne `write`/`write-all`; jede `uses:`-Zeile hat eine 40-stellige Hex-SHA; kein `secrets.`; keine `paths:`/`paths-ignore:`; mindestens ein Workflow mit Job `check`.
4. **`packaging/digest_test.go`**: Muster `.forgejo/workflows/*.yml` → `.github/workflows/*.yml`; `scripts/ci` fällt unter `scripts/*` (Digest-Pflicht für `docker run`).
5. **`.forgejo/` entfernen** und Verweise richten: `CONTRIBUTING.md` (Abschnitt Images/Digests: `image:`-Zeilen bzw. `docker run` in `.github/workflows/` und `scripts/ci`; `grep`-Befehl ohne `.forgejo`; Hinweis „die CI nutzt golang:1.27-alpine“ entfällt, die CI nutzt jetzt `scripts/go-run`), `.claude/skills/factory/SKILL.md` (Deployment: `.forgejo/` → `.github/`). Historische Backlog-Zeilen bleiben unverändert.
6. **`.github/CODEOWNERS`**: Kopfkommentar (Zweck; kein Pflicht-Review, solange es nur einen Maintainer gibt), Einträge für `/docs/architektur.md`, `/LICENSE`, `/SECURITY.md`, `/.claude/`, `/sdk/`, `/packaging/`, `/.github/`. Eigentümer: Annahme Team `@vereinos/maintainers` (legt der Maintainer an, siehe Offene Fragen) – so steht kein persönlicher Name im Repo, und eine Vertretung kommt später nur ins Team.
7. **Issue-Vorlagen** als GitHub-Formulare in `.github/ISSUE_TEMPLATE/`: `fehler.yml` (Was wollten Sie tun? Was ist passiert? Version aus Einstellungen → Über, Gerät/Browser, optional Bildschirmfoto), `wunsch.yml` (Was möchte Ihr Verein erreichen? Wie machen Sie es heute?), `config.yml` mit `blank_issues_enabled: false` und Kontakt-Links: „Sicherheitslücke melden (nicht öffentlich)“ → `SECURITY.md` auf GitHub, Mail kontakt@vereinos.org. Jede Vorlage oben ein deutlicher Hinweis: keine Mitgliederdaten, Namen, Passwörter, Schlüssel oder Bildschirmfotos mit solchen Daten. Sprache: Deutsch, Sie-Form, Alltagswörter, keine Fachbegriffe.
8. **`.github/pull_request_template.md`** (Deutsch): Was und warum, Verweis auf `CONTRIBUTING.md`, Häkchen „`./scripts/check` grün“, „Texte über i18n (de + en)“, „keine personenbezogenen Daten, Geheimnisse oder privaten Pfade/Hosts“, „neue Abhängigkeit begründet“.
9. **`CONTRIBUTING.md`**, Satz „… brauchen immer eine zweite Person“ ersetzen: Änderungen an `docs/architektur.md`, `LICENSE`, `SECURITY.md`, `.claude/` (und den CODEOWNERS-Pfaden) brauchen die ausdrückliche Freigabe des Maintainers und eine Zeile unter „Nachträglich prüfen“ in `factory/backlog.md`, bis es eine zweite Person gibt; dann gilt wieder das Vier-Augen-Prinzip. Dazu ein Satz zur CI (läuft bei jedem Pull Request, lokal `./scripts/ci`).

## Nicht im Umfang
- Merge-Ablauf der Fabrik über Pull Requests (paralleler Job `fabrik-mergt-ueber-pull-requests-aecd`).
- GitHub-Einstellungen (Ruleset, Actions-Freigabe für Fremde, Workflow-Rechte, Team, privates Melden) – macht der Maintainer.
- `.github/dependabot.yml`, Caching (`actions/cache`), Matrix-Builds, Release-Bau in der CI.
- **Browsercheck in der CI: nein.** Er baut Modul-Images und startet Playwright in Docker, dauert Minuten und hängt an Browser-Timing; als Pflicht-Check würde er fremde Pull Requests an Flakes scheitern lassen. Er bleibt lokal vor Releases und bei Oberflächen-Jobs (`docs/browserpruefung.md`).
- Inhaltliche Änderung an `SECURITY.md`; keine Migration.

## Akzeptanzkriterien
1. `./scripts/check` grün; `./scripts/ci` läuft lokal (Linux, Docker, ohne lokales Go) vollständig grün durch und zeigt dabei „→ test release-sign“ und den Web-Teil.
2. `packaging/workflow_test.go` schlägt für Gegenbeispiele fehl (je eins: `pull_request_target`, `uses: actions/checkout@v4`, `permissions: write-all`, fehlende `permissions`, `secrets.X`, `paths:`) und ist für den echten Workflow grün.
3. `TestImagesPinned` prüft `.github/workflows/*.yml` und `scripts/ci`; ein Image ohne `@sha256:` in `scripts/ci` lässt ihn fehlschlagen (Probe von Hand).
4. `.forgejo/` ist weg; `grep -rn forgejo` außerhalb von `factory/` und `docs/konfiguration.md` (Vorbild-Erwähnung) findet nichts.
5. Der Workflow enthält keine Geheimnisse, keinen Token-Einsatz, keine Pfadfilter; Job-Name ist genau `check`.
6. Ein Zeilentest (im selben Testfile, ohne YAML-Bibliothek) prüft je Formular in `.github/ISSUE_TEMPLATE/` die obersten Schlüssel `name:`, `description:`, `body:` und den Datenhinweis („Passwörter“, „Mitgliederdaten“); `config.yml` hat `blank_issues_enabled: false` und den Link auf `SECURITY.md`. `fab scan .github` ist grün; außer kontakt@vereinos.org und `github.com/vereinos/vereinos` stehen keine Adressen, Namen, Hosts oder lokalen Pfade darin.
7. `CONTRIBUTING.md` enthält den „zweite Person“-Satz nicht mehr, sondern die neue Regel aus Umfang 9.
8. Nach dem Merge (Maintainer): erster Pull Request zeigt den Check `check` grün; Laufzeit unter 30 Minuten.

## Sicherheit & Datenschutz
- `pull_request` läuft bei Forks ohne Geheimnisse und mit nur lesendem Token; `pull_request_target` ist per Test verboten, weil es fremden Code mit Schreibrechten ausführen würde.
- Keine Actions von Dritten (Lieferkette, CRA); alle Images per Digest.
- Issue-Vorlagen warnen vor Mitgliederdaten, Passwörtern und Schlüsseln; Sicherheitsmeldungen führen weg vom öffentlichen Issue zu `SECURITY.md`.
- Repo öffentlich: keine Personennamen, privaten Mailadressen, Hosts oder lokalen Pfade in neuen Dateien.
- Berührt `.claude/`, `scripts/`, `packaging/`, `.github/` → Nachprüfzeile (Deployment) nach dem Merge.

## Vorbild
Home Assistant und YunoHost: Issue-Formulare mit `blank_issues_enabled: false` und Kontakt-Link für Sicherheitsmeldungen. Eigene bisherige CI: Checkout ohne fremde Action.

## Später
- `dependabot.yml` für GitHub-Actions/npm/Go (Gruppierung), falls gewünscht.
- Browsercheck als nächtlicher, nicht verpflichtender Lauf.
- Vertretung, zweiter Release-Schlüssel, Notfallzugang (Backlog „Vertretung“, Entscheidung Maintainer).

## Offene Fragen
- GitHub-Handle des Maintainers ist aus öffentlichen Daten nicht ermittelbar (Commits nicht mit einem Konto verknüpft, keine öffentlichen Org-Mitglieder). Gebaut wird mit Team `@vereinos/maintainers`; der Maintainer legt das Team mit Schreibrecht an (oder nennt seinen Handle, dann wird nur CODEOWNERS angepasst).
