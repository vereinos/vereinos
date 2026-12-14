# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht selbst ausgeführt (Aufruf wurde von der Berechtigungsprüfung abgelehnt); laut build.md grün, `browsercheck --module beitraege` Exit 0. Review auf Grundlage des Diffs.

## Befunde
1. [niedrig] web/beitraege/src/components/return-dialog.tsx (Zahler-Abschnitt, `payers.length === 0 && mandates.data`) – Solange `/api/mandates` noch lädt oder fehlschlägt, ist mit Gebühr weder Zahlerzeile noch Auswahl sichtbar, „Buchen“ aber gesperrt (`feeMemberFirst`) ohne erreichbare Abhilfe → bei `mandates.isLoading`/`isError` einen Lade- bzw. Fehlerhinweis mit Neuladen zeigen oder die Auswahl anbieten.
2. [niedrig] web/beitraege/src/components/return-dialog.tsx (`setError … context: withFee ? 'fee_member' : 'returned_on'`) – Der Kontext wird geraten, weil der Server kein Feld nennt; der Text `error.invalidFeeCents` ist im Dialog praktisch nicht erreichbar. Dokumentiert in build.md, daher nur Hinweis → akzeptabel, bei Server-Feldangabe später ersetzen.
3. [niedrig] web/beitraege/src/pages/collection-new.tsx – Beim Wechsel des Einzugstags bleiben angehakte IDs bestehen und führen über `recollect_invalid` zum Zurücksetzen mit Meldung. Verhalten korrekt und durch den Server abgesichert; ein Zurücksetzen schon in `choose` wäre ruhiger, aber nicht nötig.

Geprüft ohne Befund: `sending`-Ref und einmaliges Senden; kein `fee_*` bei MD01 (`feeAllowed`); Obergrenze und Tagesgrenzen am Feld; Pflicht-Häkchen mit sichtbarem Grund und `aria-describedby`; 409 lädt neu und Dialog bleibt offen; `recollect_item_ids` nur bei Auswahl, wiederholtes `recollect=`; `placeholderData` nur bei gleichem Tag, „Anlegen“ währenddessen gesperrt; Warnungen mit Symbol, Text und Link, ohne Sperre; Gebührenposten und `RETURN`-Zahlung; B5-ii-Kleinkram (`today`-Bedingung, `aria-describedby`, Offline-Hinweis, entfernte Doppelabsicherung); Hilfe je 56 Zeilen mit beiden Ankern; keine neuen Abhängigkeiten; Recht und `BOOKED` bestimmen den Knopf, die Angabe „Zurückgebucht“ sehen alle. Jedes Akzeptanzkriterium hat laut Diff vitest-Fälle bzw. `einzug.spec.ts`.

Urteil: OK
