## Runde 1
Status: FERTIG
Commits: 7dfae505c Add factory tools, private-data scan and factory state file; 0bfbc006b Test job id short forms in fab
Geändert:
- `factory/tools/fab/` (main, board, backlog, id, select, scan + Tests) – Go-Befehl nur mit Standardbibliothek: `board add|set|get`, `backlog start|done`, `id`, `select`, `scan [--redact]`; `Select` ist der eine Ort für die Archivregel
- `factory/tools/new-job`, `set-status`, `merge-job`, `archive` – POSIX-sh-Werkzeuge, ROOT über `git rev-parse --git-common-dir`, `fab` über `$VOS_FAB` oder `./scripts/go-run`
- `factory/scan-allow.txt` – zwei Ausnahmen mit Grund (Codeberg-noreply-Domain; Mailinglisten-Adresse, die Teil einer Quell-URL in der Recherche ist – Schwärzen hätte den Link zerstört)
- `factory/scan-private.example` – Vorlage mit erfundenen Werten
- `factory/stand.md` – Übergabedatei, 45 Zeilen, Erstbefüllung aus Backlog, Projektführung, `git tag`/`git log`
- `.gitignore` – `/factory/board.json` raus, `/factory/scan-private.txt` rein, Kommentar zum Archiv
- `scripts/check` – gofmt auch über `factory`, `fab scan`, Flow-Test auf dem Rechner ohne lokales Go (Muster TestReleaseSign), Shell-Werkzeuge in der shellcheck-Liste
- `factory/README.md` – Dateitabelle (board.json/jobs als Archiv), Abschnitte „Werkzeuge“ und „Prüfung auf Privates“
- `.claude/skills/factory/SKILL.md` – „Job anlegen“, Status setzen, „Merge-Ablauf“ über die Werkzeuge; „nicht in Git“ entfällt; stand.md am Sitzungsende
- `CLAUDE.md` – Befehle `factory/tools/*` und `fab scan`, Lesereihenfolge projektfuehrung → stand.md
- `docs/projektfuehrung.md` – stand.md als Schritt 3, Absatz „liegen nur lokal“ ersetzt, feste Regeln (a)–(d) ergänzt
Prüfungen: ./scripts/check – grün (inkl. `→ test factory tools (git of this system)` und `→ fab scan: 12 Dateien geprüft, keine Treffer`; Web übersprungen, kein node_modules im Worktree)
Review-Punkte: – (Runde 1)

Akzeptanzkriterien:
- AK1–4: Tabellengetriebene Tests in `select_test.go`, `scan_test.go` (je Muster Treffer und Nicht-Treffer, Datum, Version, 192.0.2.7, a@example.org, Platzhalter `AGE-SECRET-KEY-PQ-1…`, echter Schlüssel aus `age.GenerateX25519Identity`), `board_test.go`, `backlog_test.go`. Exit 0/1/2 in `TestCmdScan`.
- AK5: `flow_test.go` (`TestToolsFlow`): Testbinary dient über `VOS_FAB_TEST_AS_FAB=1` selbst als `fab`. Fälle: merge (no-ff, Worktree/Branch weg, Board merged mit Commit, Backlog `[x]` + Nachprüfzeile, Berichte geschwärzt in Git, main sauber), dirty main (`needs-human`, „main nicht sauber“, main unbewegt), new-job nicht auf main, archive/merge-job ohne private Liste. Übersprungen ohne git/sh (Go-Image hat kein git; `scripts/check` führt ihn dann auf dem Rechner aus).
- AK6: Mit `factory/jobs/x/spec.md` (Inhalt `[geschwärzt]`) liefert `fab scan` Exit 1 („email use…“), `scripts/check` bricht damit ab. Danach wieder entfernt.
- AK7: Kopie von `ROOT/factory/jobs` und `board.json` in ein Temp-Repo im Scratchpad, dort `archive --all --dry-run`: 2319 Dateien ausgewählt, 212 Treffer in 60 Dateien (mit den beiden Ausnahmen; ohne sie 215 in 62). `fab scan --redact` auf die Auswahl: 212 Schwärzungen in 60 Dateien; danach `fab scan` Exit 0, keine Treffer. Anschließend `archive --all` im Temp-Repo: Commit „factory: archive job reports“ mit 2319 Dateien. ROOT unverändert (Prüfsumme über alle Dateien in `factory/jobs` und `board.json` vorher = nachher). Die private Liste im Temp-Repo enthielt nur, was ich ableiten konnte (Domain aus dem Heimatpfad und den Benutzerteil); die vollständige Liste kennt nur der Orchestrator, die Zahlen nach seinem Lauf werden also höher sein.
- AK8: `git grep -iF` nach diesen Begriffen auf dem Branch: keine Treffer. Mit der vollständigen privaten Liste bitte vor dem Merge noch einmal prüfen.
- AK9: `git grep -e /tmp/claude -e /home/ -- factory/tools` leer (Muster und Testwerte sind dafür zusammengesetzt bzw. mit Zeichenklassen geschrieben). Werkzeuge laufen aus ROOT und aus Worktrees (Flow-Test ruft `set-status` aus dem Worktree auf).

Hinweise für Reviewer:
- Ausnahmen in `scan-allow.txt` vergleichen wörtlich mit dem gefundenen Wert; `email-domain` gilt für die Domain und ihre Subdomains.
- Überlappende Treffer werden zu einem Platzhalter; Treffer innerhalb von `[geschwärzt]` zählen nicht, deshalb ist `--redact` idempotent. Heimatpfade werden nur im Namensteil geschwärzt (`/…/[geschwärzt]/x`), damit Berichte lesbar bleiben.
- `fab board` hält unbekannte Felder und die Schlüsselreihenfolge von board.json (eigener geordneter JSON-Typ), schreibt atomar und behält den Dateimodus. Ungültige Angaben ändern nichts.
- `merge-job` nimmt das `archive` aus ROOT, falls vorhanden, weil der Worktree während des Ablaufs entfernt wird; zusätzlich `--closes <NN>` für „Closes #NN“ (aus SKILL.md, nicht in der Spec). Konflikt mit main → `needs-human`, der Orchestrator startet dann den builder und ruft `merge-job` erneut auf.
- Nicht in der Spec, aber nötig: `fab select` (für archive) und `fab board get` (Titel für merge-job). `backlog done` liest Titel und Merge-Commit für die Nachprüfzeile vom Board.
- `fab scan` prüft den Arbeitsbaum, nicht nur Versioniertes (AK6 verlangt das). Im Hauptcheckout meldet `scripts/check` deshalb Treffer in noch nicht archivierten lokalen Berichten, bis `archive --all` gelaufen ist.

Hinweise für den Orchestrator (nach dem Merge):
- Ein Hostname der Test-VM steht schon in der versionierten `factory/backlog.md` (Zeilen zum VM-Test vom 2026-12-07/08). Kommt er in `scan-private.txt`, wird `scripts/check` auf main rot, bis die Stellen geschwärzt oder umformuliert sind (z. B. `fab scan --redact factory/backlog.md` oder „Test-VM“). Dasselbe gilt für jeden anderen privaten Begriff in versionierten `factory/*.md`.
- `scan-private.txt` keine allgemeinen Wörter oder Wortteile aufnehmen lassen (Groß- und Kleinschreibung egal, Teilwörter treffen mit).
- Die Backlog-Zeile „Release signieren und Tag setzen (Mensch)“ ist mit `v2026.12.4` erledigt, aber noch `[ ]`; stand.md weist darauf hin.

## Runde 2
Status: FERTIG
Commits: 81c42e116 Check private terms on merge and close scan gaps
Geändert:
- `factory/tools/merge-job` – Prüfung auf Privates mit der Liste aus ROOT: vor dem Merge (factory/*.md des Branches und Backlog von main vollständig, übrige geänderte Dateien des Branches nur private Begriffe), vor dem Abschluss-Commit (Backlog, Board, factory/*.md, alle Dateien seit main vor dem Merge) und vor dem Push (seit `@{upstream}`); Board-Eintrag `merged` mit Commit direkt nach dem Merge, erneuter Aufruf erledigt die übrigen Schritte; `VOS_SCAN_PRIVATE` an `./scripts/check` im Worktree
- `factory/tools/fab/scan.go` – private Liste über `VOS_SCAN_PRIVATE`, cwd oder Hauptcheckout; `--require-private` (fehlend/leer/nur Beispielwerte → Exit 2) und `--private-only`; Muster für Schlüsselnamen als Endung, `Authorization:`, Bearer, `gh[pousr]_`, ganze Heimatpfad-Namen, PEM/PGP-Körper ohne END, IDN-Domains; Ausnahmen für CIDR und Versionen
- `factory/tools/fab/lock.go`, `board.go`, `backlog.go` – mkdir-Sperre `factory/.fab.lock` (10 s) für Board und Backlog; `backlog reset`; Nachprüfzeile wird nicht doppelt eingetragen
- `factory/tools/new-job` – räumt bei Abbruch Worktree, Branch, leeren Job-Ordner und Backlog-Markierung auf
- `factory/tools/archive` – `--require-private`; Probelauf gibt Exit 2 weiter
- Tests: `scan_test.go` (neue Muster mit Treffer und Nicht-Treffer, `TestScanValues` für die geschwärzten Spannen, `TestRequirePrivate`), `board_test.go` (`TestBoardLock`: 8 parallele set-status, hängende Sperre), `backlog_test.go` (reset, zweiter Lauf), `flow_test.go` (privater Begriff in factory-Datei, in Code und im Backlog von main → kein Merge; new-job räumt auf; Probelauf Exit 2; Wiederholung nach Fehler hinter dem Merge; Push in ein Bare-Repo; leere Liste → Exit 2)
- `factory/README.md`, `.claude/skills/factory/SKILL.md` – Prüfung auf Privates im Merge-Ablauf, Wiederholen nach „gemergt (<commit>) …“, Sperre, neue Scan-Optionen
- `factory/entwurf-personen/recherche-vereinssoftware.md`, `factory/scan-allow.txt` – Link mit E-Mail-Adresse der Mailingliste durch eine Quellenbeschreibung ersetzt, Ausnahme entfernt
Prüfungen: ./scripts/check – grün (Flow-Test mit git des Systems, `fab scan`: 12 Dateien, keine Treffer)
Review-Punkte:
- Security 1 (hoch): behoben. Scans wie oben. Für Dateien außerhalb von `factory/*.md` prüft merge-job nur die privaten Begriffe (`--private-only`), weil Testdaten im Code die allgemeinen Muster treffen würden (z. B. die erfundenen Adressen in scan_test.go). Im Worktree findet `fab scan` die Liste aus ROOT nur mit lokalem Go: im Docker-Image fehlen git und der ROOT-Pfad. Das Tor ist deshalb der Scan in ROOT, nicht `scripts/check` im Worktree.
- Security 2 (mittel): behoben. 40-Hex nur nach Zuweisung oder in `Authorization:`, ein Commit-Hash allein ist kein Treffer. Platzhalter (`${…}`, `<…>`, `%…%`, `{{…}}`) gelten nicht. Bearer im Fließtext braucht eine Ziffer.
- Security 3 (mittel): behoben (Unix bis zum nächsten Trenner, Windows mit Leerzeichen bis `\`, auch JSON-maskiert `\\`).
- Security 4 (mittel): behoben (bis END, sonst bis zur ersten Leerzeile nach dem Körper oder Dateiende; PGP-Armor-Kopfzeilen und die Leerzeile danach zählen nicht als Ende).
- Security 5 (niedrig): behoben (`--require-private`).
- Security 6 (niedrig): PGP, `gh[pousr]_`, IDN, JSON-Windows-Pfade behoben.
- Security 7 (niedrig): behoben. Kein Treffer bei `/<Ziffer>` danach und bei „v“, „Version“, „Release“, „Go“, „Node“, „Tag“ direkt davor. Gegenfall `[geschwärzt]` bleibt Treffer.
- Code 1 (new-job aufräumen): behoben.
- Code 2 (Sperre): behoben mit mkdir-Sperre. Eine nach einem Absturz liegengebliebene Sperre muss von Hand gelöscht werden, die Fehlermeldung sagt das.
- Code 3 (Probelauf Exit 2): behoben.
- Code 4 (Adresse der Drittperson): behoben durch Umformulierung der Quelle.
- Code 5 (Wiederholbarkeit): behoben im Werkzeug und in SKILL.md beschrieben.
AK7 neu (Muster aus Runde 2): Kopie mit 2327 Dateien, 180 Treffer in 63 Dateien, nach `--redact` 0 Treffer. Die Trefferzahl ist kleiner als in Runde 1, weil überlappende Funde (Heimatpfad mit E-Mail im Namen) jetzt eine Spanne bilden. Diesmal lief es mit nur einem privaten Begriff. In ROOT hat sich während des Laufs `board.json` und ein Review eines anderen Jobs geändert (Orchestrator und andere Agenten); vom Lauf stammt das nicht, in ROOT steht kein `[geschwärzt]`.
Hinweise für Reviewer: Die Shell-Teilshells in merge-job verketten mit `&&`, weil `set -e` in einer `if`-Bedingung nicht greift; der Test „private term in the backlog of main“ hat das gefangen. `fab scan` ruft für die Suche nach der Liste `git` auf (`os/exec`, nur Standardbibliothek).

## Runde 3
Status: FERTIG
Commits: b5c9f5ea0 Scan the published history for private terms in merge-job
Geändert:
- `factory/tools/merge-job` – `scan_history`: `git log -p --format='%an %ae%n%B'` und `git log --format= --name-only` über den Bereich in eine Temp-Datei unter `ROOT/.cache` (mktemp; dort liest sie auch `fab` im Go-Image; Löschen direkt danach und per `trap … EXIT`), dann `fab scan --private-only`. Bereiche: vor dem Merge `main..factory/<id>`, vor dem Abschluss-Commit `<main vor dem Merge>..HEAD`, vor dem Push `@{upstream}..HEAD` bzw. ohne Upstream `HEAD` (alles). Bei Treffern Hinweis zum Bereinigen (nur Job-Branch neu schreiben, main nie) und `needs-human`, kein Merge, kein Commit, kein Push. `VOS_SCAN_PRIVATE` wird nach `cd "$ROOT"` fest auf die Liste von ROOT gesetzt und exportiert. `git diff` für die Codedateien läuft außerhalb einer Pipe.
- `factory/tools/archive` – `VOS_SCAN_PRIVATE` fest auf die Liste von ROOT.
- `factory/tools/new-job` – nur Exit 1 von `fab backlog start` gilt als „keine Zeile“, jeder andere Fehler räumt auf und bricht ab.
- `factory/tools/fab/main.go` – Exit 1 nur noch für Treffer (scan) und „keine passende Zeile“ (backlog start), sonst 2; in der Hilfe genannt.
- `factory/tools/fab/flow_test.go` – erfundene Begriffe: Zwischencommit (später entfernt), Commit-Nachricht, Dateiname mit harmlosem Inhalt, jeweils mit Bare-Remote und `--push`. Kein Merge, kein Push, Notiz „Geschichte“, Hinweis zum Bereinigen, keine Temp-Datei übrig. Gegenprobe: Der saubere Branch läuft im Test „push“ durch. Weitere Fälle: `VOS_SCAN_PRIVATE` des Aufrufers mit einer Köder-Liste wird ignoriert; new-job bricht bei einem Backlog-Fehler ab, ohne Branch und Board-Eintrag.
- `.claude/skills/factory/SKILL.md`, `factory/README.md` – Prüfung der Geschichte und Weg zum Bereinigen beschrieben.
Prüfungen: ./scripts/check – grün (Flow-Test mit System-git, 16 Fälle; `fab scan` 12 Dateien ohne Treffer). Ein erster Lauf war rot durch `TestMyLists` in `modules/spenden/internal/api` („my holds "9900"“). Diesen Code hat der Job nicht geändert, 5 Wiederholungen waren grün, der zweite volle Lauf auch. Vermutlich trifft eine zufällige ID die Ziffernfolge, wie beim bekannten „4711“-Fall.
Review-Punkte:
- Security 1 (hoch): behoben wie beschrieben. Für factory-Dateien bleiben die vollen Muster auf dem Dateistand. In der Geschichte gelten nur die privaten Begriffe: Gelöschte Zeilen und Testdaten im Code würden die allgemeinen Muster dauernd auslösen.
- Security 2 (niedrig): behoben, mit Test.
- Code 2 (new-job, echter Backlog-Fehler): behoben, mit Test.
- Code 4 (Pipe verdeckt git-diff-Fehler): behoben.
- Code 1 (Zwischencommits): mit Security 1 erledigt.
- Code 3 (Fehlalarm „secret: <langes Wort>“): nicht übernommen. Den Fehlalarm würde man los, wenn nur Werte mit Ziffer oder Sonderzeichen zählen. Dann rutschten aber Passwörter aus reinen Buchstaben durch, und das wiegt schwerer als ein Fehlalarm. Einzelfälle gehen über `scan-allow.txt`. Unter „Später“ notiert.
Später: Fehlalarme der Zuweisungsregel bei Fließtext beobachten und, falls gehäuft, die Wertregel schärfen. Wackliger Test `TestMyLists` (spenden): Marker eindeutig machen, wie bei `TestFetchStorageNotified`.
Hinweise für Reviewer: Die Geschichte wird nur auf private Begriffe geprüft. Schlüssel und Tokens in alten Commits außerhalb der factory-Dateien erkennt weiter kein Werkzeug, wie schon im Security-Review von Runde 2 festgehalten. Ohne Upstream prüft der Push die ganze Geschichte von main mit der privaten Liste. Steht dort Altes, bricht der Push ab, und der Maintainer muss entscheiden.

## Runde 4
Status: FERTIG
Commits: 9c9d5cd35 Cover binaries, quoted names, committers and merges in history scan
Geändert:
- `factory/tools/merge-job` – `scan_history` mit `git -c core.quotePath=false log -p --text --diff-merges=first-parent --format='%an %ae%n%cn %ce%n%B'` und `--name-only --diff-merges=first-parent`; Dateinamen in Schritt 4 und `scan_main` ebenfalls ohne Maskierung (`qgit`).
- `factory/tools/fab/flow_test.go` – mit erfundenen Begriffen, jeweils mit `--push` und Bare-Remote, Abbruch ohne Merge und Push: Binärdatei mit NUL-Byte im Zwischen-Commit (später gelöscht), Dateiname mit Umlaut-Begriff (später per `git mv` umbenannt), Committer-Mail, Konfliktauflösung (erste Auflösung bringt den Begriff, zweite entfernt ihn). Gegenproben: sauberer Branch („push“) und Datei mit Umlaut im Namen im Endstand („umlaut file name in the end state“) laufen durch.
- `factory/README.md`, `.claude/skills/factory/SKILL.md` – Umfang der Prüfung der Geschichte ergänzt.
Prüfungen: ./scripts/check – grün (Flow-Test mit System-git, 21 Fälle). Ohne die Änderung an `scan_history` schlagen die vier neuen Fälle fehl (gegengeprüft mit der alten Zeile).
Review-Punkte:
- Security 1 (Binärdateien): behoben mit `--text`.
- Security 2 (quotePath): behoben in der Geschichte und in Schritt 4/`scan_main`.
- Security 3 (Committer): behoben.
- Security 4 (Merge-Commits): behoben mit `--diff-merges=first-parent`. Gewählt, weil es auch den Fall des Reviewers erkennt, in dem eine zweite Auflösung den Begriff wieder entfernt; `--cc` zeigt nur die Einführung.
Hinweise für Reviewer: Der Merge von main in den Job-Branch (Schritt 2) ist jetzt mit seinem First-Parent-Diff Teil der geprüften Geschichte. Steht in main noch ein privater Begriff, etwa der VM-Hostname im Backlog, stoppt merge-job also auch dort, bis die Stelle in main geschwärzt ist.
