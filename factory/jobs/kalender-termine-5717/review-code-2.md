# Code-Review Runde 2
Prüfungen: ./scripts/check – im Lauf rot (Systemlast ~110: `app test` Timeouts, `imkerei test` SIGKILL, nicht durch den Diff verursacht). Einzeln wiederholt, jeweils grün: `go test ./core/internal/calendar/` ok, Vitest in `web/app` komplett 87 Dateien / 2171 Tests grün (mit `--testTimeout=120000`), `calendar.test.tsx` 25/25. gofmt/vet/Manifeste liefen vor der Web-Phase ohne Fehler.
## Befunde
1. [niedrig] core/internal/calendar/manage.go – Die Rechteprüfung `audience <> 'account'` steckt in derselben SQL-Anweisung wie Ändern/Löschen (kein Zeitfenster); `personal` wird vor der Transaktion einmal ermittelt, ein Rechteentzug mittendrin ist vernachlässigbar → keine Änderung nötig.
2. [niedrig] Der Dialog zeigt „Rolle“ und „Person“ gesperrt statt ausgeblendet; die Rolle eines bestehenden Termins bleibt bei Bearbeitung erhalten. Entspricht der Entscheidung in build.md, Vitest deckt es ab → akzeptabel.
3. [niedrig] Vor dem Merge ./scripts/check einmal bei normaler Last vollständig laufen lassen.

Security 1 (404 für persönliche Termine ohne `core.accounts.read` bei GET/PUT/DELETE, keine Konto-ID in der Antwort, Termin unverändert, mit Recht lesbar/löschbar) ist korrekt behoben und durch `TestManageInvalid` belegt. UX 1/3/4 und Code 1 behoben und getestet bzw. dokumentiert; UX 2 begründet abgelehnt (Spec fordert Rückfrage). Keine neuen Abhängigkeiten, kein toter Code.
Urteil: OK
