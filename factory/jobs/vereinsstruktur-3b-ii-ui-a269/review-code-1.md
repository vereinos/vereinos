# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
## Befunde
1. [niedrig] core/internal/terminal/confirm.go (maxConfirmBody) – Der Body-Limit steigt von 1 KiB auf 64 KiB für alle Aktionen, auch Start/Stopp/Backup. → Optional nach Aktion begrenzen; durch `len(ConfirmReach) > MaxStructureSteps` und DisallowUnknownFields praktisch unkritisch.
2. [niedrig] Abweichung Signatur `applyTransport(text, plan, {withDepartments})` statt `(text, planId, {…confirmReach})` – in build.md begründet (Zahlen nur aus dem Plan-Objekt), stärker als die Spec. Akzeptiert.
3. [niedrig] Rechtenamen „Gruppen verwalten/ansehen“ statt „Gruppen bearbeiten/lesen“ aus der Spec – build.md begründet (Namen aus dem Rollen-Editor, wie von der Spec verlangt). Akzeptiert.
4. [niedrig] Zusätzlicher Code `409 too_many_structure_steps` – nicht in der Spec, aber begründet (sonst verwirft der Browser die Nachricht, Shell wartet bis Ablauf), mit Test und Text in CLI/Doku. Akzeptiert.

Geprüft: Terminal-Weg bestätigt doppelt (RunConfirmed `plan.confirmed`, in der schreibenden Transaktion `again.confirmed`), Client rechnet keine Reichweite selbst, keine Personen in der Browser-Nachricht, Logs nur Zähler. Kein „gebunden“ in Transport-Texten der de.json, kein „noch nicht anwenden“ in docs/stand.md, Hilfeseiten je 38 Zeilen, `journalctl` nur als negative Test-Assertion. Alle Akzeptanzkriterien haben Tests (Go, vitest, e2e); Browserprüfung laut build.md grün.
Urteil: OK
