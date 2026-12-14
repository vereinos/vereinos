# Spenden S1c: Geldspenden aus CSV importieren (Altbestand)

## Ziel
Die Kassenwartin führt die Spenden 2026 bisher in einer Tabelle außerhalb von VereinOS. Damit sie im Januar 2027 die Sammelbestätigungen aus VereinOS erstellen kann, muss sie diesen Altbestand einlesen können, ohne jede Zahlung einzeln abzutippen. Mit S1c gibt es zwei Schritte über die API. Die Vorschau zeigt die Zuordnung zu Spendern und eine Fehlerliste mit Zeilennummern und speichert nichts. Die Übernahme speichert dann alles oder nichts, und dieselbe Datei lässt sich kein zweites Mal übernehmen. KI ist nicht beteiligt.

## Umfang
- **Manifest**: `version` 2026.11.3 (nach S1b 2026.11.2). Neue Rechte gibt es nicht; beide Routen brauchen `spenden.verwalten`.
- **Paket `internal/importcsv`** (neu, reine Funktionen, keine Datenbank):
  - **Lesen:** kopiert aus `core/internal/clubimport/csv.go` (nicht importierbar). Gelesen wird UTF-8 mit oder ohne BOM; ist die Datei kein gültiges UTF-8, wird sie als Windows-1252 gelesen. Das Trennzeichen `;`, `,` oder Tab wird automatisch erkannt. Leere Zeilen fallen weg. Die Zeilennummer bezieht sich auf die Datei, die Kopfzeile ist Zeile 1. Grenzen: höchstens 1 MiB, 5 000 Datenzeilen, 30 Spalten und 200 Zeichen je Zelle.
  - **Feste Spalten**, Kopfzeile ohne Unterscheidung von Groß- und Kleinschreibung, de oder en; eine Zuordnung von Spalten gibt es erst mit S4a:
    - `Mitgliedsnummer`/`member_number`
    - `Name`/`name`, `Straße`/`street`, `PLZ`/`postcode`, `Ort`/`city`, `Land`/`country`
    - `Datum`/`date` (Pflicht)
    - `Betrag`/`amount` (Pflicht)
    - `Zahlart`/`method` (Pflicht)
    - `Zweck`/`earmark`
    - `Gegenleistung`/`consideration`, `Pflichtzahlung`/`member_obligation`
    - Unbekannte Spalten und doppelte Spalten ergeben einen Dateifehler.
  - **Datum:** `TT.MM.JJJJ`, `T.M.JJJJ` oder `JJJJ-MM-TT`.
  - **Betrag:** z. B. `1.234,56`, `1234,56`, `1234.56` oder `50`, wahlweise mit `€`/`EUR`. Mehr als 2 Nachkommastellen ergeben `invalid_amount`. Ein mehrdeutiges `1.234` ergibt `ambiguous_amount`.
  - **Zahlart:** Überweisung/transfer, Lastschrift/debit, bar/cash, sonstige/other.
  - **Ja/Nein-Felder:** ja/nein/yes/no/x/leer, wobei leer „unbeantwortet“ heißt.
  - **Formelschutz:** Eine Textzelle, die nach Leerzeichen mit `= + - @`, Tab oder CR beginnt, ergibt `formula` (Muster `csvText` aus `imkerei`, hier als Ablehnung). Steuer- und Formatzeichen ergeben `invalid` wie in S1a.
- **Zuordnung je Zeile:**
  - Ist `Mitgliedsnummer` gesetzt, sucht das Modul das Mitglied über `coredir.Members` (S1b). Ergebnis: `DonorInput.Member` = Pseudonym. Mögliche Fehler: `unknown_member_number` oder `ambiguous_member_number`. Name und Anschrift in dieser Zeile werden ignoriert, und es gibt den Hinweis `name_ignored`.
  - Sonst ist `Name` Pflicht. `FindExternalDonors(name, plz)` liefert 0 Treffer (neuer Externer), 1 Treffer (`DonorInput.ID`) oder mehrere (Fehler `ambiguous_donor`, nichts wird geraten).
  - Ein neuer Externer ohne Straße, PLZ oder Ort wird angelegt und bekommt den Hinweis `no_address`. Eine unvollständige Anschrift ergibt `incomplete_address`.
  - Ein vorhandener Spender, der gesperrt ist, ergibt `donor_blocked`. Das liest eine eigene Abfrage in `internal/store/imports.go`, die auf `donors` nur liest.
  - Es gibt den Hinweis (keinen Fehler) `possible_duplicate`, wenn derselbe Spender schon eine nicht stornierte Zuwendung mit gleichem Tag und Betrag hat. Das gilt in der Datenbank und innerhalb der Datei.
  - Sonst prüft das Modul dieselben Regeln wie `POST /api/donations`: Betragsgrenzen, Datum nicht in der Zukunft und nicht älter als `DonationYears`, `earmark` ≤ 100 Zeichen. Bei Externen ergibt eine gesetzte `Pflichtzahlung` `member_obligation_external` (R11-e).
- **Fragen R11 beim Import:**
  - Eine Antwort je Zeile in den Spalten hat Vorrang.
  - Für alle unbeantworteten Zeilen gibt die Übernahme die Antworten einmal je Import an: `answers: {consideration: bool, member_obligation: bool}`. Das zweite Feld ist nur Pflicht, wenn Mitglieder-Zeilen offen sind.
  - Fehlt eine benötigte Antwort, kommt `400 question_unanswered`. Die Vorschau zählt die offenen Zeilen je Frage (`unanswered`).
  - Die Antwort `true` ist erlaubt (alle offenen Zeilen werden dann nicht bestätigungsfähig).
  - Die verbindlichen Fragetexte für S4a sind die aus R11-a/R11-c, je mit dem Zusatz „… für alle Zeilen ohne eigene Angabe“ (README).
- **Additive Änderung am S1b-Code**, verhaltensneutral; die S1b-Tests bleiben unverändert grün:
  1. `DonorInput.External` bekommt das Feld `Group string`. Zeilen eines Aufrufs mit gleichem, nicht leerem `Group` teilen sich einen neu angelegten Spender. S1c setzt `Group = NormalizeMatch(name, plz)`. Weicht die Anschrift innerhalb einer Gruppe ab, gibt es den Zeilenfehler `address_conflict`.
  2. `AddDonations` wird zerlegt in Transaktion plus `addDonationsTx(ctx, tx, …)`. Die neue Funktion `ImportDonations(ctx, Import, []NewDonation, sub)` schreibt die Import-Zeile und die Zuwendungen in **einer** Transaktion.
- **Migration `0003_imports.sql`** (STRICT, nur neue Tabelle), Tabelle `imports`:
  - Spalten `id` (UUIDv4), `file_sha256` (64 hex, UNIQUE), `row_count`, `created_by_sub?`, `created_at`.
  - Die Zuwendungen tragen `source = IMPORT` und `import_id`.
  - Der Hash geht über die Rohbytes der Datei; der Inhalt der Datei wird nirgends gespeichert.
- **API** (JSON, Origin-Prüfung, unbekannte Felder ergeben `400 invalid`; Body-Grenze für diese Routen 1,5 MiB statt 64 KiB):
  - `POST /api/imports/preview`
    - Body: `{file: base64}`.
    - Antwort 200:
      - Summen: `digest`, `rows`, `members`, `existing_externals`, `new_externals`, `unanswered{consideration, member_obligation}`.
      - `items` je Zeile `{line, donor_kind, donor_match (member|existing|new), donor_id?, received_on, amount_cents, method}`, ohne Namen und Anschriften.
      - `errors[{line, field, code}]` (höchstens 100, dazu `error_count`) und `warnings[{line, code}]`.
    - Ein Dateifehler ergibt `422 {code, line?}`.
  - `POST /api/imports`
    - Body: `{file, digest, answers?}`.
    - Das Modul berechnet alles neu.
    - Fehler:
      - `digest` ≠ Hash der Datei: `409 preview_stale`.
      - Mindestens ein Zeilenfehler: `422 import_invalid` mit derselben Fehlerliste; nichts wird gespeichert.
      - Gleiche Datei schon übernommen: `409 already_imported {import_id, created_at}`.
    - Erfolg: 201 `{import_id, donations, donors_created}`.
  - Weitere Fehler: Kern weg (nur wenn Mitgliedsnummern vorkommen) `503 core_unavailable`; Schlüssel `503 key_unavailable`/`409 key_changed` (nur wenn Externe vorkommen).
- **Prüfprotokoll**: `DONATIONS_IMPORTED` (object_id = Import-ID, ohne Detail). Dazu kommen die Einträge je Zeile aus `AddDonations`.
- **Fristen und Lauf**: Der tägliche Lauf löscht `imports`-Zeilen, auf die keine Zuwendung mehr verweist. Ins Log kommen nur Anzahlen.
- **Pflicht-Endpunkte und Verzeichnis**:
  - Der Konto-Export nennt die IDs und Tage der eigenen Importe; Erase leert dort `created_by_sub`.
  - `/vos/records` bekommt den Eintrag `imports` (Zweck Doppelimport verhindern, lit. f, Frist „solange Zuwendungen des Imports bestehen“).
  - README bekommt die Spalten, Formate, Fehlercodes und eine Beispieldatei `modules/spenden/testdata/import-beispiel.csv` (erfundene Daten). `docs/datenschutz/spenden.md` wird ergänzt.

## Nicht im Umfang
Oberfläche und i18n (S4a); frei wählbare Spaltenzuordnung, XLSX und ODS; Zusammenführen von Dubletten; Sach- und Aufwandsspenden; CAMT-Abgleich; Rückgängigmachen eines ganzen Imports (geht über Storno je Zuwendung); KI-Vorschläge.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Das Manifest hat Version 2026.11.3. Alle S1b-Tests laufen unverändert grün; das zeigt, dass `AddDonations` sich nach der Zerlegung gleich verhält.
2. Lesen, als Tabellentest: UTF-8 mit BOM, Windows-1252 (`Müller` in cp1252), `;`, `,` und Tab, CRLF, leere Zeilen, Zelle mit Zeilenumbruch (die Zeilennummer stimmt). Dateifehler, jeweils `422` mit Code: leere Datei, unbekannte Spalte, doppelte Spalte, fehlende Pflichtspalte, 5 001 Zeilen, mehr als 1 MiB.
3. Feldformate, als Tabellentest: Datum (3 Formate, `31.02.2026`, zweistelliges Jahr), Betrag (`1.234,56`, `1234.56`, `50 €`, `0`, `-5`, `1,234`, `1.234`, `12,345`), Zahlart de/en, Ja/Nein-Werte. Eine Formel-Zelle `=HYPERLINK(...)`, `+1`, `@x` oder ` =x` ergibt `formula`.
4. Zuordnung über fakecore:
   - Eine bekannte Mitgliedsnummer ergibt `member`, eine unbekannte `unknown_member_number` mit richtiger Zeile.
   - „Müller, Hans“ mit vorhandener PLZ ergibt `existing` mit `donor_id`, zwei Treffer ergeben `ambiguous_donor`, ein neuer Name ergibt `new`.
   - Drei Zeilen desselben neuen Externen ergeben nach der Übernahme genau einen Spender; eine abweichende Anschrift ergibt `address_conflict`.
5. Ist der Kern nicht erreichbar, ergibt eine Datei mit Mitgliedsnummer `503 core_unavailable`; eine Datei nur mit Externen geht durch. Ohne Schlüssel ergeben Externe `503`, ein anderer Schlüssel `409`.
6. Die Vorschau schreibt nichts: Datenbankdatei (Prüfsumme der Tabellen `donors`, `donations`, `imports`, `audit`) vor und nach dem Aufruf gleich. Antwort und Fehlerliste enthalten keine Namen, Anschriften oder Zweck-Texte aus der Datei; nur Codes, Zeilen und Felder.
7. Alles oder nichts: Ist die letzte von 50 Zeilen ungültig, kommt `422 import_invalid` und es gibt keine neue Zeile in `donors`, `donations`, `imports` und `audit`. Ein Fehler aus `AddDonations` mitten in der Transaktion (Test mit erzwungenem Fehler) hinterlässt ebenfalls keine `imports`-Zeile.
8. Idempotenz:
   - Eine zweite Übernahme derselben Datei ergibt `409 already_imported` mit der ersten `import_id`.
   - Laufen zwei Übernahmen parallel, ist genau eine erfolgreich.
   - Eine geänderte Datei mit altem `digest` ergibt `409 preview_stale`.
   - Wird eine schon erfasste Zuwendung (gleicher Spender, Tag, Betrag) erneut übernommen, erscheint in der Vorschau `possible_duplicate`.
9. R11, als Tabellentest: Zeilenantwort vor Importantwort. Fehlen benötigte `answers`, kommt `400 question_unanswered`. `member_obligation` ist nur bei offenen Mitglieder-Zeilen Pflicht. `Pflichtzahlung` bei Externen ergibt einen Zeilenfehler. `receiptable` und `notice` der gespeicherten Zuwendungen sind wie in R11-b/R11-d.
10. Gespeicherte Zuwendungen haben `source = IMPORT`, die `import_id` und `created_by_sub`. `DONATIONS_IMPORTED` steht im Prüfprotokoll. In der Datenbankdatei und unter `TMPDIR` steht weder der Dateiinhalt noch Name oder Straße eines Externen im Klartext.
11. Rollen-Tabellentest für beide Routen: 401 ohne Anmeldung, 403 mit nur `.lesen`, 2xx mit `.verwalten`. Ein fremdes `Origin` ergibt 403. 1,5 MiB + 1 Byte ergibt `413`.
12. Fristlauf und Verzeichnis:
    - Fristlauf mit fester Uhr: Eine `imports`-Zeile bleibt, solange eine Zuwendung auf sie verweist, und geht danach weg.
    - `conformtest.Run` mit `RequireRecordsV2` ist grün; `/vos/records` und `docs/datenschutz/spenden.md` nennen `imports`.
    - Ein Log-Test über Vorschau, Übernahme, Doppelimport und Fehlerfall findet keine Namen, Anschriften, Beträge, Mitgliedsnummern, Pseudonyme, Subjects und keinen Dateiinhalt.

## Sicherheit & Datenschutz
- **Rechte:** Beide Routen brauchen `spenden.verwalten`; die Rechte kommen nur aus dem ID-Token. Die Vorschau zeigt keine Namen von Mitgliedern oder Externen; die stehen ohnehin in der Datei der Kassenwartin.
- **Kein Speichern der Datei:** Die Datei wird nur im Arbeitsspeicher verarbeitet. Es gibt keine temporäre Datei, kein Multipart und kein `ParseMultipartForm`. Sie kommt nicht ins Prüfprotokoll und nicht ins Log. Gespeichert wird nur `file_sha256`; ein Hash über eine ganze Datei lässt sich nicht praktisch zurückrechnen.
- **Datensparsamkeit:** Von Mitgliedern bleibt nur das Pseudonym; die Mitgliedsnummer wird nicht gespeichert. Externe Anschriften werden sofort über `AddDonations` verschlüsselt. Spalten, die das Modul nicht kennt, lehnt es ab, statt sie still zu übernehmen. So kommen keine Steuer-ID, E-Mail-Adressen oder Geburtsdaten herein.
- **Fristen:** Zuwendungen und Spender wie in S1b. `imports` bleibt, solange Zuwendungen bestehen. Das Prüfprotokoll bleibt 2 Jahre.
- **Modulgrenzen:** nur Kern-API (Register über `coredir`). CSV-Lesen und Formelschutz werden kopiert, nicht aus `core/internal` oder `modules/imkerei` importiert. An S1b-Tabellen ändert sich nichts.
- **Robustheit:** Grenzen für Größe, Zeilen, Spalten und Zellen werden vor jeder Zuordnung geprüft. Der Register-Abruf erfolgt einmal je Aufruf (Cache aus S1b), nicht je Zeile.

## Bedienung
Entfällt, nur Backend. S4a baut darauf einen Assistenten (Datei wählen → Vorschau → Fragen → Übernehmen, mit „Später“/„Jetzt nicht“). Die Texte der Fehler- und Hinweiscodes stehen im README als Quelle für die i18n.

## Vorbild
- `core/internal/clubimport`: übernommen werden Vorschau und Import als zwei Aufrufe mit `digest`, Zeilenfehler nur als Code und Zeile, das Erkennen von Kodierung und Trennzeichen sowie die Grenzen 5 000 Zeilen und 100 Fehler.
- `imkerei` `csvText`: Formelzeichen.
- OpenJVerein: Spendenimport mit Zuordnung über die Mitgliedsnummer.

## Später
- Spaltenzuordnung und XLSX/ODS wie `clubimport` (mit S4a).
- CAMT-Abgleich aus dem Kontoauszug.
- Dubletten zusammenführen.
- Ganzen Import stornieren.
- Import von Sachspenden.
