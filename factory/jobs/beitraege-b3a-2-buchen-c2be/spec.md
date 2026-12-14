# Beiträge B3a-2: Einzugslauf buchen (BOOKED) oder als abgelehnt markieren (REJECTED) (Backend)

## Ziel
Nach B3a-1 kann die Kassenwartin einen Lauf anlegen und einreichen (`SUBMITTED`). Danach bleibt er aber für immer „im Einzug“: Die Posten bleiben offen, und Mandate zeigen weiter die Änderungsmeldung. Mit diesem Job bucht sie den eingereichten Lauf nach dem Kontoauszug. Dabei entsteht je Posten eine Zahlung `DEBIT`, das Mandat bekommt `last_collected_on`, und die gemeldete Änderung wird gelöscht. Hat die Bank den Lauf abgelehnt, setzt sie ihn mit dem Pflicht-Häkchen „Kontoauszug geprüft“ auf `REJECTED`, und die Posten sind sofort wieder offen (Konzept Abschnitt 3 „Ändern“, 4 „Zustände“, Abschnitt 9).

## Umfang
- **Migration `0007_booking.sql`** (nur Modul, `STRICT` bleibt):
  - `CREATE UNIQUE INDEX payments_debit_once ON payments (collection_item_id, charge_id) WHERE method = 'DEBIT'`. Das ist der Schutz gegen doppelte Buchung, auch über Transaktionsgrenzen hinweg.
  - `mandates.iban_changed_at TEXT` (RFC 3339 UTC). `ChangeMandate` setzt die Spalte bei jeder neuen IBAN, zusammen mit `iban_changed_on`. Bestehende Zeilen behalten NULL.
- **Store** (`store/collections.go`, neu `store/booking.go`): `SetCollectionState` kennt zusätzlich `SUBMITTED→BOOKED` und `SUBMITTED→REJECTED`. Alles läuft in einer Transaktion (`_txlock=immediate`) nach `checkRestore` (fail closed wie B3a-1).
  - **BOOKED** ist nur erlaubt, wenn heute ≥ `collection_date`; sonst `409 not_due`. Annahme: Vor dem Ausführungsdatum steht nichts auf dem Kontoauszug.
    - Je Zeile in `collection_item_charges` entsteht eine Zahlung mit `method=DEBIT`, `amount_cents` der Zeile, `paid_on=collection_date`, `collection_item_id` und `created_by_sub=sub`. `retain_until` kommt wie bisher aus `RetainUntil`. `insertPayment` bekommt dafür `collection_item_id`.
    - Je Posten bekommt das Mandat `last_collected_on = max(bisher, collection_date)`. Fehlt das Mandat (schon gelöscht), wird das übersprungen; die Zahlungen entstehen trotzdem.
    - `amend_smnda=0`, `old_iban_enc=NULL` und `iban_changed_at=NULL` werden nur gesetzt, wenn alle drei Bedingungen gelten:
      - Der Posten hat `amend_smnda=1`.
      - Die IBAN wurde seit dem Anlegen des Laufs nicht wieder geändert: `iban_changed_at < collections.created_at`. Ist `iban_changed_at` NULL, gilt `iban_changed_on < date(created_at)`; am selben Tag bleibt die Meldung stehen, damit keine Meldung verloren geht.
      - Das Leeren verletzt keinen CHECK; `iban_changed_on` bleibt als Historie.
    - `amend_old_creditor_id=NULL` wird nur gesetzt, wenn der Posten eine `amend_old_creditor_id` trägt und `settings.creditor_changed_at ≤ collections.created_at` gilt.
    - Audit `STATE_CHANGED SUBMITTED_BOOKED`.
  - **REJECTED** braucht `statement_checked=true`, sonst `400 invalid` (Feld `statement_checked`). Es entsteht keine Zahlung, und das Mandat bleibt unverändert. Weil `REJECTED` nicht „im Einzug“ ist, sind die Posten wieder offen, und Storno ist wieder möglich. Audit `STATE_CHANGED SUBMITTED_REJECTED`.
  - **Idempotent:** Steht der Lauf schon im Zielzustand, gibt es `200` mit dem unveränderten Lauf, ohne Zahlung und ohne Audit. Das gilt für alle Zielzustände; bei `REJECTED` wird das Häkchen trotzdem vorher geprüft. Jeder andere Wechsel ergibt weiter `409 invalid_transition`.
- **API:** `POST /api/collections/{id}/state {to, statement_checked?}` (`beitraege.einziehen`; Prüfreihenfolge, Origin und 64 KiB wie B1a). Die Antwort ist der Lauf wie bisher. `GET /api/collections/{id}` (`.lesen`) liefert zusätzlich `booked_cents` (Summe der `DEBIT`-Zahlungen des Laufs). Der manuelle Zahlungsweg nimmt `DEBIT` weiterhin nicht an.
- **Doku:**
  - `docs/datenschutz/beitraege.md`: Zahlungen `DEBIT` sind ein Beleg. `old_iban_enc` wird beim Buchen gelöscht (Löschfrist laut Konzept Tabelle 10). Dazu die Audit-Details.
  - README: neue Zustände, `statement_checked`, `not_due`.
  - Manifest-Version auf die nächste freie; Rechte unverändert.

## Nicht im Umfang
- Rücklastschrift `RETURN`, Wiedereinzug, Bankgebühr (R8) und die Prüfung der Vorabankündigung: B3b.
- Buchen einzelner Posten oder Teilbuchung: Es wird immer der ganze Lauf gebucht.
- Frische Bestätigung (Re-Auth): Dafür fehlt der Kern-Mechanismus; bis dahin gilt das ausdrückliche Häkchen.
- Oberfläche (`web/`): kommt mit B5-ii. Keine Kern-Migration.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Migration 0007 läuft auf einer B3a-1-Datenbank mit Läufen und auf einer leeren Datenbank; ein zweiter Start ändert nichts. `TestImports` und `go.mod` sind unverändert.
2. BOOKED, Grundfall: Ein Lauf mit zwei Kindern an einem Elternmandat ergibt zwei `DEBIT`-Zahlungen mit den Beträgen aus `collection_item_charges`, mit `paid_on=collection_date` und gesetztem `collection_item_id`. Der offene Saldo beider Schlüssel ist danach 0. `last_collected_on` ist gesetzt; ein älterer Wert wird angehoben, ein neuerer nicht verringert. Es gibt `STATE_CHANGED SUBMITTED_BOOKED`.
3. „Im Einzug“ (offen aus Review B3a-1): Ein neuer Lauf nach `BOOKED` nimmt die Posten nicht auf; der Grund ist `in_collection`. Storno eines gebuchten Postens ergibt kein `charge_in_collection`, sondern folgt den Regeln von B1b.
4. Änderungsmeldung im Tabellentest:
   - SMNDA ohne spätere Änderung wird geleert (`old_iban_enc` NULL).
   - Eine IBAN-Änderung nach dem Anlegen des Laufs lässt `amend_smnda`/`old_iban_enc` stehen.
   - Ein Gläubigerwechsel nach dem Anlegen lässt `amend_old_creditor_id` stehen.
   - Ein Posten ohne Meldung lässt eine inzwischen entstandene Meldung stehen.
   - Der Folgelauf meldet in diesen Fällen erneut `AmdmntInd`.
5. `BOOKED` vor `collection_date` ergibt `409 not_due` ohne Zahlung. `BOOKED`/`REJECTED` aus `CREATED`, `DISCARDED` oder dem jeweils anderen Endzustand ergeben `409 invalid_transition`.
6. REJECTED: Ohne oder mit `statement_checked=false` gibt es `400`; mit `true` gibt es `STATE_CHANGED SUBMITTED_REJECTED`, keine Zahlung und keine Mandatsänderung. Danach nimmt ein neuer Lauf dieselben Posten auf, und die Meldung `AmdmntInd` steht wieder darin.
7. Idempotenz: Zweimal `BOOKED` nacheinander ergibt zweimal `200`, aber nur einen Satz Zahlungen und ein Audit. Zwei gleichzeitige Anfragen (Goroutinen) ergeben genau einen Satz Zahlungen. Ein direkter zweiter `INSERT` einer `DEBIT`-Zahlung scheitert am Index `payments_debit_once`.
8. Unveränderlichkeit: UPDATE oder DELETE auf die neuen Zahlungen scheitert am Trigger. Die Zahlung lässt sich über den manuellen Weg nicht mit `DEBIT` anlegen (`400`).
9. Restore-Sperre: Eine neuere Markierung und eine unlesbare Markierung sperren `BOOKED` und `REJECTED` mit `409 restore_unconfirmed` (ohne Zahlung); nach `restore-ack` geht es.
10. Fehler mitten im Buchen (Fehler-Hook beim Audit oder beim Mandats-Update): Es entsteht keine Zahlung, und der Lauf bleibt `SUBMITTED`.
11. Rollen-Tabellentest: `401` ohne Sitzung, `403` ohne `beitraege.einziehen` (auch mit `.lesen`), `403` bei fremder Origin, `413` über 64 KiB. `conformtest.Run` ist grün.
12. Datenschutz:
    - Ein Log-Test über Buchen und Ablehnen zeigt keine IBAN, keine Namen, Referenzen, Beträge und keine Pseudonyme.
    - Der Member-Export listet die `DEBIT`-Zahlungen seiner Sollposten.
    - Der Konto-Erase leert `created_by_sub` der Zahlungen und `state_by_sub`.
    - `TestRecordsDocumented` bleibt grün.

## Sicherheit & Datenschutz
- **Rechte:** Buchen und Ablehnen erfordern `beitraege.einziehen`, das Lesen `beitraege.lesen`. Kein `guest_rights`; das Modul spricht nur über `sdk/`.
- **Belege:** Zahlungen `DEBIT` werden nie geändert, Korrektur nur über Storno bzw. `RETURN` (B3b). Sie bleiben bis Jahresende + 8 Jahre, auch nach einem Erase (Art. 17 Abs. 3 lit. b, Hold wie B1b).
- **Datensparsamkeit:** Die alte IBAN (`old_iban_enc`) wird beim ersten gebuchten Lauf mit dieser Meldung gelöscht. Im Zweifel bleibt sie stehen, damit keine Meldung an die Bank verloren geht. Das Buchen braucht keinen IBAN-Schlüssel.
- **Doppelbuchung:** Dagegen schützen die Transaktion, der Zustandsvergleich und der Unique-Index. Die Restore-Sperre verhindert, dass nach einem Restore ein schon gebuchter Lauf erneut gebucht wird.
- **Logs:** nur Routenmuster, Status, Anzahlen und Fehlercodes.

## Vorbild
OpenJVerein bucht nach dem Abrechnungslauf je Lastschrift eine Ist-Buchung, und der Lauf bleibt als Beleg. Wir übernehmen davon, dass der Lauf als Ganzes gebucht wird und je Sollposten-Zuordnung eine Zahlung entsteht. Technisch dienen B3a-1 (`SetCollectionState`, Restore-Sperre) und B1b (`insertPayment`, Trigger) als Vorlage.

## Später
- B3b: `RETURN` je Einzugsposten, Wiedereinzug mit Häkchen, Bankgebühr (R8), Prüfung der Vorabankündigung.
- B5-ii: Oberfläche „Gebucht“ und „Von der Bank abgelehnt“ (Assistent mit Häkchen, Texte über i18n).
- Gläubigerwechsel zwischen Anlegen und Buchen: `amend_old_creditor_id` müsste auf die ID des Laufs springen. Dafür muss die Gläubiger-ID am Lauf gespeichert werden.
- Frische Bestätigung, sobald der Kern sie für Module anbietet.
