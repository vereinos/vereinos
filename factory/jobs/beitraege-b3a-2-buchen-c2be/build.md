## Runde 1
Status: FERTIG
Commits: e8a1b6a4 beitraege: book or reject a submitted collection
Geändert:
- `modules/beitraege/internal/store/migrations/0007_booking.sql` – Unique-Index `payments_debit_once` (partiell, `method='DEBIT'`) und `mandates.iban_changed_at` (CHECK: nur bei `amend_smnda=1`); keine Kern-Migration.
- `store/booking.go` (neu) – `book`/`bookMandate`: DEBIT je `collection_item_charges`-Zeile, `last_collected_on = max`, Leeren der Meldungen nach den Regeln der Spec, `ErrNotDue`, `bookedCents`.
- `store/collections.go` – `SetCollectionState(ctx, id, to, statementChecked, sub)` mit Übergangstabelle, Idempotenz im Zielzustand, `REJECTED` nur mit Häkchen (vor der Transaktion geprüft, auch wenn schon abgelehnt), `Collection.BookedCents` (nur im Einzel-Lauf, nicht in der Liste).
- `store/charges.go` – `Payment.CollectionItemID`, `insertPayment` schreibt `collection_item_id`, `paymentColumns` liest es (Posten-Detail zeigt es).
- `store/mandatechange.go` – `ChangeMandate` setzt `iban_changed_at` mit `iban_changed_on`.
- `api/collections.go`, `api/server.go` – `statement_checked` im Body, `409 not_due`, Log-Zeile „collection state“ nur mit Zustand und Anzahl.
- Tests: `store/booking_test.go` (neu: Buchen, in_collection nach BOOKED, Änderungsmeldungen als Tabellentest, Ablehnen, gleichzeitiges Buchen, Restore-Sperre, Fehler-Hooks, Migration 0007 auf B3a-1-DB mit Lauf), `api/collections_test.go` (Rollen-Fälle REJECTED 200 / BOOKED 409 not_due, `TestCollectionBooking` mit Log-Prüfung), bestehende Zustandstests an die Idempotenz angepasst.
- `modules/beitraege/README.md`, `docs/datenschutz/beitraege.md` – Zustände, `statement_checked`, `not_due`, `booked_cents`, DEBIT als Beleg, Löschen von `old_iban_enc` beim Buchen, Audit-Details.
- `module.json` – Version 2026.11.10, Rechte unverändert.
Prüfungen: ./scripts/check – grün
Review-Punkte: – (Runde 1)

Offene Punkte aus der Spec:
- **Storno eines gebuchten Postens:** fachlich erlaubt und so umgesetzt. `checkNotInCollection` sperrt weiter nur `CREATED`/`SUBMITTED`; nach `BOOKED` (und `REJECTED`) gilt B1b. Die `DEBIT`-Zahlung bleibt (unveränderlich) und wird Guthaben auf dem Schlüssel – Test in `TestBookCollection` (Saldo −6000 nach Storno). Korrektur entsprechend (Storno + neue Revision; die neue Revision ist in keinem Lauf).
- **Gläubigerwechsel zwischen Anlegen und Buchen:**
  - Posten ohne alte Gläubiger-ID, Wechsel danach: `PutCreditor` setzt am Mandat `amend_old_creditor_id` = ID des gebuchten Laufs; Buchen lässt sie stehen (`creditor_changed_at > created_at`) – richtig, der Folgelauf meldet sie (Test).
  - Posten mit alter ID X, erneuter Wechsel Y→Z nach dem Anlegen: Buchen lässt X stehen (Test). Der Folgelauf meldet dann X als alte ID, korrekt wäre Y (die ID des gebuchten Laufs). Bewusst offen wie in der Spec unter „Später“: dafür muss die Gläubiger-ID am Lauf gespeichert werden. Praktisch selten (zwei Gläubigerwechsel innerhalb eines Laufs); eine Datei mit Y nach dem Wechsel auf Z lässt sich ohnehin nicht mehr herunterladen (`file_changed`).
  - `creditor_changed_at` ändert sich bei jeder Änderung der Gläubiger-Daten (auch Name/IBAN). Dann bleibt die alte ID ebenfalls stehen und wird einmal mehr gemeldet – konservativ im Sinne der Spec („im Zweifel stehen lassen“).

Hinweise für Reviewer:
- AK 3 „Grund `in_collection` nach BOOKED“: Nach dem Buchen ist der Saldo 0, der Schlüssel erscheint in der Vorschau gar nicht (weder Posten noch übersprungen). `in_collection` greift erst, wenn ein gebuchter Posten ohne `RETURN` wieder offen wäre; über die API geht das heute nicht. `TestBookedInCollection` stellt das per SQL her (OFFSET −3000) und prüft `in_collection`, danach mit `RETURN` des Einzugspostens die Wiederaufnahme (B3b-Vorbereitung).
- Idempotenz „für alle Zielzustände“: gilt für SUBMITTED, DISCARDED, BOOKED, REJECTED. `CREATED → CREATED` bleibt `409 invalid_transition`, weil `CREATED` kein Ziel eines Wechsels ist. Bestehende Tests (`TestCollectionStates`) entsprechend angepasst: zweimal SUBMITTED bzw. DISCARDED ist jetzt `200` ohne Audit.
- Zeitvergleiche in Go statt SQL: `iban_changed_at < created_at` als Zeitpunkte; ohne `iban_changed_at` wird `iban_changed_on` mit dem Tag von `created_at` **in der Zeitzone des Vereins** verglichen (`iban_changed_on` ist ein lokaler Tag; `date(created_at)` in SQLite wäre UTC und könnte bei negativen Offsets eine spätere Änderung fälschlich leeren).
- Ist das Mandat beendet, wird beim Buchen auch `retain_until` mit `MandateRetainUntil(neuer letzter Einzug, Ende)` neu gesetzt (Frist „14 Monate nach dem späteren Datum aus letztem Einzug und Ende“); `updated_by_sub/updated_at` des Mandats bleiben unverändert (Buchen ist keine Mandatsänderung, steht im Audit des Laufs).
- `Payment` hat jetzt `collection_item_id` im JSON (Posten-Detail); `PaymentExport` unverändert. Manueller Weg nimmt `DEBIT` weiter nicht an (`manualMethods`).
- Gleichzeitiges Buchen: `_txlock=immediate` serialisiert; der zweite sieht `BOOKED` und antwortet idempotent. Zusätzlich fängt der Index eine doppelte Zahlung ab (Test mit direktem INSERT).
- Modulversion 2026.11.10 – B5-i hebt evtl. ebenfalls; beim Merge die höhere nehmen.
