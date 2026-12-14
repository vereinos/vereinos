# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] core/internal/supervisor/backup_sqlite.go:141 – Der Zweig „RestartCount fällt aus, Meldung ohne Zähler“ ist nicht getestet. Das Fake-`RestartCount` kann keinen Fehler liefern. → Im Fake ein `restartErr` ergänzen und in `TestSQLiteBackupCreateFails` einen Fall „does not stop, restart count unknown“ mit der Meldung `…: container <name> after 200ms` aufnehmen.
2. [niedrig] core/internal/supervisor/backup_sqlite.go:119 – Auch der Abbruch über `ctx` während des Wartens („wait for the stop: context canceled“, danach `up imkerei` über `startAgain`) hat keinen Test. Laut Spec ist er nicht Pflicht, er ist aber ein Fehlerpfad mit Lock und Markierung. → Optional einen Fall mit `stopIgnored` plus `cancel()` nach dem ersten `stop` aufnehmen.
3. [niedrig] core/internal/supervisor/snapshot.go:147 – `stopService` wird auch vom Snapshot vor dem Update benutzt, der jetzt ebenfalls bis zu 30 s wartet und den Stopp wiederholt. Das ist gewollt und passt zum Anlass (Update-Backup), steht aber weder in der Spec noch in `docs/backup.md`. → Kurz in der Commit-Nachricht oder in der Doku erwähnen. Keine Codeänderung nötig.

Zu den Akzeptanzkriterien:
- AK1: Die Fälle „stop reported late once/three times“ prüfen die exakte Folge `stop imkerei`, `cp`, `up imkerei`, also genau einen Stopp. Bei 10 ms Takt und 100 ms halber Wartezeit ist der Abstand groß genug.
- AK2: Der Fall „module does not stop“ prüft die Folge `stop`, `stop`, `up`, kein `cp`, die vollständige Meldung mit Containername und Zähler 2 und dass die Markierung danach entfernt ist. Laufzeit ca. 0,2 s.
- AK3: `TestServiceStopped` ist tabellengetrieben und deckt ab: ein Container exited und einer running gilt als nicht gestoppt, beide gestoppt gilt als gestoppt, dazu Relay und „restarting“.
- AK4: grün.
- Die Schleife entspricht `waitRunning`: Wartezeit an `ctx` gebunden, PS-Fehler nach Ablauf werden nicht als harter Fehler gemeldet. Der zweite Stopp läuft genau einmal (`again = nil`). `RestartCount` läuft mit dem äußeren `ctx` und hat in der CLI ein eigenes Zeitlimit von 30 s. Der Lock bleibt gehalten, `cp` startet erst, wenn alle Container gestoppt sind. `serviceState` ist unverändert, es gibt keine neue Abhängigkeit, die Doku ist angepasst.

Urteil: OK
