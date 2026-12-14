# Security-Review Runde 2
## Befunde
1. [niedrig] packaging/packaging_test.go:174 – Der Test erkennt keine Aufrufe hinter weiteren Wrapper-Programmen. Beispiele: `timeout 10 systemctl restart x`, `nohup systemctl …` und `sh -c 'systemctl restart x'`. Die Gegenprobe ergibt für alle 0 Treffer. Keine dieser Formen kommt heute in `maintscripts/` vor. Absichtliche Verschleierung muss der Test laut Runde 1 nicht abfangen. → Nur bei Bedarf nachziehen, etwa `timeout` mit Dauer-Argument als weiteren Präfix aufnehmen und eine Tabellenzeile ergänzen. Für dieses Urteil ist das nicht nötig.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 [mittel] ist behoben.
  - `forbiddenSystemctl` prüft jeden Treffer aus `FindAllStringSubmatchIndex` einzeln ab der Gruppe `cmd`. Eine Freigabe gilt nur, wenn hinter dem erlaubten Präfix das Zeilenende, Leerraum oder ein Shell-Operator folgt.
  - Gegenprobe mit einer Kopie der Funktionen im Scratchpad. Jeweils genau der zweite Aufruf wird als unerlaubt gemeldet bei:
    - den Verbindungen `&&`, `||`, `|` und `&`, jeweils mit und ohne Leerzeichen
    - `>/dev/null 2>&1 & systemctl …`
    - `$(…)$(…)` und `( … ) && ( … )`
    - `if …; then systemctl …`
    - `env A=1 … ; env B=2 systemctl restart`
  - `daemon-reloaded` gilt nicht als erlaubt.
  - Was ohne Operator hinter einem erlaubten Aufruf steht, ist nur ein Argument desselben Aufrufs, also kein zweiter Befehl.
- Negativzeilen: `TestForbiddenSystemctl` enthält den Fall aus Runde 1 (`daemon-reload && restart`), die umgekehrte Reihenfolge, zwei unerlaubte Aufrufe in einer Zeile sowie die echten Zeilen `postinst` 34 und 71, die erlaubt bleiben.
- Befund 2 aus Runde 1 [niedrig] ist behoben. Erkannt werden jetzt:
  - `)` nach einem case-Muster, auch ohne Leerzeichen
  - `env` mit Optionen und `VAR=wert`
  - `command` und `command -p`
  - Nicht als Aufruf gelten weiterhin `command -v systemctl` und `env FOO=1 mysystemctl`.
- Abweichende Leerzeichen wie `systemctl\t--system daemon-reload` oder `systemctl  restart` werden als unerlaubt gemeldet. Das ist ein falscher Alarm in die sichere Richtung.
- Mehrzeilige Befehle mit `\` am Zeilenende: Steht der Operator am Anfang der Folgezeile oder am Ende der Vorzeile, wird der zweite Aufruf trotzdem erkannt.
- Die echten Maintainer-Skripte bleiben unauffällig: `postrm:10`, `postinst:34` und `postinst:71` sind erlaubt. Die Hilfetexte in `postinst:39`, `postinst:77` und `postinst:92` werden nicht ausgeführt.
- Tests laufen grün: `go test -count=1 -run 'TestCallsSystemctl|TestForbiddenSystemctl|TestMaintainerScriptsSystemctl|TestUnitProgramsInDepends' ./packaging/`.
- Hilfeseiten `module.md` (de/en):
  - Der neue Codeblock enthält nur `systemctl status`, `sudo systemctl start vos-supervisor` und `sudo vos-core config get supervisor_socket`. Die Rechte sind gegenüber Runde 1 nicht erweitert, und es werden keine Geheimnisse ausgegeben.
  - Der Satz „muss nicht neu starten“ stimmt inhaltlich.
- Es gibt keine neuen Abhängigkeiten. Units, Maintainer-Skripte und Code mit personenbezogenen Daten sind unverändert.

Urteil: OK
