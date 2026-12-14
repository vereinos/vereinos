# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (✓ all checks passed)
## Befunde
1. [niedrig] core/internal/ledgerfwd/ledgerfwd.go (Paketkommentar) – Die umgebrochene Zeile "fresh call token bound to the normalized query, within Timeout and MaxLedgerAnswer, checked with" ist deutlich länger als die übrigen → Absatz neu umbrechen (kosmetisch).
2. [niedrig] core/internal/ledgerfwd/ledgerfwd_test.go TestForwardHead – prüft HEAD mit gültigem Rückweg; HEAD außerhalb des Rückwegs (404 statt 405) ist nur indirekt durch die gemeinsame Reihenfolge in Authenticate abgedeckt → optional ein Fall in TestAuthorizeGet.

Geprüft, ohne Befund:
- AuthorizeGet: gemeinsame interne authorize; Reihenfolge unverändert (Rückweg 404, Methode 405, Secret 401, Berechtigung 403, Query 400), der Endpunkt wird Fremden nicht verraten. Authorize reicht GET und HEAD wie zuvor durch, Verhalten für alle bisherigen Aufrufer gleich; die bestehenden Tests laufen grün.
- HEAD auf Feed/IDs: 405 mit Allow: GET vor Slot, Aufruf und Prüfprotokoll; Test prüft Aufrufzähler, Quellanfragen und Audit = 0. Liste antwortet weiter auf HEAD. Toter HEAD-Zweig beim Schreiben entfernt.
- conformtest: (id, rev) über alle Seiten eindeutig, Fake "repeat" mit genauer Meldung getestet.
- Text core_ledger_read de/en sinngleich (Datum, Betrag, Art; Wozu; ohne Namen und Kontodaten; Einträge können sich auf einzelne Personen beziehen; Prüfprotokoll). Ehrlich zum Personenbezug.
- sdk/kern-erreichen.md zur 405-Zeile passend aktualisiert.
- Runde-1-Punkte UX 1–3, Security 1, Code 3 behoben; Code 1/2/4 nachvollziehbar zurückgestellt.
Urteil: OK
