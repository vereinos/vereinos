# Beiträge B3a-1: Einzugslauf, pain.008.001.08, Bankarbeitstage, Download und Restore-Sperre (Backend)

## Ziel
Nach B2b hat die Kassenwartin Sollposten, Mandate und Gläubiger-Daten, kann aber noch nichts einziehen. Danach legt sie einen Einzugslauf an: eine Lastschrift je Mandat zu einem gültigen TARGET2-Bankarbeitstag. Die Datei `pain.008.001.08` wird jedes Mal deterministisch neu erzeugt und darf nur geschützt heruntergeladen werden. Nach einer Gläubiger-Änderung oder einem Restore muss sie vorher eigens bestätigen (Konzept Abschnitte 4, 5.4, 9; Auflage Security-Review B2b). Der Job ist geteilt, weil er mehr als 12 AK hätte. B3a-2 bringt Buchen und Ablehnen (siehe „Später“).

## Umfang
- **Migration `0005_collections.sql`** (nächste freie Nummer; kollidiert sie mit B4b-ii, wird beim Merge umbenannt), alle Tabellen `STRICT`, keine Kern-Migration:
  - `collections(id, msg_id, collection_date, count, total_cents, creditor_iban_last4, file_sha256, state CHECK IN ('CREATED','SUBMITTED','BOOKED','DISCARDED','REJECTED'), created_by_sub, created_at, state_by_sub, state_at, retain_until)`
  - `collection_items(id, collection_id, mandate_id, mandate_reference, end_to_end_id, amount_cents, holder_name (Kopie), iban_last4, amend_smnda, amend_old_creditor_id (Kopie zum Zeitpunkt des Laufs, ohne IBAN), retain_until, UNIQUE(collection_id, mandate_id))`
  - `collection_item_charges(item_id, charge_id, amount_cents, PK(item_id, charge_id))`
  - `settings.restore_ack`
  - Trigger: Posten und Zuordnungen sind unveränderlich. Bei `collections` ändern sich nur `state`, `state_by_sub` und `state_at` (sowie `*_by_sub` auf NULL beim Erase). Löschen erst nach `retain_until` (Ende des Jahres von `collection_date` + 8 Jahre, über den vorhandenen Helfer).
- **Paket `internal/sepa`** (reine Funktionen, nur Standardbibliothek):
  - `bankdays.go`: TARGET2-Schließtage als einzige Stelle. Dazu gehören Wochenende, 1.1., Karfreitag, Ostermontag, 1.5., 25.12. und 26.12. (Osterformel). Außerdem `EarliestCollection(today, leadDays)` mit heute + `lead_days` Bankarbeitstagen.
  - `pain008.go`: erzeugt die Datei mit `encoding/xml`, nicht über Text-Templates.
    - Eine `PmtInf` mit `CORE`, immer `RCUR` (E7), `ChrgBr SLEV`, `CdtrSchmeId`, `CdtrAgt`/`DbtrAgt` mit `NOTPROVIDED`.
    - Je Mandat eine `DrctDbtTxInf` mit `MndtId`, `DtOfSgntr` und `Ustrd`. Der Verwendungszweck ist „Mitgliedsbeitrag <Jahre> <Referenz>“, ohne Namen und ohne Mitgliedsnummer (Annahme: so hängt die Datei nicht vom Register ab).
    - `AmdmntInd=true` mit `OrgnlDbtrAcct/Othr/Id=SMNDA` bzw. `OrgnlCdtrSchmeId`. Ist `amend_old_creditor_id` gleich der aktuellen ID (A→B→A), wird es ignoriert.
    - `CreDtTm` ist `collections.created_at`. `NbOfTxs` und `CtrlSum` berechnet der Server, in Cent mit Überlaufprüfung.
  - `translit.go`: wandelt in den SEPA-Grundzeichensatz um (ä→ae, ß→ss, sonst `?`→`.`) und kürzt auf die Feldlängen (Name 70, `Ustrd` 140).
  - `ids.go`: `MsgId` und `EndToEndId` sind deterministisch.
    - Sie sind HMAC-SHA256 mit einem neuen abgeleiteten Schlüssel aus `crypt` (eigenes Label) und werden gekürzt auf 35 Zeichen `[A-Za-z0-9]`.
    - `MsgId` geht über das Ausführungsdatum und die sortierten Sollposten-IDs, `EndToEndId` über Lauf-ID und Mandats-ID.
- **Auswahl** (`store`): Genommen werden fällige (`due_on ≤ collection_date`), offene Schlüssel `(member, fee_type_id, period)` mit Zahlart `DEBIT` und dem aktiven Mandat des **aktuellen** Zahlers. Für jeden Schlüssel wird der höchste nicht stornierte Posten mit dem offenen Betrag zugeordnet.
  - Übersprungen wird mit Grund: `no_payer`, `no_mandate`, `mandate_ended`, `mandate_expired` (`MandateExpiresOn` < heute, auch wenn der Tageslauf noch fehlt), `in_collection` (Definition „im Einzug“ aus Konzept 5.4, inkl. `BOOKED` ohne `RETURN`), `credit` (Summe je Mandat ≤ 0) und `limit`.
  - Höchstens 5 000 Mandate je Lauf; sortiert wird nach Referenz.
- **API** (Prüfreihenfolge, Origin, 64 KiB und JSON wie B1a; Schreiben in einer Transaktion mit `_txlock=immediate`):
  - `GET /api/collections/preview?date=` (`beitraege.einziehen`) schreibt nichts. Es liefert:
    - frühestes Datum, `NbOfTxs`, `CtrlSum`, Gläubigerkonto `DE89 •••• 1234` und übersprungene Posten mit Grund.
    - `creditor_change {iban_masked, changed_at, changed: true}`, wenn `creditor_changed_at` neuer ist als der jüngste Lauf, der nicht `DISCARDED`/`REJECTED` ist (oder es noch keinen Lauf gibt).
    - `restore_locked`.
  - `POST /api/collections {collection_date, creditor_confirmed_at?}` (`.einziehen`):
    - `400 invalid` bei einem Datum vor dem frühesten oder nach heute + 1 Jahr, bei Nicht-Bankarbeitstagen und ohne Posten.
    - `409 creditor_missing`.
    - `409 creditor_unconfirmed`, wenn `creditor_change` anstünde und `creditor_confirmed_at` nicht genau `creditor_changed_at` ist; das gilt auch, wenn sich die Daten seit der Vorschau geändert haben.
    - Legt Lauf, Posten und Zuordnungen an, berechnet `file_sha256` und schreibt Audit `STATE_CHANGED CREATED`, bei Bestätigung zusätzlich `CREDITOR_CONFIRMED`.
  - `GET /api/collections` und `GET /api/collections/{id}` (`.lesen`): Zustand, `NbOfTxs`, `CtrlSum`, `••••1234`, die ersten 12 Zeichen von `file_sha256` mit Hinweistext-Schlüssel „mit Upload-Bestätigung der Bank vergleichen“, Posten mit Referenz, `••••last4` und Betrag.
  - `POST /api/collections/{id}/file {confirm: true}` (`.einziehen`): nur in `CREATED`.
    - Erzeugt die Datei neu. Weicht der SHA-256 ab, gibt es `409 file_changed` („Lauf verwerfen und neu anlegen“).
    - Header: `application/xml`, `Content-Disposition: attachment`, `no-store`, `nosniff`.
    - Schreibt Audit `FILE_DOWNLOADED` im selben Schritt. Scheitert das Audit, wird keine Datei ausgeliefert.
  - `POST /api/collections/{id}/state {to}` (`.einziehen`): nur `CREATED→SUBMITTED` und `CREATED→DISCARDED`, sonst `409 invalid_transition`. Schreibt `STATE_CHANGED CREATED_SUBMITTED` usw. Nach `DISCARDED` sind die Posten wieder offen.
  - Sollposten-Storno und -Korrektur ergeben `409 charge_in_collection`, solange der Posten in einem Lauf `CREATED`/`SUBMITTED` steht.
- **Restore-Sperre:**
  - `VOS_RESTORED_AT_FILE` wird bei jeder geschützten Anfrage gelesen. Ist es leer, gibt es keine Sperre; ist es unlesbar oder ungültig, gilt die Sperre (fail closed).
  - Ist die Zeit neuer als `restore_ack`, ergeben Anlegen, Download und Zustandswechsel `409 restore_unconfirmed`.
  - `POST /api/collections/restore-ack {restored_at}` (`.einziehen`; der Wert muss der Markierung entsprechen) setzt `restore_ack` und schreibt `RESTORE_ACK`. `GET /api/settings` liefert `restore {restored_at, acknowledged_at, locked}`.
- **Schlüssel:** Anlegen und Download brauchen `KeyForIBAN` (`503 key_unavailable` / `409 key_changed`, ohne Teildatei).
- **XSD:** Das offizielle ISO-20022-XSD trägt einen SWIFT-Hinweis, nach dem es nur mit Zustimmung weitergegeben werden darf. Es kommt deshalb **nicht in Git**.
  - Neues Skript `scripts/xsdcheck-pain008` (nur Docker, Exit 0/1/2 wie `browsercheck`): Es lädt das XSD von iso20022.org mit festem SHA-256 nach `.cache/xsd/`. Danach prüft `xmllint --noout --schema` in einem gepinnten Alpine-Image alle Golden-Files in `internal/sepa/testdata/`.
  - Keine Go-Abhängigkeit. `./scripts/check` bleibt ohne Netz.
- **Doku:**
  - `docs/datenschutz/beitraege.md`: Records `collections` und `collection_items`, neue Audit-Aktionen und der Abschnitt „Prüfpunkt R4“ (unten).
  - README: Routen, Restore-Sperre, Hinweis zu VM-Schnappschüssen und `xsdcheck`.
  - Die Manifest-Version wird auf die nächste freie gesetzt; Rechte bleiben unverändert.

## Nicht im Umfang
- `SUBMITTED→BOOKED` (Zahlungen `DEBIT`, `last_collected_on`, Leeren von `amend_*`/`old_iban_enc`), `REJECTED` mit Pflicht-Häkchen: B3a-2.
- Prüfung der Vorabankündigung im Lauf, Rücklastschrift und Wiedereinzug: B3b.
- Frische Bestätigung (Re-Auth) und Benachrichtigung: Dafür fehlt der Kern-Mechanismus. Bis dahin gilt das ausdrückliche `confirm`/`creditor_confirmed_at`.
- `FRST`, BIC und Anschrift außerhalb des EWR, Mitgliedsnummer im Verwendungszweck, Oberfläche (`web/`, B5).

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Migration 0005 läuft auf einer B2b-Datenbank mit Mandaten und auf einer leeren Datenbank; ein zweiter Start ändert nichts. Kein neues Modul in `go.mod`, `TestImports` ist unverändert.
2. Tabellentest Bankarbeitstage 2026–2030: Karfreitag und Ostermontag je Jahr, 1.5., 24.12. offen, 25./26.12. geschlossen, 31.12.→2.1. `EarliestCollection` gilt auch über Ostern und den Jahreswechsel. Ein Grep-Test zeigt, dass Schließtage nur in `bankdays.go` stehen.
3. Auswahl im Tabellentest:
   - Zwei Kinder an einem Elternmandat ergeben eine Transaktion mit der Summe und zwei Zeilen in `collection_item_charges`.
   - Jeder Grund aus „Auswahl“ kommt mindestens einmal vor; `mandate_expired` greift vor dem Tageslauf.
   - Eine Teilzahlung zieht nur den Rest ein; Posten der Zahlart Überweisung fehlen.
   - Ab der 5 001. Transaktion steht der Grund `limit`.
   - Die Vorschau schreibt keine Zeile.
4. Anlegen: Ein zweiter Lauf nimmt dieselben Posten nicht (`in_collection`). Nach `DISCARDED` nimmt er sie wieder. Storno eines Postens im Lauf ergibt `409 charge_in_collection`. UPDATE und DELETE auf Posten und Zuordnungen scheitern am Trigger.
5. Auflage Gläubiger:
   - Nach `PUT /api/settings/creditor` zeigt die Vorschau `creditor_change` mit maskierter IBAN und `changed_at`.
   - Anlegen ohne oder mit falschem `creditor_confirmed_at` ergibt `409 creditor_unconfirmed`; ändert sich der Gläubiger zwischen Vorschau und Anlegen, ebenso.
   - Mit dem richtigen Wert entsteht `CREDITOR_CONFIRMED`; der Folgelauf verlangt keine Bestätigung mehr.
6. Golden-Files (`testdata/*.xml`):
   - Abgedeckt sind ein Mandat, zwei Kinder an einem Mandat, SMNDA, Gläubigerwechsel, A→B→A (ohne `OrgnlCdtrSchmeId`), Umlaute/ß/`&` im Namen, sowie die Beträge 0,01 € und 999 999 999,99 € als Gesamtsumme.
   - Zweimal erzeugt ist die Datei bytegleich.
   - Ein Go-Test prüft Zeichensatz und Feldlängen aller Textknoten sowie `NbOfTxs`/`CtrlSum` gegen die Posten.
7. `scripts/xsdcheck-pain008` endet mit Exit 0 über alle Golden-Files; ein absichtlich kaputtes File ergibt 1. Der Lauf wird in `build.md` festgehalten.
8. Download:
   - Ist bytegleich zum Golden-Fall und hat die Header wie oben.
   - Schreibt `FILE_DOWNLOADED`; ein Fehler-Hook im Audit verhindert die Auslieferung.
   - Nach einer IBAN-Änderung am Mandat gibt es `409 file_changed`.
   - Ab `SUBMITTED` und ohne `confirm` gibt es 409 bzw. 400.
   - Ein falscher Schlüssel ergibt `409 key_changed` ohne Body.
9. Zustände: `CREATED→SUBMITTED` und `CREATED→DISCARDED` schreiben je `STATE_CHANGED`. Jeder andere Wechsel ergibt `409 invalid_transition`.
10. Restore-Sperre mit Testdatei:
    - Eine leere Datei sperrt nicht; eine neuere Zeit sperrt Anlegen, Download und Zustandswechsel; Müll in der Datei sperrt ebenfalls.
    - `restore-ack` mit falscher Zeit ergibt 400, mit richtiger hebt es die Sperre auf und schreibt `RESTORE_ACK`.
    - Eine spätere, neuere Markierung sperrt erneut.
11. Rollen-Tabellentest über alle neuen Routen:
    - 401 ohne Sitzung; 403 ohne `.einziehen` bzw. `.lesen`.
    - 403 bei fremder Origin, 413 über 64 KiB.
    - `conformtest.Run` ist grün.
12. Datenschutz:
    - Ein Log-Test über alle neuen Routen zeigt keine IBAN (auch nicht in Teilen), keine Namen, Referenzen, Pseudonyme, Beträge, keine `MsgId`/Hash-Werte und keinen Dateiinhalt.
    - Der Konto-Erase leert `created_by_sub` und `state_by_sub`; der Konto-Export nennt sie.
    - Der Member-Export listet die Einzugsposten seiner Sollposten mit Referenz und `••••last4`.
    - `TestRecordsDocumented` deckt `collections` und `collection_items` ab; die Doku enthält „Prüfpunkt R4“.

## Sicherheit & Datenschutz
- **Rechte:**
  - Vorschau, Anlegen, Download, Zustände und Restore-Bestätigung erfordern `beitraege.einziehen`; Liste und Detail `beitraege.lesen` (nur `last4`).
  - Kein `guest_rights`, nur `sdk/`.
- **Datei:** Sie wird nie gespeichert und nie geloggt (E12). Die volle IBAN steht nur im Arbeitsspeicher und in der Antwort. Jeder Download wird geprüft. Die deterministische `MsgId` schützt nur bei gleichem Lauf; der Schutz gegen Doppeleinreichung ist die Restore-Sperre. Gegen VM-Schnappschüsse hilft sie nicht (README).
- **Daten:** Einzugsposten (Kopie des Kontoinhabers, `iban_last4`) und Läufe dienen als Buchungsbeleg nach lit. c und bleiben bis Jahresende + 8 Jahre, auch nach einem Erase (Art. 17 Abs. 3 lit. b). Das Audit enthält weder IBAN noch Namen.
- **Logs:** nur Routenmuster, Status, Anzahlen und Fehlercodes.

## Vorbild
- **OpenJVerein:** Abrechnungslauf mit SEPA-Export (über hbci4java-sepa) und Umlaut-Ersetzung. Wir übernehmen: einen Lauf je Datei, Vorschau mit Summen, gleichbleibende Sequenz `RCUR`.
- **Technisch:**
  - Imkerei 3f: Muster der Restore-Markierung.
  - `scripts/browsercheck`: Docker-Prüfskript mit Exit 0/1/2.
  - B2b: Audit im selben Schritt wie die Ausgabe.

## Prüfpunkt R4 (Maintainer vor Merge, nicht blockierend für den Bau)
1. Ist `pain.008.001.08` nach DFÜ-Abkommen Anlage 3 (aktuelle Version, GBIC_5) richtig? Soll zusätzlich gegen das DK-XSD geprüft werden?
2. Transliteration (ä→ae) oder den erweiterten DK-Zeichensatz mit Umlauten zulassen?
3. Gilt SMNDA auch bei neuer IBAN innerhalb derselben Bank?
4. Nehmen drei Banken (Sparkasse, Volksbank, eine Direktbank) eine Testdatei mit `RCUR` beim Ersteinzug (R1, E7), `NOTPROVIDED` ohne BIC und dem Vorlauf aus `lead_days` an?
5. Reicht der Verwendungszweck „Mitgliedsbeitrag 2027 VFL-0042“?

## Später
- **B3a-2:** `SUBMITTED→BOOKED` (Zahlung `DEBIT` je `collection_item_charges`, `last_collected_on`, Leeren von `amend_*`/`old_iban_enc` nur für Mandate mit Meldung in diesem Lauf, laut `collection_items.amend_*`) und `SUBMITTED→REJECTED` mit Pflicht-Häkchen „Kontoauszug geprüft“, jeweils mit Restore-Sperre.
- Frische Bestätigung und Benachrichtigung des Vorstands, sobald der Kern das für Module anbietet.
- Mitgliedsnummer (K4) im Verwendungszweck, `FRST` als Einstellung, Nicht-EWR.
- B3b: Prüfung der Vorabankündigung in der Vorschau.
