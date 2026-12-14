# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm fehlt lokal). `-race` laut build.md mit cgo grün; hier nicht erneut ausgeführt.

## Prüfung der Befunde aus Runde 1
- Befund 1 (leerer Vereinsname, mittel): behoben. `ClubNameRequired` wird erst nach dem Lesen des Namens gesetzt (`!SameInstallation && ClubName != ""`). Der Test „other installation without a club name“ belegt Vorschau und erfolgreiches `Apply` mit leerem Namen. Das Apply prüft bei fremdem Backup die Zählung erneut (`submit`), und `core used after the check` belegt das mit Sitzungsende und ohne Prüfprotokolleintrag. Die Restbestätigung ist die frische Anmeldung; auf einem unbenutzten Kern geht nichts verloren. Vertretbar.
- Befund 2 (GET mit Nebenwirkungen, mittel): behoben. `Status` liest nur Dateien und Speicher. `Run` tickt alle 10 s und führt `Ingest` und `sweep` aus. `Ingest` merkt sich Änderungszeit und Größe, bei unveränderter Datei kostet es einen `stat`, und `ingested` wird erst nach erfolgreichem `recordResult` gesetzt (bei Fehler wird es wiederholt). `ingestMu` serialisiert `Run`, `Start` und `watch`. `TestStatusReadsOnly` belegt: fünf GETs lösen keine `List`-Abfrage und kein Aufräumen aus, `Run` nimmt das Ergebnis genau einmal über (`lists == 1`) und räumt auf.
- Befund 3 (Akteur): behoben, im Test `TestRestoreStaged`.
- Befund 4 (errLocked): behoben. Es wartet bis 5 min in 5-s-Schritten und schreibt dann `refused/busy` und entfernt `request.json`. Ein unterbrochener Restore bleibt unverworfen (Exit 1, Hinweis). `TestRestoreLocked` deckt das ab.
- Befund 5 (unlesbares state.json): behoben. Die ID kommt aus dem einzigen `before.json`, sonst gibt es die Befehle auf stderr (`TestRestoreInterruptedWithoutState`).
- Befund 6 (Sperre in Apply): behoben. `requested` wird unter der Sperre gesetzt, Audit und Datei werden ohne sie geschrieben. Nach dem Schreiben prüft es `m.s != s`, bei Fehler geht der Zustand zurück auf `ready`.
- Befund 7 und 8: erledigt.

## Neue Races und Nebenwirkungen
Keine gefunden. `sweep` fasst `requested` nicht an (nur uploaded/ready/failed und running), das Fenster zwischen `requested` und dem Schreiben von `request.json` bleibt also sicher. `restoreUnderWay` gilt auch für andere Aufrufer. Das Ticker-Intervall von 10 s mit einem `ReadDir` und einem `stat` ist unkritisch. `vos-upgrade` setzt `state.json` vor dem Entfernen von `request.json`, `rollback()` setzt `starting` vor dem Start, und `checkRestorePhase` in `vos-core` verhindert den Start in `restoring` oder `rolling_back`.

## Befunde
1. [niedrig] core/internal/backuprestore/backuprestore.go:`Ingest` – Der Stempel aus Änderungszeit und Größe könnte bei zwei Ergebnissen mit gleicher Größe im selben Zeitstempel kollidieren. Praktisch irrelevant, weil `recordResult` ohnehin einmalig ist und zwischen zwei Restores Minuten liegen. → Nichts nötig.
2. [niedrig] core/cmd/vos-upgrade/restore.go:`restore` – Während der Wartezeit von bis zu 5 min bleibt `request.json` liegen, der Kern zeigt „angefragt“, und nach 60 s entfernt der Kern die Datei als `not_taken` (`TakeTimeout`). Dann kann `refuseLocked` mit ausbleibender Datei enden (`ErrNotExist` → 0), und das Ergebnis `not_taken` ist für die Person stimmig. Kein Fehler, nur ein anderer Code als `busy`. → Optional in Etappe c erklären.
3. [niedrig] Offen aus Runde 1: `runuser` unter `NoNewPrivileges=yes` und `check-units` brauchen die echte Probe in Etappe c.

Urteil: OK
