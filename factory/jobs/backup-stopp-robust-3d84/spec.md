# Supervisor: Modul-Stopp fürs Backup robust abwarten

## Ziel
Beim Update 2026.12.1 → 2026.12.2 auf vereinos-vm1 meldete das Backup vor dem Update „module finanzen did not stop (state: running)“ (ebenso spenden), das `.deb` brach ab, ein Neuversuch 7 s später gelang. `stopService` prüft den Zustand genau einmal direkt nach `docker compose stop`. Danach wartet der Supervisor begrenzt auf den Stopp. Scheitert er trotzdem, sagt die Meldung genug, um die Ursache zu erkennen.

## Umfang
Ursachenklärung im Code (Ergebnis, Grundlage der Lösung):
- Alle fünf Module (beitraege, chat, finanzen, imkerei, spenden) haben `"database": "sqlite"` und dasselbe Compose-Bild: Moduldienst `<id>` plus Relay, `depends_on: relay (service_started)`, kein `db`-Dienst. Die PostgreSQL-Vermutung trifft nicht zu. `stopService`/`serviceState(cs, id)` meinen den richtigen Dienst.
- Im Code startet kein anderer Akteur den Dienst neu: `restart: unless-stopped` startet nach einem ausdrücklichen `stop` nicht neu, ein Healthcheck gibt es nur für `db` (Docker startet bei „unhealthy“ ohnehin nicht neu), die Relay-Wiederherstellung (`ingress.go`) startet nur `relay`, der Kern startet Module nur über Jobs, und die brauchen den Lock, den das Backup hält.
- „module started again“ (downtime 716 ms) vor dem ERROR im Journal ist das aufgeschobene `startAgain` in `backupVolume` nach dem Fehler, kein fremder Neustart.
- Bleibt: Der Zustand aus `compose ps` hinkt direkt nach `compose stop` hinterher, oder der Stopp war noch nicht wirksam. Dazu kommt, dass `serviceState` nur den ersten Container des Dienstes ansieht. Die Schwachstelle ist die Einmalprüfung. Weil sich die Docker-Seite aus dem Code nicht restlos klären lässt, kommt in die Fehlermeldung, was die beiden Fälle unterscheidet (Neustartzähler).

Änderungen in `core/internal/supervisor/backup_sqlite.go`:
- `stopService` fragt nach `ComposeStopService` den Zustand per `ComposePS` in Abständen von `env.PollInterval` ab (Standard 500 ms), bis **alle** Container des Dienstes einen Zustand aus `stoppedStates` haben. Höchstens `env.WaitTimeout` (Standard 30 s), gebunden an `ctx`. Kein Dienstcontainer gilt als gestoppt, wie heute.
- Ist der Dienst nach der Hälfte der Wartezeit noch nicht gestoppt, wird `ComposeStopService` genau einmal wiederholt (idempotent).
- Läuft die Wartezeit ab, nennt der Fehler wie bisher „module <id> did not stop (state: <state>)“ und hängt Containername, Wartezeit und `RestartCount` an. Fällt `RestartCount` aus, bleibt die Meldung ohne Zähler.
- Ein Hilfsfunktion `serviceStopped(cs, id)` prüft alle Container mit `Service == id`. `serviceState` bleibt für die übrigen Aufrufer unverändert.
- Tests (tabellengetrieben) in `backup_sqlite_test.go`: Das Fake-Docker bekommt einen verzögerten Zustandswechsel, nämlich „nach dem Stopp noch N-mal running“. Die Test-Env setzt kurze `WaitTimeout`/`PollInterval`, damit der Fall „stoppt nie“ schnell bleibt.
- `docs/backup.md`: ein Satz zum Warten auf den Stopp.

## Nicht im Umfang
- Änderungen an preinst, an systemd-Units oder an der Wiederholungslogik des `.deb`.
- Änderungen an `waitRunning`, `startService` oder dem PostgreSQL-Backup.
- Neue Docker-Interface-Methoden (`docker wait`, Events).

## Akzeptanzkriterien
1. Tabellengetriebener Test: Meldet das Fake-Docker nach `stop` noch 1 bzw. 3 Abfragen lang `running` und dann `exited`, gelingt `backup create` und schreibt das Backup. Die Aufruffolge enthält genau ein `stop <id>` vor `cp`, solange die Hälfte der Wartezeit nicht überschritten ist.
2. Test: Bleibt der Dienst `running` (`stopIgnored`), scheitert `backup create` nach der Wartezeit mit „module imkerei did not stop (state: running)“ samt Containername und Neustartzähler. Die Folge ist `stop imkerei`, `stop imkerei`, `up imkerei`, kein `cp`. Die Markierung ist danach entfernt. Der bestehende Fall in `TestSQLiteBackupCreateFails` wird entsprechend angepasst.
3. Test: Hat der Dienst zwei Container (einer `exited`, einer `running`), gilt er nicht als gestoppt. Sind beide gestoppt, gilt er als gestoppt.
4. `./scripts/check` ist grün. Der Test „stoppt nie“ läuft unter 2 s.

## Sicherheit & Datenschutz
Keine neuen Rechte und keine neuen Daten. Die Fehlermeldung enthält nur Modul-ID, Containername, Zustand und Zähler, keine personenbezogenen Daten. Der Lock bleibt während des Wartens gehalten. Die Kopie (`docker cp`) startet weiterhin erst, wenn nachweislich nichts mehr nach `/data` schreibt.

## Vorbild
`waitRunning` in `supervisor.go` (begrenztes Abfragen mit `WaitTimeout`/`PollInterval`) dient als Gegenstück für den Stopp. Das entspricht dem Muster von Compose selbst, das bei `up --wait` den Zustand abfragt statt ihm einmal zu trauen.

## Später
- Wenn das Journal mit dem neuen Zähler einen echten Neustart zeigt: Ursache auf Docker-Seite (Restart-Manager, Daemon-Version der VM) gezielt untersuchen.
- preinst: einmaliger automatischer Neuversuch der Backup-Unit vor dem Abbruch (eigener Job).
