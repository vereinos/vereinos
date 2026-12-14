# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff/Modulgrenzen: Änderung nur im Supervisor (`backup_sqlite.go`), keine neuen Endpunkte, Rechte oder Docker-Interface-Methoden; Module erreichen den Pfad nicht. Der Backup-Lock bleibt während des Wartens gehalten.
- Datenintegrität: `docker cp` startet weiterhin erst, wenn `serviceStopped` für alle Container des Dienstes einen Zustand aus `stoppedStates` meldet (strenger als bisher, das nur den ersten Container prüfte). Bei Zeitüberschreitung oder `ctx`-Abbruch gibt es kein `cp`; das aufgeschobene `startAgain` und das Entfernen der Markierung bleiben unverändert (Test „module does not stop“ belegt Folge `stop`, `stop`, `up`, kein `cp`).
- Eingaben/Injection: Containername aus `compose ps` geht an `RestartCount`, das `docker container inspect` per `exec` ohne Shell und mit `--` vor dem Namen aufruft; keine Shell- oder Optionsinjektion.
- Zeitlimits: Warten begrenzt durch `WaitTimeout` (Standard 30 s) und an `ctx` gebunden; zweiter Stopp genau einmal und mit Warte-Kontext; `RestartCount` hat eigenes 30-s-Limit der CLI. Kein unbegrenztes Hängen, kein Ressourcenleck (`cancel` per `defer`, `time.After` endet mit der Schleife).
- Geheimnisse/DSGVO: Fehlermeldung enthält nur Modul-ID, Zustand, Containername, Wartezeit und Neustartzähler; keine personenbezogenen Daten, keine Schlüssel. Keine neuen Datenarten, `/vos/export`/`/vos/erase` nicht berührt.
- Lieferkette: keine neuen Abhängigkeiten.
- Härtung: Container-, Header- und Fehlerseiten-Konfiguration unverändert; Meldung geht nur an CLI/Journal des Betreibers.
- Tests: `go test ./core/internal/supervisor/ -run 'SQLite|ServiceStopped'` grün (ca. 1 s).
Urteil: OK
