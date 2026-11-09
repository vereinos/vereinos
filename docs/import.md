# Import der Mitgliederliste

Vereine, die von Excel, LibreOffice, OpenJVerein oder einem anderen Programm umsteigen, sollen ihre Mitglieder nicht einzeln anlegen müssen. Der Import-Assistent unter **Verwaltung → Import** (`/verwaltung/import`) übernimmt eine CSV- oder Excel-Datei (XLSX): Spalten zuordnen, Vorschau mit allen Fehlern und Duplikaten prüfen, bestätigen. Der Import legt alle neuen Mitglieder auf einmal an oder keines. Er ist das Gegenstück zum [Export](export.md): Eine Export-Datei (CSV oder XLSX) lässt sich unverändert wieder importieren. Für die Kommandozeile gibt es denselben Ablauf als [`vos import members`](#kommandozeile-vos-import-members).

Datenschutz (Zweck, Daten, Löschfrist des Assistenten-Stands): [Verarbeitungsverzeichnis: Import](datenschutz/import.md).

## Bedienung

Sichtbar mit dem Recht `core.members.write` („Mitglieder ändern“), das auch das Anlegen einzelner Mitglieder erlaubt. Der Assistent hat drei Schritte, jeder mit „Zurück“, „Weiter“, „Später“ und „Jetzt nicht“:

1. **Datei:** eine CSV- oder XLSX-Datei wählen (`.csv`, `.xlsx`; andere Endungen wie `.xls` oder `.ods` lehnt der Assistent mit dem Hinweis ab, die Datei als `.xlsx` oder CSV zu speichern), bei CSV dazu das Trennzeichen: „Automatisch erkennen“ (Standard), Semikolon, Komma oder Tabulator. Bei XLSX ist die Auswahl des Trennzeichens ausgeblendet. Ein Hinweis nennt die Grenzen, dass aus XLSX das erste Tabellenblatt gelesen wird und dass die Datei nicht gespeichert wird.
2. **Zuordnung:** je Zielfeld eine Auswahl der Spaltenüberschriften, vorbelegt mit dem Vorschlag des Kerns; Vorname, Nachname und Eintrittsdatum sind als Pflichtfeld markiert. Darunter stehen die ersten 5 Zeilen der Datei als Muster. Jede Spalte passt nur zu einem Feld; Spalten ohne Feld werden nicht übernommen. Ist das KI-Gateway eingerichtet und `import.mapping` freigegeben, steht darüber der Bereich „Mit KI zuordnen“ (siehe [KI-Vorschlag](#ki-vorschlag)).
3. **Vorschau:** eine Zusammenfassung wie „120 Zeilen: 115 neu, 3 bereits vorhanden, 2 mit Fehlern“ und eine Fehlertabelle mit Zeile, Feld, verständlichem Text und dem Inhalt der Zeile (höchstens 100 Einträge). **Importieren** gibt es nur ohne Fehler und mit mindestens einem neuen Mitglied; sonst „Andere Datei wählen“. Vor dem Import öffnet sich der Dialog „Bitte bestätigen“ (Passkey oder Code), wenn die letzte Bestätigung zu alt ist; wer abbricht, bleibt in der Vorschau. Danach zeigt die Seite, wie viele Mitglieder angelegt und wie viele übersprungen wurden, mit einem Link zur Mitgliederliste.

**Später** speichert Schritt, Trennzeichen und Zuordnung für das eigene Konto, **nie die Datei**. Der [Schreibtisch](schreibtisch.md#coreimport) zeigt dann unter „Offene Assistenten“ die Karte „Import fortsetzen“; „Weiter“ öffnet den ersten Schritt mit dem Hinweis, die Datei noch einmal zu wählen, und übernimmt danach die gespeicherte Zuordnung (passt sie nicht zur neuen Datei, gilt wieder der Vorschlag). **Jetzt nicht** löscht den Stand: Im Assistenten führt es zurück zur Verwaltung, auf dem Schreibtisch verschwindet die Karte mit dem Hinweis, dass der Import jederzeit unter „Verwaltung → Import“ zu finden ist. Nach einem Import ist der Stand ebenfalls gelöscht.

## Datei

- **Erkennung:** Beginnt die Datei wie ein Zip-Archiv (`PK\x03\x04`), liest der Kern sie als XLSX, sonst als CSV; das Trennzeichen gilt dann nicht. Eine Compound-File-Datei (altes `.xls`, verschlüsseltes `.xlsx`) lehnt er mit `422 invalid_xlsx` ab, statt sie als Text zu lesen.
- **Format:** CSV nach RFC 4180 (Anführungszeichen, Zeilenumbrüche in Zellen). Die erste Zeile ist immer die Kopfzeile; ihre Zellen werden vorn und hinten von Leerzeichen befreit und dürfen, außer leer, nicht doppelt vorkommen. Zeilen, deren Zellen alle leer sind, werden übersprungen.
- **Trennzeichen:** `;`, `,` oder Tab. Automatisch nimmt der Kern das Zeichen, das in der Kopfzeile außerhalb von Anführungszeichen am häufigsten vorkommt (bei Gleichstand `;` vor `,` vor Tab; ohne eines davon `;`).
- **Kodierung:** UTF-8, mit oder ohne Byte Order Mark. Ist die Datei kein gültiges UTF-8, liest der Kern sie als Windows-1252, so wie Excel in Deutschland CSV speichert (`Müller` aus dem Byte `0xFC`).
- **Grenzen:** höchstens 2 MiB (sonst `413 too_large`), 5000 Datenzeilen (`422 too_many_rows`), 50 Spalten (`422 too_many_columns`), 100 Zeichen je Spaltenüberschrift (`422 header_too_long`). Eine zugeordnete Zelle mit mehr als 200 Zeichen ist ein Fehler ihrer Zeile (`cell_too_long`); nicht zugeordnete Spalten zählen nicht.
- **Zeilennummer:** die Zeile der Datei, in der der Datensatz beginnt (Kopfzeile = 1). Das ist die Zeilennummer der Tabellenkalkulation, solange keine Zelle einen Zeilenumbruch enthält. Bei XLSX ist es immer die Zeilennummer des Tabellenblatts.

### XLSX

Gelesen wird das erste Tabellenblatt laut `xl/workbook.xml` (erstes `<sheet>`, Ziel über `xl/_rels/workbook.xml.rels`), weitere Blätter nicht. Die erste Zeile mit einer nicht leeren Zelle ist die Kopfzeile; die Regeln oben (Kopfzeile, leere Zeilen, Grenzen) gelten unverändert, leere Zellen jenseits der 50. Spalte zählen nicht. Zellen werden so übernommen:

| Zelle | Wert |
| --- | --- |
| Text (gemeinsame Zeichenkette, auch mit Formatierung, oder Text in der Zelle) | der Text |
| Zahl | kürzeste Dezimaldarstellung, `1.0` → `1`, `3.5` → `3.5` |
| Zahl mit Datumsformat (eingebaute Formate 14–22 und 45–47 oder eigenes Format mit `d`, `m` oder `y` außerhalb von `"…"` und `[…]`) | `JJJJ-MM-TT`; Seriennummer ab 1899-12-30 bzw. ab 1904-01-01 bei `date1904`, Uhrzeit abgeschnitten. Ohne `xl/styles.xml` bleiben Zahlen Zahlen. |
| Wahrheitswert | `TRUE` oder `FALSE` |
| Formel | ihr gespeichertes Ergebnis; Formeln werden nie ausgewertet |
| Fehler (`#DIV/0!` …) | leer |

So kommen Datumswerte aus Excel und LibreOffice als `JJJJ-MM-TT` an, gleich welches Datumsformat die Tabelle anzeigt.

**Schutz vor Zip-Bomben:** höchstens 64 Einträge im Archiv, je gelesenem Teil höchstens 16 MiB und alle Teile zusammen höchstens 32 MiB entpackt – gezählt beim Lesen, nicht aus den Angaben im Zip-Kopf –, höchstens 200 000 gemeinsame Zeichenketten und eine XML-Verschachtelung von höchstens 32 Ebenen (sonst `422 xlsx_too_large`). Gegen Verstärkung über gemeinsame Zeichenketten zählt jede Zelle ihren vollen Wert: eine Zelle höchstens 32 KiB, alle Zellen des Blatts zusammen höchstens 2 MiB wie eine CSV-Datei (sonst ebenfalls `422 xlsx_too_large`). Gelesen werden nur Arbeitsmappe, deren Beziehungen, Formate, gemeinsame Zeichenketten und das erste Blatt, alles im Speicher; nichts wird entpackt oder auf die Platte geschrieben. Eine `<!DOCTYPE>`- oder andere Direktive bricht ab (keine Entitäten), externe Verweise werden nie verfolgt. Ein ungültiges Archiv, ein fehlender Teil oder kaputtes XML ergeben `422 invalid_xlsx`. Strict-OOXML, ODS und `.xls` liest der Kern nicht.

## Felder und Prüfung

| Zielfeld | Pflicht | Inhalt |
| --- | --- | --- |
| `given_name` | ja | Vorname |
| `family_name` | ja | Nachname |
| `joined_on` | ja | Eintrittsdatum, `JJJJ-MM-TT` oder `TT.MM.JJJJ` (Tag und Monat auch einstellig) |
| `left_on` | nein | Austrittsdatum, Formate wie oben, leer ohne Austritt |
| `status` | nein | `active`/`aktiv` oder `left`/`ausgetreten`; wird nur geprüft |

Eine Spalte `id` wird nie übernommen; jedes Mitglied bekommt eine neue ID. Der Status ergibt sich wie im Register aus `left_on` ([Mitglieder](mitglieder.md)); steht er in der Datei, muss er dazu passen: `left` ohne Austrittsdatum oder mit einem Austritt in der Zukunft und `active` mit einem Austritt bis heute sind Fehler (`status_conflict`). Ein Wert vor einer Formel-Zelle, den der Export mit `'` schützt (`'=…`, `'-…`, `'+…`, `'@…`), wird ohne den Apostroph gelesen.

**Vorschlag der Zuordnung:** deterministisch über eine Liste von Synonymen je Feld. Die Überschrift wird kleingeschrieben und auf Buchstaben und Ziffern reduziert (`Vor-Name` → `vorname`); je Feld gilt die erste Spalte von links, die passt und noch frei ist:

| Feld | Synonyme |
| --- | --- |
| `given_name` | givenname, vorname, vornamen, rufname, firstname, forename, first |
| `family_name` | familyname, nachname, familienname, name, zuname, lastname, surname, last |
| `joined_on` | joinedon, eintritt, eintrittsdatum, eintrittam, beitritt, beitrittsdatum, mitgliedseit, joined, joindate, membersince |
| `left_on` | lefton, austritt, austrittsdatum, austrittam, ausgetretenam, left, leavedate |
| `status` | status, mitgliedsstatus |

**Je Zeile** gelten die Regeln des [Mitgliederverzeichnisses](mitglieder.md) (Namen, Datum, Austritt nicht vor dem Eintritt) mit deren Codes (`required`, `too_long`, `invalid_chars`, `invalid_date`, `before_joined`). Dazu kommt `retention_expired`: Liegt der Austritt so weit zurück, dass die Löschfrist schon abgelaufen ist (Jahr des Austritts + `member_retention_years` < laufendes Jahr), würde die nächste Bereinigung das Mitglied sofort wieder löschen; solche Daten legt der Kern gar nicht erst an.

**Duplikate:** Zwei Zeilen sind dieselbe Person, wenn Vorname, Nachname (Groß- und Kleinschreibung nach Unicode gefaltet, Leerraum zusammengefasst) und Eintritt gleich sind. Steht eine Person mehrmals in der Datei, ist jede weitere Zeile ein Fehler (`duplicate_in_file`, Feld „ganze Zeile“). Ist sie schon im Register, wird die Zeile als „bereits vorhanden“ übersprungen, kein Fehler; vorhandene Mitglieder werden nie geändert.

**Auf Antrag gelöschte Personen:** Nach einer Löschung auf Antrag (Art. 17 DSGVO) bleibt im Register keine Spur der Person. Steht sie noch in der Quelldatei, etwa in einer alten Liste oder einem früheren Export, zählt die Vorschau sie als „neu“ und der Import legt sie wieder an. Die Quelldatei ist deshalb vor dem Import um solche Personen zu bereinigen; der Assistent weist im Schritt „Datei wählen“ darauf hin.

## KI-Vorschlag

Passen die Überschriften nicht zu den Synonymen, kann der Assistent im Schritt „Zuordnung“ auf Knopfdruck einen Vorschlag des [KI-Gateways](datenschutz/ki.md) holen. Der Bereich erscheint nur, wenn ein Anbieter eingerichtet, die Aufgabe `import.mapping` freigegeben und der Schlüssel lesbar ist (`GET /suggestion` mit `available`). Ohne KI funktioniert alles wie bisher von Hand.

- **Hinweis:** „Es werden nur Spaltenüberschriften und die Form von höchstens 5 Beispielwerten an *Anbieter* (*Host*, *Land*) gesendet, keine Werte; Namen von Mitgliedern werden ersetzt.“ Ohne Namen des Anbieters steht dort der Host, bei `local` „eigenes Netz“; für ein Land außerhalb von EU/EWR folgt ein Satz dazu.
- **„Die erste Zeile enthält Spaltenüberschriften“** (ab Werk aus, nicht im Stand von „Später“ gespeichert): Ohne Haken geht jede Überschrift, die der Import nicht kennt, als Platzhalter hinaus. Mit Haken gehen Überschriften lesbar hinaus, solange die Zeile nicht nach Daten aussieht. Namen von Mitgliedern (auch ausgetretener), die in einer Überschrift stehen, ersetzt der Kern immer (`members.Service.NamesIn`).
- **„Vorschlag holen“:** Nur der Knopf löst einen Aufruf aus, während des Aufrufs ist er gesperrt. Der Vorschlag überschreibt nur die Felder, die er nennt, und nur mit Überschriften der Datei; diese Felder tragen „Vorschlag der KI“ (AI Act), bis sie geändert werden. Bestätigt wird wie sonst über „Weiter“, die Vorschau und den Import. Gespeichert wird nichts.
- **Fehler** lassen die Zuordnung unverändert und zeigen einen Text: nicht verfügbar (`409 ai_unavailable`), ausgelastet (`503 ai_busy`), keine Antwort in 60 Sekunden (`504 ai_timeout`), Fehler des Anbieters oder unbrauchbare oder zu große Antwort (`502 ai_failed`).

Der Kern sendet höchstens 5 Zeilen, und von ihnen nur die Form der Werte. Jeder Aufruf schreibt `ai.call` mit dem Benutzer als Auslöser ins Prüfprotokoll; Logs nennen bei Fehlern nur den Code. Eine frische Bestätigung braucht der Vorschlag nicht, weil er nichts speichert und die Pseudonymisierung Pflicht ist; der Import verlangt sie weiter.

## Ganz oder gar nicht

Die Vorschau antwortet mit einem `digest`: SHA-256 über die Zuordnung und die zugeordneten, getrimmten Werte aller Zeilen. Der Import schickt Datei, Zuordnung und `digest` noch einmal; der Kern prüft alles neu und importiert nur, wenn der `digest` gleich ist (sonst `409 digest_mismatch`) und keine Zeile einen Fehler hat (sonst `422 invalid_rows`). So läuft genau das, was der Mensch in der Vorschau bestätigt hat ([Architektur](architektur.md), Abschnitt 5). Spalten ohne Feld und das Trennzeichen gehen nicht in den `digest` ein, solange die gelesenen Werte gleich bleiben.

`members.Service.Import` läuft in **einer Transaktion**: Sie prüft jede Zeile noch einmal, liest die Schlüssel des Registers, überspringt vorhandene Personen, legt die übrigen mit ihrem Austrittsdatum an, schreibt je Mitglied `member.create` mit dem Detail `source=import` und zuletzt `import.members`. Schlägt irgendetwas fehl, wird alles zurückgerollt: kein Mitglied, kein Eintrag.

## API

Präfix `/api/v1/club-import`, jede Antwort `Cache-Control: no-store`. Alle Endpunkte brauchen `core.members.write` (ohne Anmeldung `401 unauthenticated`, ohne Recht `403 forbidden`).

| Endpunkt | Antwort |
| --- | --- |
| `POST /members/preview` | `multipart/form-data` mit `file` (Pflicht), `mapping` (optional, JSON-Objekt Zielfeld → Spaltenüberschrift; leere Werte heißen „keine Spalte“; ohne `mapping` gilt der Vorschlag) und `sep` (optional: `;`, `,`, Tab; leer oder fehlend = automatisch). `200` mit `sep`, `header`, `mapping`, `missing` (Pflichtfelder ohne Spalte; solange es welche gibt, prüft der Kern keine Zeile), `rows`, `new`, `existing`, `invalid`, `errors` (je `line`, `field` – leer für die ganze Zeile –, `code`, `cells` der Zeile, je Zelle höchstens 200 Zeichen), `errors_truncated`, `sample` (erste 5 Zeilen) und `digest`. |
| `POST /members` | Dasselbe mit `digest`. Nur in frisch bestätigter Sitzung (`403 reauth_required`, geprüft vor dem Lesen der Datei). `409 digest_mismatch`, `422 mapping_incomplete`, `422 invalid_rows`, sonst `200 {"created":…, "skipped":…}`. Löscht den Stand des Assistenten. |
| `GET /suggestion` | `200 {"available":…, "recipient":…, "host":…, "country":…, "third_country":…}`; ohne verfügbaren KI-Vorschlag `available: false` und leere Angaben |
| `POST /members/suggestion` | `multipart/form-data` mit `file` (Pflicht), `sep` (wie oben) und `header_confirmed` (`true` oder leer, sonst `400 invalid`); andere Felder `400 invalid_body`. `200 {"mapping":{…}}` (Zielfeld → Spaltenüberschrift der Datei), gespeichert wird nichts. `409 ai_unavailable`, `503 ai_busy`, `504 ai_timeout`, `502 ai_failed` und die Fehler der Datei wie oben |
| `GET /wizard` | Der gespeicherte Stand des eigenen Kontos oder `null` (`200`) |
| `PUT /wizard` | Stand speichern: `{"step":0–2,"sep":"\|;\|,\|\t","mapping":{…}}`, `200` mit dem Gespeicherten. Nur `application/json` (sonst `415`), höchstens 2 KB (sonst `400 too_large`), unbekannte Felder `400 invalid_body`, ungültige Werte `400 invalid` mit Feldcodes (`mapping.<feld>`: `unknown`, `invalid`, `repeated`). |
| `DELETE /wizard` | Stand löschen, `204` (auch ohne Stand) |

Fehler der Anfrage: kein `multipart/form-data` `415 unsupported_media_type`; ein unbekanntes Formularfeld `400 invalid_body`; ein Feld doppelt, `sep` unbekannt, `mapping` kein JSON-Objekt, eine Spalte, die es nicht gibt, oder eine Spalte für zwei Felder `400 invalid` mit Feldcodes; eine Datei, die sich nicht lesen lässt, `422` mit Code (`empty_file`, `invalid_csv` mit `fields.line`, `invalid_xlsx`, `xlsx_too_large`, `duplicate_header` …). Die Vorschau einer XLSX-Datei antwortet mit `sep: ""`. Keine Antwort nennt abgelehnte Werte außer den Zellen fehlerhafter Zeilen in der Vorschau.

**Kein Dateisystem:** Der Kern liest das Formular Teil für Teil mit `MultipartReader`, nie mit `ParseMultipartForm`, das große Dateien in eine temporäre Datei schreibt. Die Datei liegt nur im Speicher der Anfrage (höchstens 2 MiB) und im Browser.

## Kommandozeile `vos import members`

Derselbe Import für Admins im Terminal, über dieselbe API und mit denselben Rechten ([Kommandozeile](cli.md)):

```sh
vos import members --file mitglieder.xlsx --dry-run          # nur Vorschau
vos import members --file mitglieder.csv --sep ';' --map family_name=Zuname --map status=
```

- `--file` (Pflicht) wird lokal gelesen; ist die Datei größer als 2 MiB, bricht `vos` ab, bevor etwas gesendet wird. `--sep` gilt nur für CSV. Aus einer XLSX-Datei liest der Kern nur das erste Tabellenblatt; die Vorschau beginnt dann mit dem Hinweis „XLSX: only the first sheet is read.“
- `vos` holt erst die Vorschau mit dem Vorschlag des Kerns. `--map feld=Spalte` (wiederholbar) setzt die Spalte eines Felds auf diesen Vorschlag, `--map feld=` entfernt sie; danach folgt eine zweite Vorschau mit der zusammengeführten Zuordnung. Ein unbekanntes Feld ist ein Bedienfehler (Exit-Code 2), eine Spalte, die es in der Datei nicht gibt, meldet der Kern.
- Auf stderr stehen die Zuordnung (Feld → Spalte), fehlende Pflichtfelder, die Zusammenfassung (Zeilen, neu, vorhanden, mit Fehlern) und die Fehler mit Zeile, Feld und Code, dazu ein Hinweis, wenn die Liste abgeschnitten ist. **Zellinhalte und Musterzeilen zeigt `vos` nie**, damit keine Namen im Verlauf des Terminals landen; Steuer- und Formatzeichen (etwa Bidi-Steuerzeichen) in Spaltenüberschriften ersetzt es durch `?`.
- `--dry-run` endet nach der Vorschau: Exit-Code 0 ohne Fehler, sonst 1. Ohne `--dry-run` importiert `vos` nur, wenn kein Pflichtfeld fehlt und keine Zeile einen Fehler hat (sonst Exit-Code 1, nichts geändert), und nur, wenn es neue Mitglieder gibt. Der Import schickt Datei, Zuordnung und `digest` der Vorschau; verlangt der Kern eine frische Bestätigung, fragt `vos` nach einem Code der Authenticator-App wie bei `vos export`. Eine zusätzliche Ja/Nein-Frage gibt es nicht: Die Vorschau zeigt `--dry-run`, die frische Bestätigung ist der zweite Schritt. Danach steht auf stdout „Imported: N created, M skipped …“.
- Hat sich Datei oder Register seit der Vorschau geändert (`409 digest_mismatch`), sagt `vos` das und importiert nichts. Einen KI-Vorschlag gibt es in der Kommandozeile nicht.

## Prüfprotokoll und Logs

Ein Import schreibt in derselben Transaktion je Mitglied `member.create` (Detail `source=import`) und einmal `import.members` (Auslöser `user/<konto-id>`, kein Ziel, Details `count_created`, `count_skipped`, `columns` = die zugeordneten Zielfelder mit Komma, `rows` = Zahl der Datenzeilen). Nie Namen, Daten oder Dateinamen. Vorschau und Assistenten-Stand schreiben nichts; der KI-Vorschlag schreibt nur `ai.call` des [KI-Gateways](datenschutz/ki.md). Siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md).

Logs nennen nach einem Import nur die Zahlen, bei Fehlern Methode, Pfad und einen Fehler ohne Werte.

## Technik

Paket `core/internal/clubimport` (CSV-Leser `csv.go` mit Tabelle für Windows-1252, XLSX-Leser `xlsx.go` nur mit `archive/zip` und `encoding/xml` samt Fuzz-Test `FuzzReadXLSX`, der in `./scripts/check` kurz läuft, und einer mit LibreOffice gespeicherten Testdatei mit erfundenen Daten in `testdata/`, Vorschlag und Prüfung `clubimport.go`, KI-Vorschlag `suggest.go` mit der Schnittstelle `Suggester`, Assistenten-Stand `wizard.go`, API `http.go`, Schreibtisch-Quelle `desk.go`), Verdrahtung samt Adapter `aiSuggester` auf das KI-Gateway in `core/cmd/vos-core/clubimport_wiring.go`, `members.Service.Import`, `CheckImport`, `ImportKeys`, `NamesIn` in `core/internal/members/import.go`, Tabelle `import_wizard` (Migration `0034_import_wizard.sql`), Oberfläche `web/app/src/pages/admin-import.tsx` mit `lib/club-import.ts`, Kommandozeile `core/cmd/vos/import.go`. Nur Go-Standardbibliothek (`encoding/csv`, `archive/zip`, `encoding/xml`, `mime/multipart`, `crypto/sha256`), kein neues Recht und keine neue Abhängigkeit.

## Später

KI-Vorschlag in `vos import members`, eigenes Recht „KI nutzen“, Zuordnung als Datei speichern und wiederverwenden, vorhandene Mitglieder aktualisieren statt überspringen, Blattauswahl und ODS, weitere Datenarten (Rollen, Kontakte, Kalender).
