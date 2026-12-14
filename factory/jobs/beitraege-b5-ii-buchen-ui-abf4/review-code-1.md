# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht selbst ausgeführt (Aufruf vom Berechtigungssystem abgelehnt, nicht umgangen). Laut build.md grün; vor dem Merge bitte einmal selbst laufen lassen.
## Befunde
1. [niedrig] web/beitraege/src/pages/collection.tsx (RejectDialog) – Der Bestätigen-Knopf ist über `disabled={!checked || busy || !online}` gesperrt und zusätzlich über `checked && onConfirm()` abgesichert; das ist doppelt, aber harmlos → so lassen oder die zweite Absicherung streichen.
2. [niedrig] web/beitraege/src/pages/collection.tsx – `due` bleibt gesperrt, solange `/api/me` nicht geladen ist. Das ist sicher, und der Server entscheidet ohnehin (`not_due`). Der Grund steht dann als „Ab <Tag> möglich“ da, obwohl er nur „lädt noch“ lautet → optional, kein Muss.
3. [niedrig] web/beitraege/src/pages/mandates.tsx – Die Importreihenfolge ist nicht alphabetisch (`cn` vor `input`). Das ist kosmetisch → optional.
Geprüft ohne Befund:
- AK 1–6: Die Knöpfe hängen an `may.collect && SUBMITTED`. Alle Übergänge laufen durch den einen `sending`-Ref. `{to:"REJECTED", statement_checked:true}` geht genau einmal hinaus. Die Sperren für Restore und Ausführungstag sind gesetzt, der Grund steht als Text (`aria-describedby`). `not_due`, `restore_unconfirmed` und `invalid_transition` sind behandelt. `booked_cents` wird nur bei BOOKED angezeigt, bei Abweichung mit Hinweis.
- AK 7: Die Spalte hat `hidden lg:table-cell`, die Karten sind unverändert.
- AK 8: `SetupLink` nennt ohne Recht die Rolle und verlinkt `/hilfe/beitraege#einrichtung`.
- AK 9/10: Die Hilfeseiten de und en sind da, `beitraege.md` hat 58 Zeilen, und `maxLines` ist 60. Es gibt keine alten Links `beitraege#mandate|einzug` mehr (grep leer). `HELP_PAGES` ist ergänzt.
- Keine Go-Route geändert, keine neue Abhängigkeit, keine festen Farben, keine personenbezogenen Daten neu.
Urteil: OK
