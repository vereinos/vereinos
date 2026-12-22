## Runde 1
Status: FERTIG (Kriterien 7 und 8 erfüllt; 9 und 10 brauchen GitHub, sind vorbereitet und **noch offen**)
Commits: 13e8c7371 ci: run the parts of the check next to each other

Geändert:
- `scripts/ci`: nimmt einen Teil (`go`, `extras`, `windows`, `web-app`, `web-module`); ohne Argument alle nacheinander; unbekannter, leerer oder zweiter Teil = Exit 2
- `scripts/check`: Teile `go` und `extras`; ohne Argument dieselben Prüfungen in derselben Reihenfolge. Die Go-Zeilen sind nur eingerückt, der Block aus Baustein 1 ist unverändert
- `.github/workflows/check.yml`: ein Job je Teil, dazu der Sammeljob `check`
- `packaging/workflow_test.go`: Regeln für Teile, `needs`, Sammeljob, Verlauf, Tag und Web-Pakete
- `factory/tools/fab/pr_flow_test.go`: `merge-job` wartet, solange es den Lauf `check` noch nicht gibt
- `CONTRIBUTING.md`: nennt die Teile

Prüfungen: `./scripts/check` – grün (mit Web-Teil), `./scripts/ci` ohne Argument – grün. Nichts gepusht, `.claude/` nicht berührt und auch nicht nötig.

### Probe wie auf GitHub (lokal)
Alle fünf Jobs liefen gleichzeitig: je Job die `run`-Schritte aus `check.yml` in einem leeren Ordner, flacher Abruf aus einer lokalen Kopie des Repos, eigener leerer Go-Zwischenspeicher. Alle Exit 0: windows 46 s, web-module 163 s, go 170 s, web-app 171 s, extras 219 s. Der Rechner hat 24 Kerne; die Zeiten sagen nichts über GitHub.

### Kriterium 7: es fehlt nichts
- Die `→`-Zeilen der fünf Teile sind gleich denen von `./scripts/ci` ohne Argument (`diff` leer).
- Gegenüber `scripts/ci` **vor** der Änderung gibt es zwei Unterschiede, beide nur in der Ausgabe: `→ web: übersprungen (pnpm/node_modules fehlt)` entfällt (irreführend, der Web-Teil lief danach im Node-Image), und aus `→ web UI (…)` werden zwei Zeilen, eine je Web-Teil.
- Go: gleiche Paketliste, 163 `ok` in `go` und 3 aus den Fuzz-Läufen in `extras`, vorher 166 in einem Lauf.
- Web, vorher = nachher:

| Paket | Testdateien | Tests | Teil |
|---|---|---|---|
| ui | 10 | 121 | web-app |
| topbar | 6 | 191 | web-app |
| app | 144 | 3638 | web-app |
| e2e (`unit`) | – | 103 | web-app |
| chat | 19 | 272 | web-module |
| imkerei | 84 | 2280 | web-module |
| beitraege | 18 | 535 | web-module |
| spenden | 22 | 475 | web-module |
| finanzen | 49 | 1620 | web-module |

Typen in allen neun Paketen. Vite-Bauläufe 8 = 3 (app, topbar zweimal) + 5 (Module).

### Wo die drei besonderen Prüfungen laufen: alle in `extras`
Im Go-Image fehlen `git` und `ssh-keygen`, deshalb überspringen sich `TestCatalogSign` und `TestPublishedDigestsMatchHistory` im Teil `go`, wie schon vorher. Wirklich laufen sie in `extras`, als Testprogramme direkt auf dem Rechner. Diese Programme melden nur `PASS`, Übersprungenes sähe man dort nicht. Deshalb habe ich sie im Ordner des `extras`-Laufs (blob-loser Klon, nur das eine Tag) mit `-test.v` wiederholt:
- `TestCatalogSign`: 41 × PASS, 0 × SKIP, darunter `floor_sources/filter`, `floor_sources/replace` und `floor_tag`, die das Tag brauchen.
- `TestPublishedDigestsMatchHistory`: PASS mit `VOS_REQUIRE_GIT_HISTORY=1`, nicht übersprungen.
- `scripts/check-published-digests`: „matches the Git history“ im Protokoll von `extras`.
- `TestCatalogFloor`, `TestReleaseSign`, `TestInstallGuide`, `TestGetSh`, `TestInstallShTerminal`: PASS, kein SKIP, Tag geprüft.

Fehlt das Tag auf GitHub, bricht schon der Schritt `checkout` ab. Fehlt der Verlauf, wird `extras` rot.

### Kriterium 8
`TestCheckWorkflowParts` prüft `check.yml` und dann je Unterfall eine kaputte Fassung: Teil ohne Job, Teil nicht in `needs`, `if: always()` fehlt, `history` fehlt oder steht nach `scripts/ci`, Variable fehlt, Tag fehlt in `go` oder `extras`. Dazu `if:` oder `continue-on-error:` an einem Teil. `TestCheckWorkflowGate` führt das Skript des Sammeljobs mit den Ergebnissen failure, skipped, cancelled, fehlend und leer aus. `TestWebParts` verlangt jedes Paket in genau einem Web-Teil und jeden Bau genau einmal. `TestCheckWorkflowHistory` ist in `TestCheckWorkflowParts` aufgegangen und gilt jetzt für den Job `extras`.

### Kriterium 9: Anleitung für den Probe-Zweig (offen, nur mit Ja des Maintainers)
In Runde 3 neu gefasst, lokal ausprobiert, nicht auf GitHub. Alles läuft in einer eigenen Kopie (`$PROBE`), damit nichts davon in den Job-Branch gerät. Name und Adresse für die Commits kommen aus dem Worktree. Vor jedem Push prüft `fab scan --private-only` im Hauptcheckout (nur dort liegt die private Liste) alle Commits, die der Push veröffentlicht.

**Die Skripte nie direkt einfügen, weder ins Bash-Werkzeug noch in ein Terminal, und nie per Heredoc an `bash` geben.** In einer `&&`-Kette, wie sie das Bash-Werkzeug baut, wirkt `set -e` nicht: Dann würde trotz Treffer gepusht, und nach einem gescheiterten `clone` liefe der Rest im aktuellen Ordner. Immer als Datei außerhalb des Repos mit `bash <Datei>` starten, die Variablen im selben Aufruf exportieren, alle Pfade absolut. Beide Skripte liegen fertig neben dieser Datei (`probe-1.sh`, `probe-2.sh`); unten steht derselbe Inhalt.

Probe 1, Teil `windows` absichtlich rot. Aufruf:

```sh
export WT=<Worktree des Jobs> ROOT=<Hauptcheckout> PROBE=<neuer Ordner, den es noch nicht gibt> RUN=<Ordner außerhalb des Repos>
cp "$ROOT/factory/jobs/check-auf-github-parallel-pruefungen-sch-57d9/probe-1.sh" "$RUN/" && bash "$RUN/probe-1.sh"
```

`probe-1.sh`:

```sh
#!/usr/bin/env bash
# Probe 1: Teil "windows" absichtlich rot. Pusht einen Branch und legt einen
# Pull Request an, nur mit Ja des Maintainers. Nur als Datei starten
# (bash <Datei>), nie einfügen: in einer &&-Kette wirkt set -e nicht.
set -euo pipefail
: "${WT:?Worktree des Jobs}" "${ROOT:?Hauptcheckout}" "${PROBE:?neuer Ordner}"

git clone -q -b factory/check-auf-github-parallel-pruefungen-sch-57d9 "$WT" "$PROBE"
cd "$PROBE"
name=$(git -C "$WT" config user.name); git config user.name "$name"
mail=$(git -C "$WT" config user.email); git config user.email "$mail"
url=$(git -C "$WT" remote get-url github); git remote add github "$url"
git fetch -q github main
git switch -q -c probe/check-parts

sed -i 's/^\t\techo "→ windows vet and build"$/&\n\t\tfalse # probe: red on purpose/' scripts/ci
sed -i 's/^func TestPartCalls(/func probeOffPartCalls(/' packaging/workflow_test.go
test "$(git diff --numstat | tr '\t\n' '  ')" = "1 1 packaging/workflow_test.go 1 0 scripts/ci "
git commit -qam "probe: windows part red on purpose"

# Alles, was der Push veröffentlicht, auf Privates prüfen.
hist=$(mktemp "$ROOT/.cache/probe.XXXXXX"); trap 'rm -f "$hist"' EXIT
git log -p --text --format='%an %ae%n%cn %ce%n%B' github/main..HEAD > "$hist"
test -s "$hist"
(cd "$ROOT" && ./scripts/go-run go run ./factory/tools/fab scan --private-only ".cache/${hist##*/}")

git push github probe/check-parts
gh pr create --repo vereinos/vereinos --draft --base main --head probe/check-parts \
  --title "Probe: check wird rot (nicht mergen)" --body "Nur zum Nachweis, wird geschlossen."
```
Erwartet: `windows` failure, die anderen vier success, `check` **failure**. Adresse notieren. Den Lauf zu Ende laufen lassen, sonst bricht der nächste Push ihn ab. Die zweite `sed`-Zeile ist nötig: `TestPartCalls` bemerkt das `false`, sonst würde auch `go` rot.

Probe 2, Teil `windows` übersprungen. Aufruf, mit demselben `PROBE` wie bei Probe 1:

```sh
export WT=<Worktree des Jobs> ROOT=<Hauptcheckout> PROBE=<Ordner aus Probe 1> RUN=<Ordner außerhalb des Repos>
cp "$ROOT/factory/jobs/check-auf-github-parallel-pruefungen-sch-57d9/probe-2.sh" "$RUN/" && bash "$RUN/probe-2.sh"
```

`probe-2.sh`:

```sh
#!/usr/bin/env bash
# Probe 2, nach Probe 1: Teil "windows" übersprungen. Pusht auf denselben
# Branch, nur mit Ja des Maintainers. Nur als Datei starten (bash <Datei>),
# nie einfügen: in einer &&-Kette wirkt set -e nicht.
set -euo pipefail
: "${ROOT:?Hauptcheckout}" "${PROBE:?Ordner aus Probe 1}"

cd "$PROBE"
test "$(git branch --show-current)" = probe/check-parts
git revert --no-edit HEAD
sed -i 's/^  windows:$/&\n    if: false/' .github/workflows/check.yml
sed -i 's/^func TestCheckWorkflowParts(/func probeOffCheckWorkflowParts(/' packaging/workflow_test.go
test "$(git diff --numstat | tr '\t\n' '  ')" = "1 0 .github/workflows/check.yml 1 1 packaging/workflow_test.go "
git commit -qam "probe: windows part skipped"

# Alles, was der Push veröffentlicht, auf Privates prüfen.
hist=$(mktemp "$ROOT/.cache/probe.XXXXXX"); trap 'rm -f "$hist"' EXIT
git log -p --text --format='%an %ae%n%cn %ce%n%B' github/main..HEAD > "$hist"
test -s "$hist"
(cd "$ROOT" && ./scripts/go-run go run ./factory/tools/fab scan --private-only ".cache/${hist##*/}")

git push github probe/check-parts
```
Erwartet: `windows` skipped, die anderen vier success, `check` **failure**, im Protokoll `"result": "skipped"`. Auch hier ist die zweite `sed`-Zeile nötig: Sonst findet `TestCheckWorkflowParts` das `if: false`, `go` wird rot, und `check` wäre aus dem falschen Grund rot.

Danach aufräumen: `gh pr close <Nr> --repo vereinos/vereinos`, `git -C "$PROBE" push github --delete probe/check-parts`, Ordner `$PROBE` löschen. Adressen beider Läufe hier eintragen: **noch offen**.

### Kriterium 10
- Vorher, die letzten acht grünen Läufe auf GitHub in Minuten: 15,7 / 14,2 / 13,0 / 16,9 / 17,2 / 23,6 / 15,0 / 17,8 (Median 16,3).
- Nachher: **noch offen**, mindestens drei grüne Läufe des neuen Workflows (der Pull Request des Jobs, der Lauf auf `main` danach, ein weiterer). Abfragen:

```sh
gh run list --repo vereinos/vereinos --workflow check --status success --limit 8 --json databaseId,event,startedAt,updatedAt \
  --jq '.[]|[.databaseId,.event,(((.updatedAt|fromdate)-(.startedAt|fromdate))/60)]|@tsv'
```
- `merge-job` wartet richtig: Der neue Fall in `TestPRFlow` antwortet zuerst ohne Lauf `check`, dann grün; gemergt wird erst danach. Das ist mit dem nachgebauten `gh` belegt, auf GitHub zeigt es der Pull Request des Jobs.

Hinweise für Reviewer:
- Sammeljob: Er vergleicht `join(needs.*.result, ' ')` mit fünfmal `success`. Kommt ein Teil dazu, muss die Zeile mit; `TestCheckWorkflowGate` wird sonst rot.
- Reihenfolge beim Bau: erst app, dann topbar, weil der Bau der app den gemeinsamen Zielordner leert (wie bisher in `web/package.json`).
- `go` und `extras` übersetzen auf GitHub getrennt, ein gemeinsamer Zwischenspeicher ist laut Spec nicht gewollt. Das kostet etwas Rechenzeit, nicht Wartezeit.
- Im Worktree liegen von den Läufen ignorierte Dateien (`node_modules`, `.cache`, gebaute Oberflächen).
- Der Pull Request ändert `.github/workflows/`; der Maintainer mergt ihn deshalb im Browser.

## Runde 2
Status: FERTIG (Kriterien 9 und 10 brauchen GitHub und sind **noch offen**)
Commits: b01326e89 packaging: test what each part of scripts/ci really runs

Geändert:
- `packaging/workflow_test.go`: neuer Test `TestPartCalls`, strengere Regel für die Variable, kein `name:` an den Teil-Jobs
- `build.md`: Anleitung zu Kriterium 9 oben an ihrer Stelle ersetzt

Prüfungen: `./scripts/check` – grün (mit Web-Teil).

Review-Punkte:
- Code 1 und 2, behoben: `TestPartCalls` startet das echte `scripts/ci` mit Attrappen für `scripts/check`, `scripts/go-run`, `docker` und `pnpm` und vergleicht die Aufrufe je Teil und ohne Argument mit der Sollliste. Das Skript für den Node-Container läuft dabei wirklich. Zusätzlich lässt der Test jeden Aufruf einmal scheitern; `scripts/ci` muss dann rot sein.
- Code 3, behoben: Verlangt wird der zusammenhängende Block aus `env:`, Variable und `run: ./scripts/ci extras`. Neuer Fall „Variable am falschen Schritt“.
- Code 4 und Security 4, behoben: `name:` ist an jedem Teil-Job verboten, neuer Fall mit `name: check`.
- Security 1 bis 3, behoben in der Anleitung: `false` statt `exit 1`, Identität aus dem Worktree, `set -eu`, Prüfung auf Privates vor jedem Push.

Gegenprobe in einer Kopie, je eine Änderung, danach `go test ./packaging -run 'Workflow|Part'`. Unverändert grün, alle 14 Änderungen rot:
- `scripts/ci`: Modul-Listen an `web-app`; `extras` ruft `check go`; `go vet` für Windows gelöscht oder mit `|| true`; `typecheck` gelöscht; `test` gelöscht oder mit `|| true`; Bau-Schleife leer; `unit`-Argument weg; `sh -uc` statt `sh -euc`
- `check.yml`: Variable am Schritt `history`; `name: check` an `go` und an `windows`; Schritt `history` gelöscht

Proben lokal: beide Blöcke liefen wie abgedruckt, nur die Adresse des Remotes zeigte auf ein lokales Repo und `gh` war eine Attrappe. Nichts ging an GitHub. Die Prüfung auf Privates lief echt im Hauptcheckout, ohne Treffer; ihre Datei unter `.cache/` ist wieder weg. Scheitert sie (nachgestellt), endet der Block mit Exit 1 vor dem Push.

| Stand | windows | go | extras (mit shellcheck v0.11.0) |
|---|---|---|---|
| Probe 1 | Exit 1 | Exit 0 (zweiter Lauf, siehe Hinweis) | Exit 0 |
| Probe 2 | auf GitHub übersprungen | Exit 0 | Exit 0 |

Die Web-Teile habe ich für die Proben nicht wiederholt, beide Proben ändern dort nichts. Dass der Sammeljob bei `failure` und `skipped` rot ist, zeigt lokal `TestCheckWorkflowGate`.

Hinweise für Reviewer:
- Der erste Lauf von `go` zu Probe 1 war rot: `TestBrowsercheckCore` in `core/cmd/vos-testcore` (Fall „core stopped“, `core.log` leer), während mehrere Teile gleichzeitig auf demselben Rechner liefen. Der zweite Lauf war grün. Dieser Job ändert dort nichts; vermutlich ein zeitabhängiger Test unter Last, die Ursache habe ich nicht untersucht. Wird bei der Probe auf GitHub außer `windows` auch `go` rot, zuerst dort nachsehen.
- Kommt ein Paket mit eigenem Skript `unit` dazu, muss es in `scripts/ci` und in der Sollliste von `TestPartCalls` stehen; die Paketlisten selbst liest der Test aus `scripts/ci`, `TestWebParts` hält sie am Workspace fest.

## Runde 3
Status: FERTIG (Kriterien 9 und 10 brauchen GitHub und sind **noch offen**)
Commits: 0af7f0b23 packaging: skip TestPartCalls on Windows like the other sh tests

Geändert:
- `packaging/workflow_test.go`: `TestPartCalls` nutzt `needSh` und überspringt damit Windows
- `probe-1.sh`, `probe-2.sh` (neu, im Job-Ordner, nicht in Git) und die Anleitung zu Kriterium 9 oben

Prüfungen: `./scripts/check` – grün (mit Web-Teil).

Review-Punkte:
- Security 1 (hoch), behoben: beide Blöcke sind eigenständige Skripte mit `set -euo pipefail`, Start nur als Datei außerhalb des Repos, Warnung vor dem Einfügen in der Anleitung und im Kopf der Skripte. Zusätzlich brechen sie bei fehlenden Variablen ab, und Probe 2 verlangt den Branch `probe/check-parts` in `$PROBE`.
- Code 1 (niedrig), behoben. Unter Windows nicht ausprobiert.

Test der unveränderten Skripte, als Datei in einer `&&`-Kette gestartet, mit lokalem Ersatz-Remote, nachgebautem Hauptcheckout mit offener Änderung und Attrappen für `gh` und `fab scan`:

| Fall | Exit | Push |
|---|---|---|
| Probe 1, Prüfung auf Privates meldet Treffer | 1 | nein, kein `gh`-Aufruf |
| Probe 1, `clone` scheitert | 128 | nein, Hauptcheckout unverändert |
| Probe 1, `PROBE` fehlt | 1 | nein |
| Probe 1, alles gut | 0 | ja, ein `gh`-Aufruf |
| Probe 2, Treffer | 1 | nein, Branch unverändert |
| Probe 2, `PROBE` zeigt auf den Hauptcheckout oder fehlt als Ordner | 1 | nein |
| Probe 2, alles gut | 0 | ja |

Die Prüfdatei unter `.cache/` war nach jedem Lauf weg. Nichts ging an GitHub.

## Ergebnis der Probe auf GitHub (2026-12-22, Pull Request 73, geschlossen, Zweig gelöscht)

Kriterium 9, beide Male `check` rot und Merge gesperrt:
- `windows` absichtlich rot: https://github.com/vereinos/vereinos/actions/runs/51150646783 (vier Teile grün, `windows` failure)
- `windows` übersprungen (`if: false`): https://github.com/vereinos/vereinos/actions/runs/51152217268 (vier Teile grün, `windows` skipped)

Kriterium 10, drei grüne Läufe mit dem Stand 0af7f0b23:
- 4:21 https://github.com/vereinos/vereinos/actions/runs/51154445602
- 6:16 https://github.com/vereinos/vereinos/actions/runs/51155528141
- 5:38 https://github.com/vereinos/vereinos/actions/runs/51156950904
Vorher: Median 16,3 Minuten (acht Läufe), letzter Lauf auf `main` 14:10.

Vollständigkeit (Protokolle von Lauf 51088365635 auf `main` und 51155528141 verglichen): 166 Go-Pakete ok / 166, Web-Testzahlen gleich, 8 / 8 Web-Bauläufe, e2e-Zahlen gleich, Prüfung der Fingerabdrücke und fab scan gleich, keine FAIL-Zeile. Unterschiede nur in zwei Überschriften und darin, dass „web: übersprungen (pnpm/node_modules fehlt)“ entfällt.

Der Lauf ließ sich nicht wiederholen (`gh run rerun` abgelehnt); Lauf 2 und 3 stammen von leeren Commits.

Gemessene Zeiten, vom Maintainer als Nachweis angenommen (2026-12-22): vorher 14:10 Minuten (letzter Lauf auf `main`), nachher 4:21, 6:16 und 5:38 Minuten.
