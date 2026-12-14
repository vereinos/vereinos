# Beiträge B2b: Gläubiger-Daten, Mandat ändern/widerrufen/verfallen, Mandatsformular mit Fälligkeitsplan, Kontoinhaber-Auskunft (Backend)

## Ziel
Nach B2a kann die Kassenwartin Mandate erfassen, aber der Verein hat noch keine Gläubiger-Daten im Modul. Mandate lassen sich weder ändern noch widerrufen, sie verfallen nicht, und es gibt kein unterschreibbares Formular. Danach pflegt sie Gläubiger-ID und Vereinskonto. Sie ändert, widerruft und druckt Mandate mit Fälligkeitsplan; die Plan-Zeilen werden in `prenotices` belegt. Einem Kontoinhaber ohne Mitgliedschaft gibt sie Auskunft. Ein Mandat ohne Einzug verfällt nach 36 Monaten von selbst (Konzept Abschnitte 4, 5.1, 5.3, 5.10, 8).

## Umfang
- **Migration `0004_creditor_amend.sql`** (Modul, `STRICT`, keine Kern-Migration):
  - `settings` + `creditor_name` (1–70), `creditor_address` (1–140, höchstens 3 Zeilen; nötig fürs Formular, Annahme), `creditor_id`, `creditor_iban_enc`/`_head`/`_last4`, `creditor_changed_at`, `creditor_changed_by_sub`.
  - `mandates` + `amend_smnda` (0/1), `amend_old_creditor_id`, `old_iban_enc` und `iban_changed_on`. Statt `amend JSON` gibt es Spalten mit CHECK: SMNDA und Gläubigerwechsel können zusammen anstehen, und eine IBAN darf nie in `amend` stehen.
  - `prenotices(id, mandate_id → mandates ON DELETE CASCADE, created_at, created_by_sub, amount_cents > 0, due_on, source CHECK IN ('FORM','LIST','MAIL'))`.
- **Regeln an je einer Stelle:**
  - `store.ValidCreditorID`: ISO 7064 Mod 97-10 über die nationale Kennung, Ländercode und `00`, ohne die Geschäftsbereichskennung (Stellen 5–7). Für DE gelten 18 Stellen, sonst 8–35. Großbuchstaben, ohne Leerzeichen.
  - `MandateExpiryMonths = 36` mit `store.MandateExpiresOn(signedOn, lastCollected)`: Stichtag ist der spätere der beiden Tage plus 36 Monate. Monatsende wie bei `MandateRetainUntil` (R1).
  - `PrenoticePlanDraft = true`: Solange R2 offen ist, druckt das Formular „Entwurf“ über den Plan.
- **API** (Prüfreihenfolge, Origin, 64 KiB und JSON wie B1a; Schreiben in einer Transaktion; ohne Schlüssel `503 key_unavailable`, falscher Schlüssel `409 key_changed`):
  - `GET /api/settings` liefert zusätzlich `creditor` mit Name, Anschrift, ID, IBAN maskiert und `changed_at`, oder `null`.
  - `PUT /api/settings/creditor {name, address, creditor_id, iban}` (`beitraege.einrichten`):
    - IBAN wie `ValidIBAN` (nur EWR), AAD `settings.creditor_iban`.
    - Schreibt `CREDITOR_CHANGED` mit `CREATED` bzw. `CHANGED`.
    - Ändert sich `creditor_id`, bekommt jedes aktive Mandat `amend_old_creditor_id = alte ID`, falls dort noch nichts steht; Detail `CREDITOR`.
  - `PATCH /api/mandates/{id} {holder_name?, iban?}` (`beitraege.einziehen`), nur an aktiven Mandaten, sonst `409 mandate_ended`:
    - Ein neuer Name schreibt `MANDATE_CHANGED NAME`.
    - Eine neue IBAN geht durch die Dublettenprüfung. Danach `amend_smnda = 1`, `iban_changed_on = heute` und `MANDATE_CHANGED IBAN`. `old_iban_enc` (AAD Mandats-ID‖`amended`) wird nur gesetzt, wenn es leer ist; es hält also die zuletzt eingezogene IBAN. Erst B3a leert die `amend_*`-Felder nach `BOOKED`.
  - `POST /api/mandates/{id}/revoke {on}` (`beitraege.einziehen`) mit `on` zwischen `signed_on` und heute:
    - setzt `REVOKED`, `ended_on = on` und `retain_until` per `MandateRetainUntil`, schreibt `MANDATE_CHANGED REVOKED`.
    - Die `payers` behalten `mandate_id` (B3a überspringt sie mit Grund). Gleicher Weg für „Sperren“ nach Ablauf 10.
  - `POST /api/mandates/{id}/form {lang}` (`beitraege.einziehen`) liefert `text/html` (`html/template`, Muster Imkerei-Druck, CSP `default-src 'none'`, `no-store`, `nosniff`). Ohne Gläubiger-ID gibt es `409 creditor_missing`.
    - Inhalt: Gläubiger mit Name, Anschrift und ID, Referenz, „wiederkehrende Zahlung“, Ermächtigungstext mit Erstattung binnen 8 Wochen, Kontoinhaber und volle IBAN. Dazu die Mitglieder, für die gezahlt wird (Namen aus dem Register-Cache), und leere Felder für Anschrift, Ort, Datum und Unterschrift.
    - Fälligkeitsplan: offene Sollposten der Zahler ab heute, plus die Vorschau der Sollstellung für das laufende und das nächste Kalenderjahr, je Fälligkeitstag summiert.
    - Datenschutzhinweis: für Kontoinhaber ohne Mitgliedschaft (`holder_member` NULL) zusätzlich der Art.-14-Hinweis mit Quelle, Zweck, lit. f und Frist.
    - Im selben Schritt entstehen je Plan-Zeile ein `prenotices`-Eintrag (`FORM`) und `IBAN_SHOWN` mit Detail `FORM`.
    - PDF erzeugt der Browser über „Drucken“; das Modul bekommt keine Abhängigkeit.
  - `GET /api/mandates/{id}/prenotices` (`beitraege.lesen`).
  - `POST /api/mandates/{id}/holder-report {lang}` (`beitraege.einziehen`) liefert die Druckseite der Kontoinhaber-Auskunft:
    - Name, volle IBAN, alte IBAN falls vorhanden, Referenz, Status, Daten, letzter Einzug, Vorabankündigungen und Anzahl der Zahler (ohne ihre Namen).
    - Schreibt `IBAN_SHOWN HOLDER_REPORT`.
  - `GET /api/mandates…` liefert zusätzlich `amend_pending`, `iban_changed_on` und `expires_on`.
- **Verfall:** `Store.ExpireMandates(ctx)` läuft in der täglichen Schleife vor `PurgeMandates` und loggt nur Anzahlen. Ein aktives Mandat mit `MandateExpiresOn < heute` bekommt `EXPIRED`, `ended_on = Stichtag + 1 Tag` und `retain_until`, dazu Audit `MANDATE_CHANGED EXPIRED` mit `sub` NULL.
- **Kleinkram B2a:**
  - `iban_exists` zählt nur aktive Mandate; nach Widerruf oder Verfall geht dieselbe IBAN ohne `allow_duplicate`.
  - Der Member-Export nach Erase zeigt die Mandate aus `mandate_holds` (Referenz, `••••1234`, `held: true`).
- **Erase/Export/Records:**
  - Erase und Export für ein Konto berücksichtigen `creditor_changed_by_sub` und `prenotices.created_by_sub`.
  - Der Export des Kontoinhabers enthält seine `prenotices`.
  - Neue Einträge in `/vos/records`: `prenotices`, `creditor_by`. Bei `mandates` kommen alte IBAN und Änderungsdatum dazu.
- **Doku:**
  - In `docs/datenschutz/beitraege.md` werden die Records ergänzt, dazu die Frist für Verfall in Worten mit Beispiel und der Abschnitt „Prüfpunkt R1/R2/R3“ (unten).
  - Ins README kommen die Routen und der Bundesbank-Hinweis zur Gläubiger-ID (R5). Den Text übernimmt B4b-ii in den Assistenten.
  - Die Manifest-Version wird auf die nächste freie gesetzt. Rechte und Berechtigungen bleiben unverändert.

## Nicht im Umfang
- Oberfläche: nichts unter `web/`. Gläubiger-Daten pflegt B4b-ii, Mandate B5.
- Benachrichtigung des Vorstands bei Gläubiger-Änderung: Sie braucht `core.notifications.send` mit neuer Client-Registrierung.
- Frische Bestätigung (Re-Auth): Dafür fehlt ein Kern-Mechanismus.
- Referenzwechsel (`REF`), BIC/Anschrift für Nicht-EWR, Einzug und Leeren der `amend_*` (B3a), Vorabankündigungsliste und Prüfung im Lauf (B3b), Online-Mandat.
- Kern-Änderungen. Der Kleinkram-Job im Kern läuft parallel; wir berühren ihn nicht.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Migration 0004 läuft auf einer B2a-Datenbank mit Mandaten und auf einer leeren Datenbank; ein zweiter Start ändert nichts. Neue Tabelle `STRICT`, kein neues Modul in `go.mod`, `TestImports` unverändert.
2. Tabellentest `ValidCreditorID`:
   - `DE98ZZZ09999999999` ist gültig, auch klein geschrieben.
   - Dieselbe ID mit anderer Geschäftsbereichskennung (`DE98ABC09999999999`) ist gültig.
   - Falsche Prüfziffer, falsche Länge und Sonderzeichen ergeben `400 invalid`.
3. `PUT /api/settings/creditor`:
   - Speichert; `GET /api/settings` zeigt nur `DE89 •••• 1234`.
   - In der Datenbankdatei steht die Gläubiger-IBAN nicht im Klartext.
   - Erst- und Änderungsschreiben ergeben je eine `CREDITOR_CHANGED`-Zeile.
   - Ein ID-Wechsel setzt `amend_old_creditor_id` an allen aktiven Mandaten; ein zweiter Wechsel behält die erste alte ID; beendete Mandate bleiben unverändert.
4. `PATCH`:
   - Ein neuer Name ändert keine `amend_*`-Felder.
   - Eine neue IBAN setzt `amend_smnda`, `iban_changed_on` und `old_iban_enc`; eine zweite Änderung lässt `old_iban_enc` auf der ersten.
   - `old_iban_enc` öffnet sich nur mit AAD `id‖amended`.
   - Eine Dublette ergibt `409 iban_exists`, ein beendetes Mandat `409 mandate_ended`.
5. Widerruf:
   - `on` vor `signed_on` oder in der Zukunft ergibt `400 invalid`.
   - Danach `REVOKED`, `ended_on` und `retain_until` laut `MandateRetainUntil`; `payers.mandate_id` bleibt; `PUT …/payers` ergibt `409 mandate_ended`.
6. Tabellentest `MandateExpiresOn`:
   - signiert 2027-03-15 ohne Einzug → 2030-03-15
   - Einzug 2028-08-31 → 2031-08-31
   - signiert 2028-02-29 → 2031-02-28
   - `ExpireMandates` mit gestellter Uhr: am Stichtag `ACTIVE`, am Tag danach `EXPIRED` mit Audit; ein zweiter Lauf ändert nichts.
   - Grep-Test: `36` steht nur an `MandateExpiryMonths`.
7. Formular (Golden-File de und en):
   - Pflichtangaben, Plan mit „Entwurf“; Art.-14-Hinweis nur bei `holder_member` NULL.
   - Header: CSP, `no-store`, `nosniff`.
   - Ohne Gläubiger-ID `409 creditor_missing` ohne geschriebene Zeile.
   - Je Fälligkeitstag genau eine `prenotices`-Zeile (`FORM`) mit dem gedruckten Betrag und eine `IBAN_SHOWN FORM`.
   - Scheitert das Audit (Fehler-Hook), gibt es weder HTML noch `prenotices`.
8. Fälligkeitsplan:
   - Zwei Kinder an einem Elternmandat mit einem Jahres- und einem Quartalsbeitrag ergeben summierte Beträge je Tag.
   - Vergangene Fälligkeiten fehlen.
   - Schon angelegte Sollposten werden nicht doppelt gezählt.
   - Mitglieder anderer Mandate erscheinen nicht.
9. Kontoinhaber-Auskunft:
   - enthält volle und alte IBAN, Referenz, Status und `prenotices`, aber keine Namen oder Pseudonyme der Zahler;
   - schreibt `IBAN_SHOWN HOLDER_REPORT`.
   - Bei falschem Schlüssel `409 key_changed`, ohne Ausgabe.
10. Kleinkram:
    - Nach Widerruf geht dieselbe IBAN ohne `allow_duplicate`.
    - Der Member-Export eines per Erase gesperrten Kontoinhabers listet das `REVOKED`-Mandat aus `mandate_holds` mit Referenz und `••••1234`.
    - Konto-Erase leert `creditor_changed_by_sub` und `prenotices.created_by_sub`; der Konto-Export nennt sie.
11. Rollen-Tabellentest über alle neuen Routen:
    - 401 ohne Sitzung.
    - 403 bei `PUT …/creditor` ohne `.einrichten` und bei den übrigen Schreib- und Druckrouten ohne `.einziehen`.
    - 403 bei fremder Origin, 413 über 64 KiB.
    - `503 key_unavailable` ohne Schlüssel.
    - `conformtest.Run` ist grün.
12. Log-Test über alle neuen Routen, Verfall und Erase: keine IBAN (auch nicht in Teilen), keine Gläubiger-ID, keine Namen, Referenzen, Pseudonyme, Beträge oder Subjects. `TestRecordsDocumented` deckt `prenotices` und `creditor_by` ab. `docs/datenschutz/beitraege.md` enthält „Prüfpunkt R1/R2/R3“ mit den Fragen unten.

## Sicherheit & Datenschutz
- **Rechte:** Gläubiger-Daten nur mit `beitraege.einrichten`; Ändern, Widerruf, Formular und Auskunft nur mit `beitraege.einziehen`. Volle IBAN gibt es nur in den Druckseiten, jedes Mal mit Audit. Kein `guest_rights`, nur die Kern-API über `sdk/`.
- **Gläubiger-Konto und alte IBAN** sind verschlüsselt wie in B2a, mit eigener AAD.
- **`prenotices`** (Betrag, Fälligkeit, Mandat): lit. b, c. Sie haben die Frist des Mandats und werden per CASCADE mit ihm gelöscht.
- **Die alte IBAN** bleibt bis zum ersten `BOOKED`-Lauf mit Meldung (B3a), spätestens mit dem Mandat.
- **Druckseiten** enthalten Namen nur aus dem Arbeitsspeicher-Cache; nichts davon wird gespeichert. Es gibt kein Skript, Formular-Eingaben werden escaped (`html/template`).
- **Logs:** nur Routenmuster, Status, Anzahlen und Fehlercodes.

## Vorbild
- **OpenJVerein:** Mandat mit Änderungshistorie und SMNDA, Gläubiger-ID-Prüfung, Formular-Druck.
- **Technisch:** Imkerei-Druckseiten (`yearreport.go`, Header, Texte je Sprache in Go), B2a (`MandateRetainUntil`, Audit im selben Schritt wie die IBAN).

## Prüfpunkt R1/R2/R3 (Maintainer vor Merge, nicht blockierend für den Bau)
R1: Gilt der Verfall nach 36 Monaten ab dem letzten Einzug bzw. ab der Unterschrift, und endet das Mandat am Tag nach dem Stichtag? Ist das aktuelle EPC-Rulebook so?
R2:
1. Reicht der Fälligkeitsplan im Mandatsformular als Vorabankündigung?
2. Darf er Beiträge des Folgejahres enthalten, die noch nicht angelegt sind?
3. Wann entfällt „Entwurf“ (`PrenoticePlanDraft`)?
R3:
1. Ist der Mustertext (Ermächtigung, 8-Wochen-Hinweis) vollständig?
2. Ist die Gläubiger-Anschrift Pflicht?
3. Darf die Anschrift des Kontoinhabers handschriftlich bleiben, ohne gespeichert zu werden?
4. Reicht beim Mandat eines Dritten die Nennung der Mitglieder?
5. Ist der Art.-14-Text ausreichend?
6. Darf die volle IBAN vorgedruckt werden?
R4 (SMNDA, Teil B2b): Soll die alte IBAN auch bei gleicher Bank aufbewahrt werden?

## Später
- Benachrichtigung des Vorstands und frische Bestätigung bei Gläubiger-Änderung (Kern-Mechanismus, `core.notifications.send`)
- `REF` bei Präfixwechsel; Nicht-EWR mit BIC und Anschrift
- Audit-Trigger schon vor `store.Open` (Kleinkram B2a)
- B3a: `amend_*` leeren nach `BOOKED`; Verfall auch im Lauf prüfen
- B3b: Liste `LIST`
- B4b-ii: Gläubiger im Assistenten
- B5: Oberfläche für Mandate
