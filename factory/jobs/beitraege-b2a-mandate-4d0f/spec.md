# Beiträge B2a: Mandate (Backend) mit verschlüsselter IBAN, key_check, Prüfprotokoll und Fristen

## Ziel
Die Kassenwartin hat Zahler und Sollposten, kann aber keine SEPA-Mandate erfassen. Heute liegen IBANs in Excel auf privaten Rechnern. Danach erfasst sie Mandate im Modul: Die IBAN ist geprüft und mit einem Schlüssel aus dem Kern verschlüsselt, die volle Anzeige wird protokolliert, Mandate hängen an den Zahlern, und Auskunft, Löschung und Frist (R6: 14 Monate) sind geregelt (`docs/konzept-beitraege.md` Abschnitte 4, 5.3, 8, 9).

## Umfang
- **Manifest:** nächste freie Version (2026.11.4; ist sie durch B4b-i belegt, die nächste) und `"data_key": true` (`sdk/datenschluessel.md`). Keine neuen Rechte.
- **`internal/crypt`** (nur Standardbibliothek: `crypto/hkdf`, `crypto/aes`, `crypto/cipher`, `crypto/hmac`, `crypto/sha256`):
  - `Load(path)` liest `VOS_DATA_KEY_FILE` (genau 32 Byte). Unterschlüssel per HKDF-SHA256 mit getrennten Infos `beitraege iban enc v1`, `beitraege iban hmac v1` und `beitraege key check v1`.
  - `Seal/Open`: AES-256-GCM, zufällige 12-Byte-Nonce je Wert, gespeichert als `nonce‖ciphertext` (BLOB). Zusatzdaten sind `mandates.iban‖<mandate id>`, damit sich ein Wert nicht in ein anderes Mandat kopieren lässt.
  - `IBANHMAC(iban)` als Hex. `Check()` ergibt HMAC über den festen Text `vereinos beitraege key check v1`.
- **`key_check`, Zustand beim Start:**
  - Fehlt die Datei oder ist sie ungültig, ist der Zustand `key_unavailable`. Das Modul läuft trotzdem; die Mandats-Routen außer den Lese-Routen antworten mit `503 key_unavailable`.
  - Ist `settings.key_check` NULL und gibt es kein Mandat, schreibt der Start den Wert. Ist der Wert NULL, aber es gibt Mandate, ist der Zustand `key_changed`.
  - Weicht der Wert ab oder schlägt ein `Open` fehl, ist der Zustand `key_changed`. Dann sind Mandat anlegen, Zahler zuordnen, IBAN anzeigen und die Sollstellung (Vorschau und Lauf) mit `409 key_changed` gesperrt. Kein Absturz und keine Teilantwort.
- **Migration `0003_mandates.sql`** (alle `STRICT`, keine Kern-Migration):
  - `settings` bekommt `key_check TEXT` und `mandate_seq INTEGER NOT NULL DEFAULT 0`. Eine Nummer wird nie wiederverwendet, auch nicht nach dem Löschen.
  - `mandates` wie Konzept Abschnitt 4, ohne die B2b-Felder (`amend`, `old_iban_enc`, `holder_address`, `bic`). Dazu gehört `iban_enc BLOB`, `iban_hmac` (Index, nicht `UNIQUE`), `iban_last4`, `status` (CHECK mit allen vier Werten, B2a setzt nur `ACTIVE`/`REVOKED`), `last_collected_on`, `ended_on` und `retain_until`.
  - `payers` bekommt `mandate_id TEXT REFERENCES mandates(id) ON DELETE SET NULL` (`ALTER TABLE ADD COLUMN`).
  - `audit(id, at, sub, action, object_id, detail)`: `action` per CHECK auf `[A-Z_]`, höchstens 32 Zeichen; zulässige Werte als Go-Konstanten, damit B2b/B3 ohne Tabellenumbau erweitern können. Ein Trigger bricht jedes `UPDATE` ab und jedes `DELETE`, solange `at` jünger als 2 Jahre ist.
- **IBAN-Prüfung** (`store.ValidIBAN`):
  - Leerzeichen entfernen, Großbuchstaben, Prüfsumme mod 97 nach ISO 13616, Länge je Land aus einer Tabelle.
  - Nur **EWR-Länder** der SEPA-Zone. Sonstige SEPA-Länder (CH, GB, …) ergeben `400 iban_outside_eea`, denn sie brauchen BIC und Anschrift (Später).
  - Die IBAN erscheint in keiner Fehlermeldung.
- **Fristregeln an genau je einer Stelle:**
  - `store.MandateRetainUntil(lastCollected, endedOn *time.Time) string` ergibt das spätere Datum + `MandateRetainMonths = 14` Monate (R6, freigegeben 2026-11-23).
  - `AuditRetainYears = 2` (R7) gilt in Trigger, Fristlauf und `/vos/records`.
  - `retain_until` wird nur gesetzt, wenn ein Mandat endet.
- **Mandatsreferenz:** `<mandate_prefix>-<mandate_seq>`, z. B. `VFL-42`, höchstens 35 Zeichen, ohne Namen. Ohne Präfix gibt es `409 setup_missing`.
- **API** mit der Prüfreihenfolge, Origin-Prüfung und Grenze von 64 KiB aus B1a; Schreiben in einer Transaktion (`_txlock=immediate`):
  - `GET /api/mandates` und `GET /api/mandates/{id}` (`beitraege.lesen`) liefern Referenz, Kontoinhaber, `holder_member`, IBAN maskiert (`DE89 •••• 1234`), Status, `signed_on`, `ended_on` und die Zahler. Die volle IBAN ist nie dabei.
  - `POST /api/mandates` (`beitraege.einziehen`) mit `{holder_name 1–70, holder_member: Pseudonym|null (Pflichtfeld, muss im Body stehen), iban, signed_on (2000-01-01 bis heute), members: [Pseudonym…] (1–20), allow_duplicate?}`:
    - Die Pseudonyme werden gegen das Register geprüft. Gesperrte Mitglieder ergeben `409 member_held`.
    - Ist dieselbe IBAN schon gespeichert (`iban_hmac`) und `allow_duplicate` fehlt, kommt `409 iban_exists` mit der Referenz des vorhandenen Mandats.
    - Für jedes Mitglied in `members` wird die `payers`-Zeile angelegt oder geändert: `method=DEBIT`, `mandate_id`.
    - Es wird `MANDATE_CHANGED` mit `detail=CREATED` geschrieben.
  - `PUT /api/mandates/{id}/payers {members}` (`beitraege.einziehen`) ersetzt die Zuordnung. Bleibt danach kein Zahler, wird das Mandat beendet (s. u.). An einem beendeten Mandat kommt `409 mandate_ended`.
  - `POST /api/mandates/{id}/iban` (`beitraege.einziehen`) liefert die volle IBAN mit `Cache-Control: no-store`. Im selben Schritt schreibt es `IBAN_SHOWN` (sub, Zeit, Mandat). Schlägt das Schreiben fehl, gibt es keine IBAN.
  - `DELETE /api/mandates/{id}` (`beitraege.einziehen`) ist nur erlaubt, solange das Mandat nie eingezogen wurde (sonst `409 collected`), für Erfassungsfehler. Es schreibt `MANDATE_CHANGED` mit `detail=DELETED`.
- **Zahler beenden das Mandat:** Ändert `PUT /api/payers/{member}` (verwalten) den Zahlweg oder den Zahler, wird `mandate_id` NULL; `DELETE /api/payers/{member}` entfernt die Zeile. Hat ein aktives Mandat danach keinen Zahler mehr, bekommt es `ended_on = heute` und `retain_until` aus `MandateRetainUntil`. Den Ablauf übernimmt eine Store-Funktion `endOrphanedMandates(tx)`, die alle Wege nutzen.
- **Erase/Export** nach Konzept Abschnitt 8 (`/vos/erase`, `/vos/export`):
  - **Erase mit `subject_kind=member`:**
    - `payers`-Zeilen, in denen das Mitglied `payer_member` ist, bekommen `payer_member = NULL` und `mandate_id = NULL`.
    - Wo es Kontoinhaber ist, wird `holder_member = NULL`.
    - Danach `endOrphanedMandates`: Ein Mandat ohne Einzug in den letzten 14 Monaten wird gelöscht; sonst wird es `REVOKED` mit `retain_until`, und `retained` enthält dann `mandates`.
  - **Erase mit `subject_kind=account`:** `created_by_sub` und `updated_by_sub` werden NULL. `audit.sub` bleibt (lit. f, 2 Jahre), `retained` = `["audit"]`, wenn es Einträge gibt.
  - **Export für ein Mitglied:** volle IBAN und Kontoinhaber nur bei `holder_member` = Mitglied. Ist der Schlüssel falsch, steht dort `iban: null, iban_unreadable: true`. Sonst nur Referenz und `••••1234`.
  - **Export für ein Konto:** eigene Mandate (Referenz, Status, ohne IBAN und Kontoinhaber) und eigene `audit`-Zeilen.
- **Fristlauf:** `Store.PurgeMandates(ctx)` löscht Mandate mit `retain_until < heute` und `audit`-Zeilen, die älter als 2 Jahre sind. `main` ruft es in der täglichen Schleife neben `PurgeCharges` auf und loggt nur Anzahlen.
- **Doku:**
  - `docs/datenschutz/beitraege.md` und `/vos/records` bekommen die Einträge `mandates` (Zweck, lit. b/f, Frist R6 in Worten mit Beispiel), `mandates_by` und `audit`. Dazu kommt der Abschnitt „Prüfpunkt R5/R7“ unten.
  - Im README stehen die Routen, `data_key` und `409 key_changed` mit dem Hinweis „core.key aus dem Kern-Backup zurückholen“.

## Nicht im Umfang
Oberfläche (B5; **keine Änderung unter `web/`**, dort läuft B4b-i). Gläubiger-Felder, Mandat ändern (`amend`/SMNDA), Widerruf, Verfall nach 36 Monaten, Formular, `prenotices`, Kontoinhaber-Auskunft (alles B2b). `restored_at`/`restore_ack` und Einzug (B3a). BIC, Anschrift, Nicht-EWR-IBAN. Kern-Änderungen.

## Akzeptanzkriterien
1. `./scripts/check` ist grün: Manifest mit `data_key`, Migration 0003 auf einer B1b-Datenbank mit Zahlern und auf einer leeren Datenbank, zweiter Start ohne Änderung, neue Tabellen `STRICT`, `TestImports` unverändert, kein neues Modul in `go.mod`.
2. Tests für `crypt`:
   - `Open(Seal(x))` ergibt `x`.
   - Zwei `Seal` desselben Werts ergeben verschiedene Ciphertexte.
   - Ein Ciphertext mit fremder Mandats-ID, mit einem anderen Schlüssel oder mit einem gekippten Bit ergibt einen Fehler.
   - Die Unterschlüssel sind verschieden; `Check()` ist für denselben Schlüssel stabil.
3. Startzustände per Tabellentest über die API:
   - Ohne Schlüsseldatei antworten die Mandats-Routen außer den Lese-Routen mit `503 key_unavailable`, Sollposten gehen weiter.
   - Beim ersten Start wird `key_check` geschrieben.
   - Ein anderer Schlüssel ergibt `409 key_changed` bei Anlegen, Zuordnen, IBAN-Anzeige und Vorschau/Lauf der Sollstellung; ohne Absturz und ohne geschriebene Zeile.
   - `key_check` NULL bei vorhandenen Mandaten ergibt `key_changed`.
4. Tabellentest `ValidIBAN`:
   - gültige IBANs aus DE, AT, FR, NL, LU mit Leerzeichen und Kleinbuchstaben
   - falsche Prüfsumme, falsche Länge, unbekanntes Land
   - CH und GB ergeben `iban_outside_eea`
   - Keine Fehlermeldung enthält die Eingabe.
5. Anlegen:
   - Die Referenzen steigen (`VFL-1`, `VFL-2`), auch nach `DELETE` wird keine wiederverwendet.
   - Ohne Präfix kommt `409 setup_missing`.
   - Ohne Feld `holder_member` kommt `400 invalid`; mit `null` geht es.
   - Ein unbekanntes Pseudonym ergibt `400 invalid`, ein gesperrtes `409 member_held`.
   - Doppelte IBAN ergibt `409 iban_exists`, mit `allow_duplicate` geht es.
   - Die `payers`-Zeilen haben `DEBIT` und `mandate_id`.
   - In der Datenbank steht die IBAN weder im Klartext noch in einer anderen Spalte als `iban_enc` (Test durchsucht die Datei).
6. IBAN anzeigen:
   - Die Antwort enthält die volle IBAN mit `no-store`, und genau eine `IBAN_SHOWN`-Zeile mit sub und Mandat entsteht.
   - `GET`-Routen liefern nur die maskierte Form.
   - Scheitert das Schreiben ins Protokoll (Test mit Fehler-Hook), kommt die IBAN nicht.
7. Mandat beenden:
   - Ändern oder Löschen des letzten Zahlers sowie `PUT …/payers` mit leerer Liste setzen `ended_on` und `retain_until`.
   - Zuordnung an ein beendetes Mandat ergibt `409 mandate_ended`.
   - `DELETE` eines eingezogenen Mandats (`last_collected_on` im Test gesetzt) ergibt `409 collected`.
8. Tabellentest `MandateRetainUntil`:
   - ohne Einzug: ended 2027-03-15 → `2028-05-15`
   - Einzug 2027-10-31 nach Ende 2027-06-01 → `2028-12-31`
   - Monatsende: 2027-12-31 → `2029-02-28`
   - Grep-Test: `retain_until` von `mandates` wird nur über diese Funktion gesetzt.
   - `PurgeMandates` mit gestellter Uhr: Ein Mandat wird erst nach Fristende gelöscht, `payers.mandate_id` wird dabei NULL. `audit` wird erst nach 2 Jahren gelöscht.
   - Der Trigger verhindert `UPDATE` und ein frühes `DELETE` auf `audit`.
9. Erase je Fall aus Konzept Abschnitt 8:
   - selbst zahlend
   - Kind mit Elternteil als Mitglied
   - Kind mit Mandat eines Elternteils ohne Mitgliedschaft
   - zweites Mitglied am Mandat eines anderen
   - Kontoinhaber gelöscht → `holder_member = NULL`
   - Mandat ohne Zahler → ohne Einzug gelöscht; mit Einzug vor 3 Monaten (im Test gesetzt) `REVOKED` und `"mandates"` in `retained`
   - `conformtest.Run` ist grün.
10. Export für dieselben Fälle: volle IBAN nur beim Kontoinhaber, sonst Referenz und `••••1234`; bei falschem Schlüssel `iban_unreadable`. Für ein Konto ohne IBAN und Kontoinhaber, mit eigenen `audit`-Zeilen. Erase mit `subject_kind=account` leert `created_by_sub`/`updated_by_sub`, `audit.sub` bleibt.
11. Rollen-Tabellentest über alle neuen Routen: 401 ohne Sitzung, 403 bei Schreiben mit nur `.lesen` oder `.verwalten`, 403 bei fremder Origin, 413 über 64 KiB. `holder_name` mit mehr als 70 Zeichen oder Steuerzeichen, `signed_on` in der Zukunft und mehr als 20 `members` ergeben `400 invalid`.
12. Log-Test über Anlegen, Anzeigen, Zuordnen, Löschen, Erase, Export und Fristlauf: keine IBAN (auch nicht als Teil), keine `iban_last4`, Namen, Referenzen, Pseudonyme oder Subjects. `TestRecordsDocumented` deckt die neuen Einträge ab. `docs/datenschutz/beitraege.md` enthält „Prüfpunkt R5/R7“ mit den Fragen unten.

## Sicherheit & Datenschutz
- **Rechte** nur aus dem ID-Token, kein `guest_rights`. Mandate und volle IBAN gibt es nur mit `beitraege.einziehen`; mit `.lesen` sieht man nur die maskierte IBAN. Nur Kern-API über `sdk/`.
- **Schlüssel:** Er kommt nur aus `VOS_DATA_KEY_FILE`, nie aus dem Volume, und steht nie in Log, Fehlertext oder Antwort. Gegen einen übernommenen Server schützt das nicht (so in README und Verzeichnis).
- **Personenbezug:**
  - Kontoinhaber (oft Nicht-Mitglied, lit. f) und IBAN sind die einzigen Klarnamen im Modul (E2).
  - `iban_hmac` ist ein Pseudonym der IBAN mit der Frist des Mandats.
  - Für `audit` gilt: ohne IBAN und ohne Namen, 2 Jahre.
- **Logs:** nur Routenmuster, Status, Anzahlen und Fehlercodes. Request-Bodies werden nie geloggt.

## Prüfpunkt R5/R7 (Maintainer vor Merge, nicht blockierend für den Bau)
R5 (Gläubiger-ID/Referenz):
1. Reicht `<Präfix>-<laufende Nummer>` ohne Wiederverwendung als eindeutige Referenz je Gläubiger-ID?
2. Dürfen Mandate erfasst werden, bevor die Gläubiger-ID im Modul steht (sie kommt mit B2b)?
3. Welcher Hinweistext zur Beantragung bei der Bundesbank gehört in B2b?

R7 (DSGVO Bankdaten):
1. Ist lit. f für einen Kontoinhaber ohne Mitgliedschaft tragfähig? Wie wird Art. 14 erfüllt (Hinweis im Mandatsformular, B2b)?
2. Ist AES-256-GCM mit einem aus `core.key` abgeleiteten Schlüssel als TOM nach Art. 32 ausreichend?
3. Reichen 2 Jahre für `audit`? Darf `audit.sub` nach Löschung des Kontos bleiben?
4. Darf ein Mandat ohne Einzug bei Erase sofort gelöscht werden, obwohl das Papier-Mandat beim Verein liegt?
5. Ist der Export mit voller IBAN nur an den Kontoinhaber richtig abgegrenzt?
6. Ist `DELETE` bei Erfassungsfehlern ohne weitere Aufbewahrung vertretbar?

## Vorbild
- **OpenJVerein:** Mandat mit Referenz am Zahler, mehrere Mitglieder je Mandat.
- **Technisch:** B1b (`RetainUntil` an einer Stelle, Trigger, `PurgeCharges`, `retained`), `core/internal/oidc/keys.go` (HKDF aus der Standardbibliothek).

## Später
- B2b: Gläubiger-Felder, `amend`/SMNDA mit `old_iban_enc`, Widerruf, Verfall nach 36 Monaten (`EXPIRED`), Mandatsformular, `prenotices`, Kontoinhaber-Auskunft
- IBAN aus Nicht-EWR-Ländern mit BIC und `holder_address`
- B3a: Restore-Sperre (`restored_at`/`restore_ack`)
- B5: Oberfläche
- B6: Kassenprüfungsliste aus `audit`
