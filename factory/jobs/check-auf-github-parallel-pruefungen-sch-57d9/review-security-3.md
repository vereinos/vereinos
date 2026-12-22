# Security-Review Runde 3
Umfang: nur der hohe Befund aus Runde 2, die Probe-Skripte, ihre Aufrufe in build.md und Commit 0af7f0b23.

## Befunde
Keine. Der hohe Befund aus Runde 2 ist behoben, wenn die Skripte wie in build.md beschrieben als Datei gestartet werden.

## Ohne Befund geprüft
- **Inhalt:** `probe-1.sh` und `probe-2.sh` sind zeichengleich mit den Blöcken in build.md, `bash -n` ohne Fehler.
- **Aufruf:** `export …; cp … && bash "$RUN/probe-<n>.sh"` im Bash-Werkzeug, zusätzlich innerhalb einer äußeren `&&`-/`||`-Kette, also dort, wo `set -e` in Runde 2 wirkungslos war. Unveränderte Skripte, lokales Ersatz-Remote, Attrappen für `gh` und `fab scan`, nachgebauter Hauptcheckout mit offener Änderung als aktueller Ordner; Git war auf lokale Pfade beschränkt.

| Fall | Ergebnis |
|---|---|
| Probe 1: Prüfung meldet Treffer (Exit 1) oder scheitert selbst (Exit 2) | Abbruch, kein Push, kein `gh` |
| Probe 1: `clone` scheitert, `PROBE` existiert schon, zeigt auf den Hauptcheckout oder ist leer | Abbruch, kein Push |
| Probe 1: `ROOT` falsch oder `fetch` scheitert | Abbruch, kein Push |
| Probe 1: alles gut | Push nur von `probe/check-parts`, ein `gh`-Aufruf |
| Probe 2: Treffer, auch beim zweiten Versuch | Abbruch, Branch auf dem Remote unverändert |
| Probe 2: `PROBE` zeigt auf den Hauptcheckout oder fehlt | Abbruch, kein Push |
| Probe 2: alles gut | Push auf denselben Branch |

- **Hauptcheckout:** nach jedem Fall gleicher Branch und gleiche offene Änderungen, keine Prüfdatei in `.cache/` übrig.
- **Was veröffentlicht wird:** drei Job-Commits und die Probe-Commits. Nach Probe 2 weicht der Inhalt nur in `check.yml` und `packaging/workflow_test.go` vom Job-Branch ab.
- **Heutiger Stand 0af7f0b23:** `github/main..HEAD` echt mit `fab scan --private-only` im Hauptcheckout geprüft: keine Treffer. Autor und Committer sind die noreply-Adresse.
- **Commit 0af7f0b23:** ändert nur, wann `TestPartCalls` übersprungen wird (Windows, kein `sh`). Workflow- und Teil-Tests grün.

## Grenzen
- Der Schutz gilt nur beim Start als Datei; build.md und beide Skriptköpfe sagen das ausdrücklich.
- `github/main` ist der lokal bekannte Stand; Probe 1 holt ihn vor der Prüfung neu.
- `./scripts/check` nicht wiederholt. Nichts gepusht, nichts auf GitHub angelegt; Kriterien 9 und 10 sind dort noch nicht belegt.

Urteil: OK
