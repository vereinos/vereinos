# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (web übersprungen, `web/` unverändert)
## Befunde
1. [niedrig] Offen aus Runde 1 (Befunde 2–4: Dublette zählt beendete Mandate, Audit-Trigger erst beim Start, Member-Export nach Erase ohne Mandate) – bewusst nicht angefasst, gehören in README/B5/B2b bzw. R5/R7; kein Hindernis.

## Geprüft ohne Befund
- Commit 02546e12: Fehlertext in `endOrphanedMandates` enthält keine Mandats-ID mehr; `errors` ist importiert (Build grün). Der Fehler wird mit `%w` weitergereicht, kein weiterer Fehlertext in store/mandates.go, subjects.go, audit.go, keys.go nennt eine ID, ein Pseudonym oder einen Schlüssel.
- Neuer Test `TestMandateLogsBrokenDate` prüft Verhalten (500, Fehlerzeile im Log, ID nicht im Log) und ist wegen der Gegenprobe aussagekräftig.
- Kommentar EraseMember sauber umbrochen (Runde 1, Befund 1 behoben).
- Gesamtstand gegen main: Änderungen unverändert zu Runde 1 plus diesen Commit; keine neue Abhängigkeit, kein Eingriff in `web/` oder Kern.
Urteil: OK
