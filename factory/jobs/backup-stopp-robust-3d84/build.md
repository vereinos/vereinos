## Runde 1
Status: FERTIG
Commits: ba1bc2ae Wait for a module to stop before its cold backup
Geändert:
- `core/internal/supervisor/backup_sqlite.go`: `stopService` fragt nach `ComposeStopService` per `ComposePS` im Takt `PollInterval` bis `WaitTimeout` (an `ctx` gebunden) ab, wiederholt den Stopp genau einmal nach der Hälfte der Wartezeit; neue `serviceStopped` (alle Container des Dienstes) und `notStopped` (Meldung mit Containername, Wartezeit, `RestartCount`, ohne Zähler, wenn dieser ausfällt); `serviceState` unverändert.
- `core/internal/supervisor/supervisor_test.go`: Fake-Docker bekommt `stopLag` (nach dem ersten Stopp noch N Abfragen `running`).
- `core/internal/supervisor/backup_sqlite_test.go`: Fälle „stop reported late once/three times“ in `TestSQLiteBackupCreate` (genau ein `stop imkerei` vor `cp`), angepasster Fall „module does not stop“ (Folge `stop`, `stop`, `up`, kein `cp`, Meldung mit Container und Zähler 2, Markierung entfernt), neuer tabellengetriebener `TestServiceStopped` (u. a. ein Container `exited` + einer `running` → nicht gestoppt; beide gestoppt → gestoppt).
- `docs/backup.md`: Schritt 2 beschreibt das Warten, den zweiten Stopp und die Meldung.
Prüfungen: ./scripts/check – grün. „module does not stop“ läuft mit Test-Env (200 ms/10 ms) in ca. 0,2 s.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Meldung beim Aufgeben: `module imkerei did not stop (state: running): container vos-imkerei-imkerei-1 after 200ms, restart count 2`. Der Anfang bleibt wie bisher, damit bestehende Auswertungen greifen.
- Abbruch über `ctx` (SIGTERM) während des Wartens liefert `module <id>: wait for the stop: context canceled`, nicht die Zeitüberschreitungsmeldung.
- `RestartCount` läuft mit dem äußeren `ctx`, nicht mit dem abgelaufenen Warte-Kontext.
- Der zweite `ComposeStopService` nutzt den Warte-Kontext; scheitert er nur, weil dieser abläuft, endet es mit der Zeitüberschreitungsmeldung.
