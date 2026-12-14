# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund aus Runde 1 ist behoben. `startEnd` (packaging/packaging_test.go:329) gilt nur für die zwei `systemctl start`-Einträge. Ein einzelnes `&` wird abgelehnt, auch `& wait`, ebenso eine einzelne Pipe. Weiter erlaubt sind `&&`, `||`, `;`, `)`, Backtick und Umleitungen mit `<`/`>`. Gezielt nachgeprüft: `&>/dev/null` (in dash Hintergrund plus Umleitung) passt auf keine Alternative und wird abgelehnt. Eine Zeilenfortsetzung mit `\` hinter dem Aufruf passt ebenfalls nicht und wird abgelehnt. Die geforderten Testfälle sind vorhanden.
- preinst/`announce`: Die Änderung betrifft nur die Ausgabe. Am Ablauf ändert sich nichts. `systemctl start … || failed …` bricht weiter mit `exit 1` ab, wenn ein Backup scheitert. Es kommt kein neuer Pfad hinzu, auf dem das Update ohne Backup weiterläuft. Die Fälle, in denen nicht gesichert wird, sind dieselben wie in Runde 1 (policy-rc.d 101, `vos-docker` inaktiv). Dort folgt das Skript bewusst `deb-systemd-invoke` und der Spec. Neu ist nur die zusätzliche Warnung auf stderr, wenn keine Unit gestartet wurde. Das ist eher eine Verbesserung, denn sie macht den Fall „Update ohne jedes Backup“ im apt-Protokoll sichtbar.
- `started` wird im Skript mit `started=` vorbelegt. Ein von außen gesetztes `started` in der Umgebung kann deshalb die Warnung nicht unterdrücken.
- Die Testprüfung „keine Ausgabe auf stdout ohne Backup“ gilt jetzt für jeden Fall ohne `start`-Aufruf. Die Ausnahme für policy 101 ist entfernt.
- Doku (docs/installation.md): Sie beschreibt das Verhalten richtig und enthält keine Interna oder Geheimnisse.
- `go test -short ./packaging/ -run 'Preinst|Systemctl|Maintainer|Postrm'`: grün.

Urteil: OK
