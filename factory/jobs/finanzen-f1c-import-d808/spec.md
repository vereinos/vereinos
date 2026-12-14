# Finanzen F1c: Altbestand aus CSV (Excel) importieren – Backend

## Ziel
Viele Vereine führen ihr Kassenbuch bisher in Excel. Damit sie 2026 (später 2027) in VereinOS abschließen und prüfen können, ohne jede Zeile abzutippen, liest F1c ein als CSV gespeichertes Excel-Kassenbuch in ein offenes Geschäftsjahr ein. Das geht in zwei API-Schritten wie bei `spenden` S1c:
- **Vorschau:** speichert nichts und zeigt Zuordnung, Fehlerliste und Endbestand je Konto.
- **Übernahme:** bucht genau das Gezeigte, alles oder nichts, und nur, wenn der Endbestand je Konto auf den Cent stimmt.

Kein festes Layout: Alles läuft über die mitgeschickte Zuordnung.

## Umfang
- **Manifest und Migration:** Manifest 2026.11.76 (vorläufig), Migration `0031_imports.sql` (vorläufig, Tests finden sie über das Namensmuster). Kein neues Recht.
- **`internal/importcsv`** (neu, reine Funktionen):
  - Lesen kopiert aus `modules/spenden/internal/importcsv`: UTF-8 mit/ohne BOM, sonst Windows-1252; Trenner `;`/`,`/Tab erkannt; CRLF/LF.
  - Grenzen: 1 MiB, 5 000 Datenzeilen, 30 Spalten, 200 Zeichen je Zelle.
  - Zeilennummer = Zeile der Datei. Zeilen, deren zugeordnete Zellen alle leer sind, fallen still weg. Nicht zugeordnete Spalten (z. B. „Bestand“) werden nicht gelesen.
- **Zuordnung `mapping`** (JSON, unbekannte Felder ergeben `400 invalid`):
  - `header_line`, Standard 1; ein Titel darüber wird ignoriert.
  - `columns` über den Kopftext (getrimmt, ohne Groß-/Kleinschreibung):
    - Pflicht: `date`, `text` und entweder `amount` (mit Vorzeichen) oder `income` + `expense`.
    - Optional: `account`, `category`, `doc_no`.
  - `decimal`: `,` oder `.`. Das andere Zeichen gilt nur als Tausendertrenner in Dreiergruppen.
  - Konto: ohne Kontospalte ein festes `account_id`, sonst `accounts` {Text → Konto-ID}.
  - Ziele:
    - `categories` {alte Kategorie → Ziel};
    - `patterns`: ≤ 100 Einträge `{contains ≤ 60 Zeichen, target}`, Teilstring im Text ohne Groß-/Kleinschreibung, kein Regex, der erste Treffer gilt;
    - `lines`: Sammelzuordnung `[{lines:[…], target}]`.
  - Vorrang: `lines` vor `patterns` vor `categories`.
  - Ein Ziel ist `{category_id, area?, cost_center_id?}` (Bereich sonst `default_area` der Kategorie), `{transfer:{counter_account_id?}}` oder `{skip:true}`.
  - Eine Zeile ohne Ziel ergibt `unmapped`. Nichts wird geraten.
- **Zeilen:**
  - Datum: `TT.MM.JJJJ`, `T.M.JJJJ`, ISO; `TT.MM.JJ` nur, wenn `20JJ` das Importjahr ist.
  - Betrag: Bei `income`/`expense` ist genau eine Zelle gefüllt und > 0.
  - Zeile ohne Betrag (Anfangsbestand, Überschrift): wird übersprungen, `skipped` mit Grund `no_amount`.
  - Zeile mit Betrag, aber ohne Datum (Summenzeile): Fehler, auszulassen nur per `skip`.
  - Text der Buchung = Text plus ` (Beleg alt <Nr>)`, höchstens 140 Zeichen.
  - Die neue Belegnummer vergibt das Modul. Gebucht wird sortiert nach (Datum, Zeile), damit die Nummern der Datumsfolge folgen.
- **Umbuchungen (Empfehlung: erkennen statt zwei Buchungen mit eigener Kategorie):** Ein-/Ausgabe-Kategorien würden Einnahmen und Ausgaben je Bereich aufblähen und damit falsche Zahlen in Übersicht und Ampeln liefern.
  - Zeilen mit Ziel `transfer` werden in Dateireihenfolge gepaart: gleicher Tag, gleicher Betrag, Ausgabe auf Konto A, Einnahme auf Konto B ≠ A. Ein Paar wird eine `TRANSFER`-Buchung wie von Hand; die Kassenprüfung sieht normale Umbuchungen mit Gegenkonto.
  - Eine ungepaarte Zeile braucht `counter_account_id`, sonst `transfer_unpaired`. Das ist für „je Konto eine Datei“ gedacht: Die Gegenseite in der zweiten Datei bekommt `skip`, und die Endbestand-Prüfung bestätigt das.
- **`internal/store/imports.go`:** eine Funktion für beide Schritte, in **einer** Immediate-Transaktion mit Zeitlimit 20 s (sonst Rollback und `503 import_timeout`).
  - Zuerst werden alle Zeilenfehler gesammelt. Nur ohne Fehler läuft `s.book(ctx, tx, …, Source{Kind: IMPORT, ImportID})`, also dieselben Prüfungen wie von Hand: offenes Jahr, aktives Konto, Kategorie und Richtung, kein Tag in der Zukunft, gezählter Tag der offenen Ladenkasse, Barkasse nie unter 0, Restore-Sperre, Hash-Kette, `late = false`. Der erste Fehler von `book` kommt mit seiner Zeile zurück.
  - Danach der Bestand je Konto aus der Datenbank: Anfangsbestand plus alle Buchungen des Jahres. Die Vorschau rollt immer zurück.
- **Vier-Augen:** Ein Import erzeugt nur Ein-/Ausgaben und Umbuchungen; die stehen auch von Hand nicht unter Vier-Augen. Er setzt keinen Anfangsbestand (fehlt einer, gibt es `opening_missing`; gesetzt wird er über den bestehenden Weg, ggf. mit Freigabe), legt keine Konten oder Kategorien an, storniert und zählt nicht. Er umgeht also keine Regel.
- **Endbestand (Empfehlung: verweigern, nicht bestätigen lassen):**
  - `end_balances` {Konto-ID → Cent} ist für jedes beteiligte Konto Pflicht.
  - Die Vorschau zeigt je Konto `opening_cents`, `existing_count`/`existing_cents`, `import_in_cents`/`import_out_cents`, `balance_after_cents`, `stated_cents` und `difference_cents`.
  - Die Übernahme lehnt jede Abweichung mit `422 end_balance_mismatch` ab.
  - Begründung R16: Das Excel bleibt Grundaufzeichnung, eine Abschrift, die nicht aufgeht, ist keine. So fallen auch Doppelbuchungen (Eingangskorb, dieselben Daten in einer zweiten Datei) und eine als Einnahme gelesene Anfangsbestandszeile auf.
- **Migration** (STRICT), Tabelle `imports`:
  - Spalten `id`, `year`, `file_sha256`, `row_count`, `entry_count`, `skipped_count`, `created_by_sub?`, `created_at`, `retain_until` (31.12. Jahr + 10).
  - `UNIQUE(year, file_sha256)`. Ein Trigger verbietet Änderungen.
  - Der tägliche Lauf löscht eine Zeile erst nach der Frist und nur ohne verweisende Buchung.
  - Die Datei selbst wird **nicht** gespeichert: nur im Speicher, kein Multipart, keine Temp-Datei.
- **Prüfprotokoll:** je Buchung `ENTRY_BOOKED`/`IMPORT` wie bisher, dazu **ein** `IMPORT_DONE` (Objekt Import-ID, Detail `IMPORT`). Die Anzahl steht in `imports`. Die Prüfseite zeigt weiter `imports` je Konto. Wer importiert hat, ist über `entries.created_by_sub` `auditor_is_bookkeeper`.
- **API** (JSON, Origin-Prüfung, Body-Grenze 1,5 MiB nur für die zwei POST-Routen, `allRights` `finanzen.lesen` + `finanzen.buchen`, Teilkasse `403`, `Cache-Control: no-store`):
  - `POST /api/years/{year}/imports/preview` mit `{file: base64, mapping, end_balances?}` → 200 mit:
    - `digest` (SHA-256 über Datei, kanonisches JSON von `mapping`, Jahr und `end_balances`), `file_sha256`, `columns`;
    - `values` {`accounts`, `categories`: [{value, count}]};
    - `items` [{line, booked_on, kind, account_id, counter_account_id?, pair_line?, amount_cents, text, category_id?, area?, cost_center_id?, rule}];
    - `skipped` [{line, reason}];
    - `errors` [{line, field, code}] ≤ 200 und `error_count` (Kontofehler mit `line: 0` und `account_id`);
    - `accounts`, `already_imported` (|null), `ready`, `notice: "r16"`.
    - Dateifehler: `422 {code, line?}`.
  - `POST /api/years/{year}/imports` mit `{file, mapping, end_balances, digest}`: Das Modul rechnet neu.
    - Fehler: `409 preview_stale`, `422 import_invalid` (mit Liste), `422 end_balance_mismatch` (mit `accounts`), `409 already_imported {import_id, created_at}`, `409 year_not_open`/`year_closed`/`restore_unconfirmed`.
    - Erfolg: 201 `{import_id, entries, transfers, skipped}`.
  - `GET /api/years/{year}/imports` (`finanzen.lesen`): Liste ohne `sub`.
- **Codes:**
  - Zeile: `date_missing`, `invalid_date`, `wrong_year`, `future_date`, `invalid_amount`, `both_amounts`, `negative_amount`, `amount_too_large`, `text_missing`, `text_too_long`, `invalid_text`, `formula`, `unknown_account`, `account_inactive`, `unmapped`, `unknown_category`, `category_inactive`, `category_direction`, `transfer_unpaired`, `transfer_same_account`, `day_counted`, `cash_negative`.
  - Konto: `opening_missing`, `end_balance_missing`.
  - Datei: `file_empty`, `file_too_large`, `too_many_rows`, `too_many_columns`, `cell_too_long`, `bad_quotes`, `header_missing`, `column_missing`, `column_duplicate`.
- **Testdaten:** `JOB/muster/*.csv` kommen nach `modules/finanzen/internal/importcsv/testdata/`.
  - `kassenbuch-2025.csv`: cp1252, `;`, Titel in Zeile 1, Kopf in Zeile 2; 53 Buchungszeilen mit 3 Umbuchungspaaren, das ergibt 47 Ein-/Ausgaben + 3 Umbuchungen = 53 Einträge.
  - Anfangsbestand Kasse 312,40 und Bank 4.870,15; Endbestand Kasse 585,96 und Bank 9.673,05.
  - Die Summenzeile (72) braucht `skip`. Zeile 27 „Rücklastschrift“ (Ausgabe in „Mitgliedsbeiträge“) ergibt `category_direction`, bis eine Sammelzuordnung sie auf eine Ausgaben-Kategorie legt.
  - `kassenbuch-2025-utf8.csv`: dieselben Daten mit `,`, `amount` mit Vorzeichen, `decimal: "."` und Kopf in Zeile 1.
- **Doku:**
  - `docs/finanzen-verfahren.md`: neuer Abschnitt „Import Altbestand“ mit Regeln, Endbestand, Umbuchungen, Korrektur per Storno und R16.
  - README: API, Zuordnung, Codes als i18n-Quelle, „Excel: Speichern unter → CSV (Trennzeichen-getrennt); Excel speichert nur das aktive Blatt“.
  - `docs/datenschutz/finanzen.md`, `/vos/records`, Änderungsverzeichnis.

## Nicht im Umfang
- **Oberfläche:** Oberfläche und i18n-Texte kommen mit F2b-ii.
- **Echtes `.xlsx`/`.ods`:** ZIP und XML vergrößern die Angriffsfläche (ZIP-Bomben, gemeinsame Strings), bringen Formeln und Datums-Seriennummern mit und brauchen eine Abhängigkeit oder viel eigenen Code. „Als CSV speichern“ deckt den Bedarf ab.
- **Stammdaten aus der Datei:** keine Anfangsbestände, Konten oder Kategorien.
- **Zuordnungsvorlagen:** werden nicht gespeichert.
- **Druck und Prüfbericht:** bleiben unverändert.
- **Import zurücknehmen:** Ein Import ist unveränderlich. Korrigiert wird per Storno je Buchung über den bestehenden Weg, unter Vier-Augen je mit Freigabe.

## Akzeptanzkriterien
1. **Prüfung und Stand:** `./scripts/check` ist grün; Version 2026.11.76; die Migration `00xx_imports.sql` wird über das Namensmuster gefunden; alle bestehenden Tests laufen unverändert.
2. **Lesen** (Tabellentest):
   - Beide Musterdateien ergeben mit ihrer Zuordnung dieselben `items`, Wort für Wort samt `ä ö ü ß –`.
   - BOM, Trenner und eine Zelle mit Zeilenumbruch werden richtig gelesen (Zeilennummer stimmt).
   - Dateifehler `422` mit Code: leere Datei, 1 MiB + 1, 5 001 Zeilen, 31 Spalten, Zelle mit 201 Zeichen, unbekannte oder doppelte Spalte.
3. **Formate** (Tabellentest):
   - Datum: 4 Formate, `31.02.2025`, `01.01.24` im Jahr 2025.
   - Betrag je `decimal`: `1.234,56`, `1234,56`, `-12,50`, `12,5o`, `1.23,4`, `0`, über `MaxEntryCents`.
   - `= + - @` am Feldanfang (auch nach Leerzeichen) in Text, Konto, Kategorie oder Beleg alt ergibt `formula`; Steuer- und Formatzeichen ergeben `invalid_text`; 141 Zeichen samt Belegzusatz ergeben `text_too_long`.
4. **Fehlerdatei:** Die Vorschau von `kassenbuch-fehler.csv` liefert genau:
   - Fehler: Zeile 3 `date_missing`, 4 `wrong_year`, 5 `invalid_amount`, 6 `both_amounts`, 7 `unknown_account`, 8 `formula`, 9 `unmapped`, 10 `date_missing`;
   - Zeilen 2 und 11 als `items` (kein stilles Ende nach der Summe);
   - `ready: false`.
5. **Zuordnung:**
   - Der Vorrang `lines` > `patterns` (erster Treffer) > `categories` ist in `rule` sichtbar; `area` überschreibt `default_area`.
   - Übersprungene Zeilen stehen in `skipped`.
   - Zeile 27 der Musterdatei ergibt `category_direction`; mit Sammelzuordnung ist sie bereit.
6. **Umbuchungen:**
   - Die Musterdatei ergibt 3 Paare.
   - Eine einzelne Umbuchungszeile ergibt `transfer_unpaired`, mit `counter_account_id` eine `TRANSFER`-Buchung.
   - „Je Konto eine Datei“ (Kasse mit Gegenkonto Bank, dann Bank mit `skip` der Gegenseiten) gelingt mit den Endbeständen von oben.
7. **Golden** (2025 offen, Anfangsbestände gesetzt, Endbestände 585,96 / 9.673,05):
   - Antwort 201 mit 53 Einträgen, alle `source = IMPORT` mit derselben `import_id` und `late = false`; Belegnummern lückenlos in Datumsfolge; Text endet auf `(Beleg alt 2025-0nn)`.
   - Kette intakt, ein `IMPORT_DONE`, 53 × `ENTRY_BOOKED`/`IMPORT`.
   - Danach: dieselbe Datei ergibt `409 already_imported`; die UTF-8-Datei ergibt `422 end_balance_mismatch`; nichts kommt hinzu.
8. **Endbestand:**
   - 1 Cent Abweichung: Die Vorschau zeigt `difference_cents: 1` und `ready: false`, die Übernahme `422 end_balance_mismatch`, und es wird nichts geschrieben.
   - Fehlender Anfangsbestand ergibt `opening_missing`, fehlender Endbestand `end_balance_missing`.
9. **Sperren wie von Hand:**
   - Abschluss: geschlossenes Jahr `409`, offener Restore `409 restore_unconfirmed`.
   - Konto und Kasse: deaktiviertes Konto `account_inactive`, Tag vor einer Zählung der offenen Ladenkasse `day_counted`.
   - Musterdatei mit Wechselgeld 150,00 statt 600,00: `cash_negative` an der Zeile vom 13.06.
   - Mit Vier-Augen gelingt der Import ohne Freigabe; Anfangsbestände, Konten und Kategorien bleiben unverändert.
10. **Transaktion:**
    - Die Vorschau schreibt nichts (Prüfsumme aller Tabellen davor und danach gleich).
    - Andere Datei, Zuordnung, Endbestände oder anderes Jahr ergeben `409 preview_stale`.
    - Ein erzwungener Fehler bei der letzten Buchung hinterlässt keine Buchung, keine `imports`-Zeile und keinen Protokolleintrag; dasselbe gilt bei Zeitüberschreitung.
    - Zwei parallele Übernahmen: genau eine gelingt.
11. **Rechte** (Tabellentest):
    - 401 ohne Anmeldung; 403 mit nur `lesen`, nur `buchen` oder nur `teilkasse`; 2xx mit `lesen` + `buchen`; fremdes Origin 403.
    - 1,5 MiB + 1 Byte ergibt `413`; andere Routen bleiben bei 64 KiB.
12. **Datenschutz:**
    - Dateiinhalt weder in der Datenbank noch in `TMPDIR` (nur `file_sha256`); im Log keine Texte, Beträge oder Kategorien.
    - `/vos/records` (Eintrag `imports`), `/vos/export` (eigene Importe) und `/vos/erase` (`created_by_sub` bleibt wie an Buchungen) bestehen `conformtest`.
    - Der Fristlauf löscht `imports` erst nach `retain_until` und ohne verweisende Buchung.

## Sicherheit & Datenschutz
- **Rechte:** `lesen` + `buchen` (Konzept: „buchen … Import“). `einrichten` ist nicht nötig, weil nichts angelegt wird. Teilkassen sind ausgeschlossen, weil ein Import über mehrere Konten geht.
- **Eingabe:**
  - Nur im Speicher; Grenzen vor jeder Zuordnung; kein Regex aus Eingaben.
  - Keine Formel wird ausgewertet. Formelzeichen am Feldanfang werden abgelehnt, damit sie weder in Buchungstexte noch in spätere Exporte kommen; CSV-Exporte schützen zusätzlich mit `csvText`.
- **Personenbezug:**
  - Alte Texte können Namen enthalten. Sie werden Buchungstexte mit deren Zweck und Frist (Jahr + 10, Eintrag `entries`). Die Vorschau gibt sie nur der importierenden Person zurück, nie ins Log oder Protokoll.
  - `imports` hält nur Prüfwert, Zahlen, Zeit und `sub` (Zweck Nachweis und Doppelimport-Schutz, lit. c/f, Frist wie Buchungen).
- **Modulgrenzen:** CSV-Code aus `spenden` kopiert, nicht importiert.

## Bedienung
Entfällt (nur Backend). F2b-ii braucht:
- **Assistent:** Datei → Spalten → Konten → Kategorien/Muster → Vorschau mit Fehlern und Endbeständen → Übernehmen, mit „Später“/„Jetzt nicht“.
- **Texte:** Übersetzungen der Codes und von `IMPORT_DONE`.
- **Sammelzuordnung** über markierte Zeilen.
- **Hinweis R16 vor dem Übernehmen.** Vorschlag (Mensch-Prüfpunkt nach dem Merge): „Der Import ist eine Abschrift. Für {Jahr} bleibt dein Excel-Kassenbuch die Grundaufzeichnung: Bewahre die Datei unverändert mit den Papierbelegen 10 Jahre auf. Die Kassenprüfung {Jahr} prüft am Original.“

## Vorbild
- **`spenden` S1c:** `digest`, eine Transaktion, `imports` nur mit Hash, Fehler als Code und Zeile.
- **`core/internal/clubimport`:** Kodierung, Trenner, Grenzen.
- **hitobito/OpenJVerein:** Spaltenzuordnung beim Import.

## Später
- **Import zurücknehmen als Sammelstorno** (unter Vier-Augen eine Freigabe). Sonst bedeutet ein falscher Import viele Einzelstornos (Bedienblockade).
- **Kennzeichnung „Abschrift“** in Kassenbericht und Prüfbericht, falls R16 sie verlangt.
