# Code-Review Runde 3
Prüfungen: ./scripts/check – grün laut Builder (2. Lauf, alle Go-Pakete, web/app 2182/2182, e2e); von mir nicht erneut gesamt ausgeführt. `go test -count=1 ./core/internal/syshealth/ ./docs/hilfe/` grün (von mir ausgeführt).
## Geprüft
- statfs-Begrenzung (3098b3e): `LoadOrStore` + `CompareAndSwap(false,true)` je Pfad, Reset per `busy.Store(false)` in der Goroutine direkt nach `Statfs`, vor dem Senden auf den gepufferten Kanal. Kein Race (atomar), kein Fehlalarm bei direkt folgendem Lauf, kein Goroutinen-Leck. Bei Zeitlimit bleibt der Merker bis zur Antwort des Mounts gesetzt, bis dahin `disk_unreadable` – gewollt. Map wächst nur mit den konfigurierten Pfaden.
- Test `TestStatfsHangsOnlyOneCallPerPath`: hängendes Statfs, 3 Läufe, je Pfad genau 1 Aufruf, jedes Mal `disk_unreadable`, nach Freigabe wieder OK – prüft Verhalten.
- Merge ff1acdb: keine Konfliktmarker in `web/app/src/lib/help.ts` und `docs/hilfe/hilfe_test.go`; `kalender` und `system` beide vorhanden, alphabetisch einsortiert, Sektionsliste und erwartete Zusammenfassung (en) konsistent; hilfe-Test grün.
## Befunde
Keine.
Urteil: OK
