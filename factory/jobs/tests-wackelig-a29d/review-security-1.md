# Security-Review Runde 1
## Befunde
1. [niedrig] scripts/flaky-repeat:34 – Die Protokolle der roten Läufe landen in `mktemp -d "${TMPDIR:-/tmp}/flaky-repeat.XXXXXX"` und nicht unter `.cache/`. Wer das Skript benutzt, findet sie dort nicht, und sie werden nicht aufgeräumt. Sicherheitlich unkritisch: `mktemp -d` legt ein zufällig benanntes Verzeichnis mit 0700 an, und die Ausgaben enthalten nur erfundene Testdaten. Abweichung von der Erwartung „schreibt nur nach .cache/“ (die Spec verlangt das nicht). → Optional: `logs="$(cd "$(dirname "$0")/.." && pwd)/.cache/flaky"` mit `mkdir -p` und `mktemp -d "$logs/run.XXXXXX"` nutzen, dann deckt die vorhandene Git-Ausnahme für `.cache/` das ab.

## Ohne Befund geprüft
- `core/internal/inbox/files.go` `moveIn`: Quelle ist immer das eigene `.upload-*`-Tempfile aus `os.CreateTemp(s.dir, …)`, Ziel ist `filePath(s.dir, u.sha)`, wobei `sha` der selbst berechnete Hex-Hash ist. Kein Pfad aus Eingaben, keine Traversierung, der Wiederholversuch bleibt im Inbox-Verzeichnis.
- Rennbedingung und Idempotenz: Nach jedem abgelehnten Rename prüft `openChecked` Hash und Größe der Zieldatei. Nur eine vollständige, passende Datei führt zu `false, nil`, danach wird das eigene Tempfile verworfen. Eine halb geschriebene oder beschädigte Datei wird nie als gespeichert angenommen. Gelingt das Rename doch noch, ersetzt es den identischen Inhalt atomar (POSIX). Unter Windows schlägt das Ersetzen einer schreibgeschützten Datei mit 0400 fehl, dann greift `openChecked`. `u.tmp` wird in allen Erfolgszweigen geleert, im Fehlerzweig räumt das `defer s.discard(u)` in `Deliver` auf. Kein Leck.
- Zeitlimit: höchstens 5 Versuche mit zusammen 150 ms Pause, nur im Fehlerzweig. Dabei wird `s.files.RLock` gehalten, aber keine DB-Transaktion. Die Bereinigung wartet also höchstens begrenzt, es gibt keinen Deadlock und keinen Hebel für DoS (`Deliver` braucht eine authentifizierte Quelle, und die Wartezeit fällt nur bei einem verweigerten Rename an).
- Log: Die Warnung enthält nur `sha256` und `tries`, weder den Fehlertext (mit Pfaden) noch Dateinamen oder personenbezogene Daten. Der neue Test prüft, dass der Tempfile-Pfad nicht im Log steht. Der zurückgegebene Fehler ist mit `%w` eingepackt wie vorher, also keine neue Preisgabe von Interna.
- `Service.rename` ist ein unexportiertes Feld, als Standard `os.Rename`. Es ist nur aus Tests im Paket einsetzbar, also keine neue Angriffsfläche.
- Tests `TestCommitRenameRefused` und `TestConcurrent*` lokal grün (`-count=3`).
- `scripts/flaky-repeat`: `set -eu`. `runs` und `LOAD` werden auf reine Ziffern geprüft. Alle Variablen sind gequotet, außer dem bewusst ungequoteten `kill $pids` (nur PIDs aus `$!`). Kein `eval`, keine Befehlsersetzung mit Eingaben, die Argumente gehen als Liste per `set --` an `pnpm exec vitest`. `pkg` und `file` sind lokale Argumente des Aufrufers, das Skript überschreitet keine Rechtegrenze. Es löscht nur die eigene Logdatei und das eigene leere Verzeichnis. Die Trap beendet die Lastläufe.
- `scripts/check`: nur die shellcheck-Liste um das Skript ergänzt.
- Web-Tests und Helfer (`warmUp`, `until`, `maxWorkers: '50%'`): reiner Testcode bzw. Testkonfiguration, keine Produktwirkung, Testdaten erfunden.
- Lieferkette: keine neuen Abhängigkeiten, weder `package.json`, Lockfile noch `go.mod` geändert.
- Keine neuen Endpunkte, Rechte, Datenarten oder Geheimnisse. DSGVO, Modulgrenzen und Härtung sind nicht berührt.

Urteil: OK
