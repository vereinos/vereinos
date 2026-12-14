# Code-Review Runde 2
Prüfungen: ./scripts/check – grün ("all checks passed")

Geprüft: Commit 299430f9 gegen review-security-1.md, review-code-1.md und build.md "Runde 2".

## Befunde
1. [niedrig] modules/spenden/internal/store/receipts.go (`berlinYearStart`) – `panic` bei fehlender Zeitzone. Die Zone ist über `time/tzdata` in `exemption` eingebunden, der Fall ist praktisch ausgeschlossen, und der Kommentar nennt das Warum. Ein Panic über die Paketgrenze wäre aber nur ein Fehlerwert wert → optional `(time.Time, error)` zurückgeben. Kein Blocker.
2. [niedrig] modules/spenden/internal/api/receipts_test.go (`TestPreviewReceipt`) – Die Variable `next` hält den Settings-Body vor der Vorschau, wird aber nur auf `"next_numbers":{"2026":2}` geprüft, und der Wert wird danach nochmals gelesen. Das ist redundant und nennt sich irreführend → `next` entfernen oder vor und nach der Vorschau vergleichen. Kein Blocker.

## Bewertung
- security 1 (Vorschau ohne Protokoll): behoben. `previewReceipt` schreibt bei `AddressDonor` `ADDRESS_SHOWN` für den Spender, bevor die Seite hinausgeht. Scheitert das Protokoll, gibt es keine Seite (fail closed). Bei Hand-Anschrift (`manual`) kein Eintrag, richtig, da kein gespeicherter Spenderdatensatz offengelegt wird. Der Test belegt Eintrag mit Sub, keine neue Bestätigung und unveränderte nächste Nummer. AK 9 ist in build.md und README präzisiert.
- security 2 (wiederholtes `AckRestore`): behoben. Die Prüfung `restoreLocked` läuft in derselben Transaktion nach der Zeitprüfung. `ErrRestoreNotPending` wird zu `409 restore_not_pending`. Der Test zeigt: keine neue `number_floors`-Zeile (API und Store).
- security 3 (ungesalzener Hash): als Restrisiko in `docs/datenschutz/spenden.md` genannt, HMAC/Nonce für S2b vorgemerkt. Angemessen.
- code 1 (Jahresfilter in SQL): korrekt. `audit.at` wird mit `formatTime` (UTC, fester Aufbau `...000000Z`) geschrieben, die Grenzen mit derselben Funktion gebildet, sodass der Textvergleich der Zeitordnung entspricht. `[1.1. Berlin, 1.1. Berlin des Folgejahres)` ist halboffen, Sommer- und Winterzeit stimmen über `time.Date` in der Zone. `LIMIT 1` und `QueryRow` ohne offene Cursor. Neuer Test: gelöschte letzte Bestätigung 2026 bricht 2026, nicht 2027.
- code 2 (Kommentar `PrepareReceipt`): vorhanden.
- Keine Regression der S2b-Schnittstelle: Signaturen von `PrepareReceipt`, `IssueReceipt`, `OpenReceipt`, `Receipts`, `VerifyChain`, `AckRestore` und `Footer` unverändert. Neu sind nur `Store.AddressShown` (Interface `api.Store` erweitert) und `ErrRestoreNotPending`. S2b ruft `IssueReceipt` ohne Vorschau, und der Mehrfachlauf schreibt kein `ADDRESS_SHOWN`, was zur Spec passt, weil `RECEIPT_ISSUED` protokolliert.
- Stabilität und Ressourcen: eigene kleine Transaktion für das Protokoll, keine Abfragen in Schleifen, weniger Zeilen gelesen als zuvor.

Urteil: OK
