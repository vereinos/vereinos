# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- Befund security-2 [mittel] ist behoben. `configCommands` in core/cmd/vos/stand.go:345 hängt an jede Zeile außer der letzten ` &&` an. `vos stand plan` (stand.go:310) und `vos stand apply` (stand_apply.go:203) nutzen beide diese Funktion. Die Kette gilt immer, nicht nur bei kürzerer Frist. Die Funktion legt jedes Mal eine neue Slice an und verändert keine gemeinsame Konstante.
- In der Oberfläche verbindet `configCommands` (web/app/src/lib/transport.ts:282) die Zeilen mit `' &&\n'`. Codeblock (`<pre>`) und `navigator.clipboard.writeText` in transport-config.tsx nehmen dieselbe Funktion, und es gibt keinen weiteren Aufrufer.
- Verhalten der Shell selbst nachgeprüft: Ein eingefügter Block `   false &&` / `   echo SET &&` / `   echo RESTART` führt in bash und in sh (dash) weder SET noch RESTART aus. Die Einrückung der CLI stört dabei nicht. Eine Zeile, die auf `&&` endet, liest die Shell als unvollständig, also liest sie den ganzen Block, bevor sie etwas ausführt. Danach steht keine eingefügte Zeile mehr an, die `sudo` als Passwort lesen könnte. Die `warning:`-Zeilen der CLI stehen nach dem Neustart, der kein `&&` hat. Kopiert man sie mit, wären sie nur ein harmloser eigener Befehl, der fehlschlägt.
- Warntexte: Oberfläche de/en `shorter`/`shorterZero` („endet er mit Fehler, laufen die übrigen nicht“ / „if it fails, the others do not run“) stimmen mit der Kette überein. Die CLI-Warnung „back up the core first with …“ bleibt und ist weiter richtig. Die Einrückung von `shorterZero` ist korrigiert.
- Doku: docs/stand.md (Beispiele plan/apply, Tabelle `config_set`, Datenschutz) und docs/hilfe/{de,en}/transport.md#konfiguration beschreiben die Kette und den Abbruch beim ersten Fehler richtig. Es gibt kein Versprechen, das nicht stimmt.
- Tests: stand_test, stand_apply_test, Golden, transport.test.ts, admin-transport.test.tsx und e2e erwarten die Kette, auch ohne Backup (`inbox_quota_mb`, längere Frist). `go test ./core/cmd/vos/` ist grün.
- Injection: Unverändert kommen nur Positivlisten-Schlüssel und geprüfte Zahlen in die Befehlszeile, und ` &&` ist ein festes Suffix.
- Zugriff, Modulgrenzen, DSGVO, Lieferkette, Härtung: Diese Runde ändert dort nichts. Es gibt keine neuen Endpunkte, Logs oder Abhängigkeiten.
Urteil: OK
