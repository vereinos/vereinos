# Beiträge B3b-1: Rücklastschrift, Bankgebühr und Wiedereinzug (Backend)

## Ziel
Die Kassenwartin sieht auf dem Kontoauszug eine Rücklastschrift und hat im Modul bisher keinen Weg, sie zu erfassen: der Posten bleibt „bezahlt“, das Mandat aktiv. Danach bucht sie die Rücklastschrift je Einzugsposten mit Grundcode, das Mandat wird bei MD01/AC04 ungültig, eine tatsächliche Bankgebühr kann als Sollposten entstehen, und ein Wiedereinzug passiert nur, wenn sie ihn in der Laufvorschau bewusst anhakt (Konzept `docs/konzept-beitraege.md` Abschnitt 5 Ablauf 4 „Im Einzug“ und Ablauf 6, Abschnitt 6, R8).

## Umfang
Nur `modules/beitraege` (Go, Store, Tests, README) und `docs/datenschutz/beitraege.md`; keine Oberfläche, keine Kern-Migration.
- **Migration `0008_returns.sql`:** Teil-Unique-Index `payments (collection_item_id, charge_id) WHERE method = 'RETURN'`; `BEFORE INSERT`-Trigger auf `payments`: `RETURN` nur mit `collection_item_id` und `return_reason IN ('AC04','AC06','AM04','MD01','MD06','MS02','SL01','OTHER')`.
- **Store `internal/store/returns.go`** `ReturnItem(ctx, itemID, in ReturnInput, sub)` in einer Transaktion (`_txlock=immediate`):
  - nur Einzugsposten eines `BOOKED`-Laufs (sonst `409 collection_not_booked`), höchstens einmal (`409 already_returned`), immer die ganze Transaktion;
  - `returned_on`: ISO-Datum, ≥ Ausführungsdatum, ≤ heute, ≤ Ausführungsdatum + 13 Monate (sonst `409 return_too_late` bzw. `400 invalid`);
  - je Zeile aus `collection_item_charges` eine Zahlung `RETURN` = −(Betrag der zugehörigen `DEBIT`-Zahlung), `charge_id` wie die `DEBIT`-Zahlung, `paid_on = returned_on`, `retain_until` wie andere Zahlungen;
  - `MD01`, `AC04`: Mandat → `INVALID`, `ended_on = returned_on`, `retain_until` wie beim Widerruf (vorhandener Weg in `mandates.go`), `audit MANDATE_CHANGED` Detail `INVALID`. Alle anderen Codes (auch `MD06`) lassen das Mandat unverändert;
  - `audit RETURN_BOOKED`, `object_id` = Einzugsposten, Detail = Grundcode als Buchstabenwort (die `audit.detail`-Prüfung lässt keine Ziffern zu): `AC04 ACCOUNT_CLOSED`, `AC06 ACCOUNT_BLOCKED`, `AM04 INSUFFICIENT_FUNDS`, `MD01 NOT_AUTHORISED`, `MD06 REFUND_REQUEST`, `MS02 REFUSED_BY_DEBTOR`, `SL01 DEBTOR_BANK_SERVICE`, `OTHER OTHER`.
- **Bankgebühr (optional, R8):** Felder `fee_cents` (1–5 000), `fee_member`, `fee_actual`. Mit `fee_cents` Pflicht: `fee_actual = true` (sonst `400 fee_not_confirmed`) und `fee_member` = ein Mitglied der Posten dieses Einzugspostens (bei genau einem Mitglied darf es fehlen). Es entsteht **ein** Sollposten: `member = fee_member`, `fee_type_id = "rf:" + item_id` (eindeutiger Schlüssel je Rücklastschrift, keine Beitragsart des Kerns), `department_id` vom zurückgebuchten Posten dieses Mitglieds, `period` = Jahr von `returned_on`, `due_on = returned_on`, `revision 1`, `base_cents = amount_cents = fee_cents`. Storno/Korrektur wie bei jedem Posten. Gebührenposten erhalten in allen Posten-Antworten `kind: "return_fee"` (sonst `"fee"`) und werden **nie** in einen Einzugslauf genommen (Überspringgrund `return_fee`); bezahlt wird per Überweisung, bar oder Verrechnung.
- **Laufauswahl (`selectCharges`):** Ein Schlüssel `(member, fee_type_id, period)`, dessen letzter Einzugsposten in einem `BOOKED`-Lauf eine `RETURN` hat, wird mit Grund `returned` übersprungen – außer sein Einzugsposten steht in `recollect_item_ids`. Wiedereinziehbar ist ein Einzugsposten nur, wenn: Grundcode `AM04`, `MS02` oder `SL01`; sein Mandat `ACTIVE`, ohne `ended_on` und am Ausführungsdatum nicht verfallen; mindestens ein Schlüssel noch offen und nicht im Einzug. Übernommene Schlüssel laufen danach durch die normalen Regeln (aktueller Zahler, dessen Mandat, Guthaben, Höchstzahl).
- **API (alle `beitraege.einziehen`, Rollen-Tabellentest):**
  - neu `POST /api/collection-items/{id}/return` `{returned_on, reason, fee_cents?, fee_member?, fee_actual?}` → `201` mit Einzugsposten und Gebührenposten-ID; Log nur „collection item returned“ ohne Beträge, Codes, Kennungen von Personen.
  - `GET /api/collections/preview`: neues Feld `recollect` (Liste mit `id` des Einzugspostens, `mandate_reference`, `amount_cents` = Betrag des zurückgebuchten Einzugspostens, `reason`, `returned_on`), sortiert nach `returned_on`, dann Referenz; nie `null`. Optionaler, wiederholbarer Query-Parameter `recollect=<id>` rechnet die Vorschau (Anzahl, Summe, Posten) mit diesen Häkchen.
  - `POST /api/collections`: optionales `recollect_item_ids` (ohne Feld = keine Wiedereinzüge); jede ID muss zum Anlegezeitpunkt in `recollect` stehen, sonst `409 recollect_invalid`; Duplikate `400 invalid`; höchstens 5 000.
  - `GET /api/collections/{id}`: Einzugsposten bekommen optional `returned` `{returned_on, reason}`.
  - Gebühren-Hinweis als Konstante `store.ReturnFeeHint = "returns.feeHint"` (Muster `FileHashHint`); Text siehe Prüfpunkt R8, B5-iii trägt ihn in `web/beitraege` ein.
- `README.md`: Ablauf Rücklastschrift, Codes und Folgen, Wiedereinzug, Gebühr; Modulversion setzt der builder beim Merge.

## Nicht im Umfang
Oberfläche (B5-iii); Vorabankündigung und Kassenprüfung (B3b-2); Teilrückbuchung (gibt es bei SEPA nicht); Rücknahme einer gebuchten Rücklastschrift (Korrektur über Zahlung/Verrechnung von Hand); Erstattung über `REFUND` (besteht seit B1b); CAMT-Abgleich (B8); automatischer Wiedereinzug.

## Akzeptanzkriterien
1. Lauf `BOOKED` → `POST /api/collection-items/{id}/return` mit `AM04` legt je `collection_item_charges`-Zeile genau eine `RETURN`-Zahlung in Höhe der `DEBIT`-Zahlung an; offene Beträge der Schlüssel steigen entsprechend; `audit RETURN_BOOKED` mit Detail `INSUFFICIENT_FUNDS`.
2. Zweiter Aufruf für denselben Einzugsposten → `409 already_returned`, auch bei zwei gleichzeitigen Aufrufen (Test mit Goroutinen) entsteht keine doppelte `RETURN`.
3. Einzugsposten in Lauf `CREATED`, `SUBMITTED`, `DISCARDED`, `REJECTED` → `409 collection_not_booked`; `returned_on` vor dem Ausführungsdatum, in der Zukunft oder später als 13 Monate danach → abgelehnt (Tabellentest inkl. Monatsende 31.01. + 13 Monate).
4. `MD01` und `AC04` setzen das Mandat auf `INVALID` mit `ended_on`; `MD06`, `AM04`, `AC06`, `MS02`, `SL01`, `OTHER` ändern es nicht (Tabellentest); unbekannter Code → `400 invalid`, direkter SQL-`INSERT` mit falschem Code scheitert am Trigger.
5. „Im Einzug“ (Konzept Ablauf 4): Lauf 1 `BOOKED` → `RETURN AM04` → Vorschau zeigt den Einzugsposten in `recollect` und den Schlüssel in `skipped` mit `returned`; Lauf 2 ohne `recollect_item_ids` nimmt ihn nicht, mit Häkchen schon; ohne `RETURN` taucht er nie in `recollect` auf und wird nie erneut eingezogen.
6. Nicht in `recollect`: Codes `AC04`, `AC06`, `MD01`, `MD06`, `OTHER`; Mandat `REVOKED`/`EXPIRED`/`INVALID` oder am Ausführungsdatum verfallen; Schlüssel inzwischen bezahlt oder in einem neuen Lauf. `recollect_item_ids` mit einer solchen ID → `409 recollect_invalid`, kein Lauf entsteht.
7. Vorschau mit `recollect=<id>` liefert dieselben `nb_of_txs`/`ctrl_sum_cents` wie der danach mit denselben IDs angelegte Lauf; ohne Parameter bleiben alle bisherigen Felder der Vorschau unverändert (bestehende Tests grün).
8. Gebühr: mit `fee_cents=350`, `fee_actual=true` entsteht ein Sollposten `kind=return_fee` über 3,50 € beim gewählten Mitglied; ohne `fee_actual` → `400 fee_not_confirmed`; `fee_member` außerhalb des Einzugspostens → `400 invalid`; `fee_cents` 0 oder > 5 000 → `400 invalid`; Rücklastschrift und Gebühr entstehen nur gemeinsam (Fehler beim Gebührenposten rollt alles zurück).
9. Gebührenposten erscheint in offenen Posten, lässt sich stornieren und per Überweisung bezahlen, wird von keinem Einzugslauf genommen (`skipped` mit `return_fee`) und von keiner Sollstellung angefasst.
10. Rechte: `POST …/return` und die neuen Vorschau-/Anlegefelder nur mit `beitraege.einziehen` (sonst 403), ohne Origin/CSRF wie bestehende `POST`-Routen abgelehnt; Rollen-Tabellentest erweitert.
11. `/vos/export` enthält `RETURN`-Zahlungen mit Grundcode und Gebührenposten des Mitglieds; `/vos/erase` lässt sie unter Pseudonym bis Fristende stehen; `/vos/records` und `docs/datenschutz/beitraege.md` nennen Grundcode und Bankgebühr mit Zweck und Frist.
12. `./scripts/check` grün; Logs der neuen Wege enthalten keine Beträge, Grundcodes, Referenzen, IBAN-Teile oder Pseudonyme (Test mit Log-Puffer).

## Sicherheit & Datenschutz
- Recht `beitraege.einziehen` (Konzept Abschnitt 6, „Rücklastschriften“); nie Gast-Recht. Keine frische Bestätigung nötig (keine Datei, kein Gläubigerwechsel); Restore-Sperre betrifft die Rücklastschrift nicht, der Unique-Index verhindert Doppelbuchung.
- Grundcode (z. B. AM04 „mangels Deckung“) verrät die finanzielle Lage: nur in `payments.return_reason`, im Export an die betroffene Person, nie in Logs; Frist wie Zahlungen (Kalenderjahr + 8 Jahre, R6), im Audit nur als Buchstabenwort, 2 Jahre.
- Gebührenposten: Buchungsbeleg, Frist wie Sollposten; keine neue Datenart über das Mitglied hinaus.
- Zahlungen, Sollposten, Einzugsposten bleiben unveränderlich (bestehende Trigger); keine IBAN wird geöffnet.

## Prüfpunkt R8
Vom Maintainer vor dem Merge zu prüfen (Konzept Abschnitt 7, R8):
- **Regel im Code:** Gebühr nur als tatsächlich von der Bank belastete Rücklastschriftgebühr; kein Pauschalbetrag, keine Voreinstellung, keine Einstellung „Standardgebühr“; Pflicht-Häkchen `fee_actual`; Obergrenze 50,00 €; nie automatisch per Lastschrift eingezogen.
- **Hinweistext `returns.feeHint`** (de): „Nur die Gebühr eintragen, die die Bank dem Verein für diese Rücklastschrift tatsächlich belastet hat (laut Kontoauszug). Eine Pauschale oder Bearbeitungsgebühr darf nur verlangt werden, wenn Satzung oder Beitragsordnung sie vorsehen.“
  (en): "Only enter the fee the bank actually charged the club for this return (as shown on the bank statement). A flat or handling fee may only be charged if the statutes or fee regulations provide for it."
- **Häkchen `returns.feeActual`** (de): „Gebühr laut Kontoauszug, keine Pauschale“ (en): "Fee as on the bank statement, not a flat rate".
- Offen für den Maintainer: ob die Gebühr auch bei MD01/MD06 (Erstattung durch den Zahler) verlangt werden darf – der Code erlaubt sie bei jedem Code, README sagt „im Zweifel nicht“.

## Vorbild
OpenJVerein: Rücklastschrift als Gegenbuchung zur Lastschrift am Mitgliedskonto, Gebühr als eigene Sollbuchung. Übernommen: Gegenbuchung statt Löschen, Gebühr als eigener Posten; nicht übernommen: automatische Gebühr und automatischer Wiedereinzug.

## Später
Oberfläche Rücklastschrift und Häkchen in der Vorschau (B5-iii); Gebühr optional mit einziehen (nach R8); Rücklastschriften aus CAMT.054/053 vorschlagen (B8); Mahnstufe nach Rücklastschrift (B7).
