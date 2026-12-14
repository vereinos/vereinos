# Code-Review Runde 2
Prüfungen: ./scripts/check – grün
## Befunde
Keine offenen Befunde.

Geprüft (Commit 998a06b4):
- review-code-1 #1 / review-security-1 #1: `touched` ist nach (Konto, Jahr) geschlüsselt (`ne.BookedOn[:4]`, Datum ist zuvor durch `checkBooking` validiert). `checkCash` läuft je Gruppe ab dem frühesten `booked_on` der Gruppe, Reihenfolge deterministisch (Konto, Jahr). Ein Jahreswechsel im Stapel prüft damit auch das Folgejahr ohne Anfangsbestand. Behoben.
- Test `TestCashNegativeBatch`: neuer Fall über die Jahresgrenze prüft Verhalten (ErrCashNegative, Index 1, Tag 2027-01-05, keine Buchung, kein Audit-Eintrag). Abdeckung ausreichend.
- review-code-1 #3: Kommentar in `BookDraft` erklärt das Warum. Behoben.
- Einfachheit: lokaler Typ `cashKey` und `cmp.Or`/`cmp.Compare` aus der Standardbibliothek, keine neue Abhängigkeit.
Urteil: OK
