# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

Geprüft: Spec, build.md, Diff main...HEAD (Migration 0007, store/booking.go, collections.go, mandatechange.go, charges.go, API, Tests, Doku).

## Befunde
1. [niedrig] store/booking_test.go – Das Neusetzen von `retain_until` bei beendeten Mandaten (`MandateRetainUntil(neuer letzter Einzug, Ende)`) und das Überspringen eines schon gelöschten Mandats (`sql.ErrNoRows` in `bookMandate`) sind in build.md zugesagt, aber durch keinen Test belegt (grep nach `ended_on` im Test: kein Treffer). Die Logik ist beim Lesen richtig (Frist nur steigend, weil `MandateRetainUntil` das spätere Datum nimmt und `last_collected_on` nie sinkt). → Je einen kleinen Test ergänzen: beendetes Mandat (retain_until = Einzug/Ende + 14 Monate) und Mandat vor dem Buchen gelöscht (Zahlungen entstehen, kein Fehler).
2. [niedrig] store/booking.go `bookMandate` – Das `UPDATE` wird immer ausgeführt und setzt `last_collected_on` auch dann, wenn der Wert gleich bleibt. Unschädlich (kein Trigger auf `mandates`), nur ein Hinweis. → Keine Änderung nötig.
3. [niedrig] AK 3 – Abweichung ist begründet und dokumentiert: Nach BOOKED ist der Saldo 0, der Schlüssel fehlt in der Vorschau, `in_collection` greift erst bei wieder offenem Posten. `TestBookedInCollection` deckt das per SQL ab. Akzeptiert.

## Bewertung der Schwerpunkte
- Buchungslogik: Je `collection_item_charges`-Zeile genau eine DEBIT (`paid_on=collection_date`, `collection_item_id`, `created_by_sub`), `retain_until` über `insertPayment`. Der Unique-Index fängt Doppelbuchung ab, der Test mit direktem INSERT liegt vor. `last_collected_on = max(bisher, Datum)` ist korrekt und getestet (älter wird angehoben, neuer bleibt).
- Leeren von `amend_*`: `amend_smnda`, `old_iban_enc` und `iban_changed_at` werden nur geleert, wenn der Posten `amend_smnda` trägt, das Mandat sie noch hat und die IBAN seit dem Anlegen unverändert ist (`iban_changed_at < created_at`). Ohne `iban_changed_at` gilt `iban_changed_on` < Tag von `created_at` in der Vereinszone. Das ist strenger und richtiger als `date(created_at)` in UTC; am selben Tag bleibt die Meldung stehen. `amend_old_creditor_id` wird nur bei `creditor_changed_at ≤ created_at` und vorhandener alter ID geleert. Der CHECK der neuen Spalte (`amend_smnda=1`) wird nie verletzt, weil beide gemeinsam geleert werden. Der Tabellentest deckt alle Fälle aus AK 4 ab.
- not_due: Prüfung gegen `s.today()` (Vereinszone) vor jeder Zahlung innerhalb der Transaktion, Fehler → 409 `not_due`, Rollback ohne Zahlung. Der API-Rollenfall prüft 409 nach Session, Origin und Recht.
- Zustandsübergänge: Übergangstabelle plus Idempotenz im Zielzustand (200, kein Audit, keine Zahlung). `REJECTED` prüft das Häkchen vor der Transaktion, auch im Zielzustand. `checkRestore` läuft vor dem Zustandslesen, also auch bei Idempotenz. `CREATED→CREATED` bleibt `invalid_transition`. Gleichzeitiges Buchen: `_txlock=immediate` plus Index, Test vorhanden. Fehler-Hooks (Audit und Mandats-Update) rollen zurück.
- Migration 0007: Läuft auf Stand 0006, `ADD COLUMN` mit CHECK und partieller Unique-Index sind in SQLite zulässig. Bestehende Zeilen behalten NULL. `TestMigration0007` prüft eine B3a-1-DB mit SUBMITTED-Lauf, das Buchen darauf und den zweiten Start ohne Schemaänderung.
- Datenschutz und Stabilität: Die Log-Zeile enthält nur Zustand und Anzahl, der Log-Test ist vorhanden. Kein neuer Import, `go.mod` unverändert.
- Testabdeckung AK 1–12: vorhanden. Lücke nur bei Befund 1.

Urteil: OK
