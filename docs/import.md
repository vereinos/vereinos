# Import der Mitgliederliste

Vereine, die von Excel, LibreOffice, OpenJVerein oder einem anderen Programm umsteigen, sollen ihre Mitglieder nicht einzeln anlegen müssen. Der Import-Assistent unter **Verwaltung → Import** (`/verwaltung/import`) übernimmt eine CSV-Datei, eine Excel-Arbeitsmappe (XLSX) oder eine LibreOffice-Tabelle (ODS), bei mehreren Tabellenblättern das gewählte: Spalten zuordnen, Rückfragen beantworten, Vorschau mit allen Fehlern, Duplikaten und Änderungen prüfen, bestätigen. Der Import legt alle neuen Mitglieder an und übernimmt alle Änderungen auf einmal – oder nichts davon. Er ist das Gegenstück zum [Export](export.md): Eine Export-Datei (CSV oder XLSX, auch in LibreOffice als ODS gespeichert) lässt sich unverändert wieder importieren, und wer sie in Excel oder LibreOffice korrigiert (Tippfehler im Namen, falsches Eintrittsdatum, neue Austritte), übernimmt die Korrekturen mit einem Import, statt jede einzeln nachzutragen ([Aktualisieren](#vorhandene-mitglieder-aktualisieren)). Für die Kommandozeile gibt es denselben Ablauf als [`vos import members`](#kommandozeile-vos-import-members).

Datenschutz (Zweck, Daten, Löschfrist des Assistenten-Stands): [Verarbeitungsverzeichnis: Import](datenschutz/import.md).

Tabellen in die Listen eines Moduls übernehmen: [Import in Module](#import-in-module).

## Bedienung

Sichtbar mit dem Recht `core.members.write` („Mitglieder ändern“), das auch das Anlegen einzelner Mitglieder erlaubt. Der Assistent hat drei Schritte, mit [Rückfragen](#rückfragen) vier, jeder mit „Zurück“, „Weiter“, „Später“ und „Jetzt nicht“:

1. **Datei:** eine CSV-, XLSX- oder ODS-Datei wählen (`.csv`, `.xlsx`, `.ods`; andere Endungen wie `.xls`, `.fods` oder `.numbers` lehnt der Assistent mit dem Hinweis ab, die Datei als `.xlsx` oder `.ods` zu speichern), bei CSV dazu das Trennzeichen: „Automatisch erkennen“ (Standard), Semikolon, Komma oder Tabulator. Bei XLSX und ODS ist die Auswahl des Trennzeichens ausgeblendet. Ein Hinweis nennt die Grenzen, dass bei ODS und XLSX mit mehreren Tabellenblättern das Blatt im nächsten Schritt gewählt wird und dass die Datei nicht gespeichert wird.
2. **Zuordnung:** Hat eine XLSX- oder ODS-Datei mehr als ein Tabellenblatt, steht oben die Auswahl „Tabellenblatt“ (Name des Blatts, ohne Namen „Blatt N“), vorbelegt mit dem ersten ([Blattauswahl](#blattauswahl)). Darunter je Zielfeld eine Auswahl der Spaltenüberschriften, vorbelegt mit dem Vorschlag des Kerns; Vorname und Nachname sind als Pflichtfeld markiert; fehlt das Eintrittsdatum, fragt der nächste Schritt danach. Das Feld „VereinOS-Kennung (aus dem Export)“ trägt den Hinweis, dass der Import nur an der Spalte „VereinOS-Kennung“ (in älteren Dateien „id“) Mitglieder erkennt, die er ändern soll. Darunter stehen die ersten 5 Zeilen der Datei als Muster. Jede Spalte passt nur zu einem Feld; Spalten ohne Feld werden nicht übernommen. Ist das KI-Gateway eingerichtet und `import.mapping` freigegeben, steht darüber der Bereich „Mit KI zuordnen“ (siehe [KI-Vorschlag](#ki-vorschlag)).
3. **Rückfragen** (nur, wenn die Datei etwas offen lässt): siehe [Rückfragen](#rückfragen).
4. **Vorschau:** eine Zusammenfassung wie „120 Zeilen: 10 neu (davon 2 mit unbekannter VereinOS-Kennung), 25 geändert, 83 unverändert, 2 mit Fehlern“ („geändert“ und „unverändert“ nur, wenn Zeilen Mitglieder an ihrer ID erkennen, „bereits vorhanden“ nur, wenn es solche Zeilen gibt, „weggelassen“ nur, wenn du doppelte Zeilen weglässt), bei unbekannten Kennungen ein Hinweis darauf, die [Warnungen](#warnungen-der-vorschau), eine Tabelle der Änderungen (je Eintrag Zeile, Feld, „Bisher“ und „Neu“; höchstens 100 Einträge) und eine Fehlertabelle mit Zeile, Feld, verständlichem Text und dem Inhalt der Zeile (höchstens 100 Einträge). **Importieren** gibt es nur ohne Fehler und mit mindestens einem neuen oder geänderten Mitglied, also auch, wenn es nur Änderungen gibt; sonst „Andere Datei wählen“. Vor dem Import öffnet sich der Dialog „Bitte bestätigen“ (Passkey oder Code) mit den Zahlen („Dieser Import: 0 neu, 25 geändert.“), wenn die letzte Bestätigung zu alt ist; wer abbricht, bleibt in der Vorschau. Danach zeigt die Seite, wie viele Mitglieder angelegt, geändert und übersprungen wurden, mit einem Link zur Mitgliederliste. Blieben Kontaktdaten draußen, stehen dort die Schritte zum Nachtragen und der Knopf **Zum Export**; in der Vorschau führt kein Knopf aus dem Assistenten hinaus. Stehen viele neue Namen schon in der Mitgliederliste, verlangt der Import eine [Bestätigung ihrer Zahl](#bestätigung-bekannter-namen).

**Später** speichert Schritt, Trennzeichen, die Nummer des Tabellenblatts und die Zuordnung für das eigene Konto, **nie die Datei und nie den Namen eines Blatts**. Der [Schreibtisch](schreibtisch.md#coreimport) zeigt dann unter „Offene Assistenten“ die Karte „Import fortsetzen“; „Weiter“ öffnet den ersten Schritt mit dem Hinweis, die Datei noch einmal zu wählen, und übernimmt danach das gespeicherte Blatt und die gespeicherte Zuordnung (hat die neue Datei das Blatt nicht, gilt ihr erstes Blatt mit dem Vorschlag; passt die Zuordnung nicht, gilt wieder der Vorschlag). **Jetzt nicht** löscht den Stand: Im Assistenten führt es zurück zur Verwaltung, auf dem Schreibtisch verschwindet die Karte mit dem Hinweis, dass der Import jederzeit unter „Verwaltung → Import“ zu finden ist. Nach einem Import ist der Stand ebenfalls gelöscht.

## Rückfragen

Zwischen Zuordnung und Vorschau fragt der Assistent **einmal für alle Zeilen**, was die Datei offen lässt. Keine Antwort ist vorausgewählt. Wirft eine Antwort neue Fragen auf, erscheinen sie im selben Schritt.

| Frage | Wann | Wirkung |
| --- | --- | --- |
| **Diese Angaben mit dem Import einschalten?** | Zugeordnete Kontaktdaten haben Werte in Zeilen, die sie übernehmen würden, sind aber im Verein ausgeschaltet ([Angaben zu Mitgliedern](mitglieder.md)) | Je Angabe steht der Zweck dabei, die Löschfrist einmal für alle. Ja schaltet genau diese zusätzlich ein, **erst beim Klick auf „Importieren“ und in derselben Transaktion** (`enable` in `options`, nur mit `core.club.write`); wer vorher abbricht oder dessen Import scheitert, hat nichts eingeschaltet. Nein lässt die Spalten weg. Ohne das Recht nennt der Assistent, wer einschalten darf, und macht ohne die Spalten weiter. |
| **Welches Eintrittsdatum gilt, wo keines steht?** | Die Spalte fehlt oder Zellen sind leer, und die Zeile trifft niemanden an der Kennung | Ein Datum für alle diese Zeilen; Daten der Datei bleiben. |
| **Sind das dieselben Personen?** | Zeilen haben denselben Namen und Eintritt | Je Zeile stehen die Zeilennummer und die Angaben dabei, in denen sich die Zeilen unterscheiden, etwa Ort oder E-Mail (auch „(leer)“). **„Sind verschiedene Personen, beide übernehmen“** (ab drei Zeilen „alle übernehmen“) steht unter den Zeilen mit gleichem Namen und Eintritt: Jede wird ein eigenes Mitglied und behält ihren Eintritt ([Gleichnamige Personen](#gleichnamige-personen)). Kommt der Eintritt vom gemeinsamen Datum und stimmt er bei einer Person nicht, bekommt ihre Zeile ein eigenes. „Ist dieselbe Person, Zeile weglassen“ geht bei jeder doppelten Zeile, mindestens eine je Person bleibt. Weggelassene Zeilen werden nicht zusammengeführt, auch nicht ihre Abteilung. „Auswahl aufheben“ nimmt eine Antwort zurück. Ohne Wahl bleibt es der Zeilenfehler `duplicate_in_file`. |
| **Postleitzahlen: führende Null ergänzen?** | Vierstellige Postleitzahl, Land leer oder Deutschland | Ja: `1067` → `01067`. Nein: Zeilenfehler `postal_code_four_digits`. In anderen Ländern wird nie gefragt oder ergänzt. |
| **Telefonnummern: führende Null ergänzen?** | Die Nummer beginnt weder mit `0` noch mit `+` noch mit `49` | Ja: eine `0` vor der ersten Ziffer. Nein: Die Nummer bleibt, wie sie in der Datei steht. Leerzeichen, Klammern, `-` und `/` am Anfang zählen nicht. |

Bei Postleitzahl und Telefon stehen bis zu drei Beispiele aus der Datei dabei. Für das Land zählt die Zelle der Zeile, auch wenn die Angabe „Land“ ausgeschaltet ist; ist sie bei einer Person mit Kennung leer, das Land im Register. Ein Wert, der schon so im Register steht, löst weder Frage noch Fehler aus, ebenso eine Zeile, deren Person ohne Kennung schon im Register steht.

Die Antworten stehen im Formularfeld `options` und gehen in den `digest` ein, auch das Einschalten: Die Vorschau nennt vorher, was der Import für den ganzen Verein einschaltet. „Später“ speichert sie nicht, denn sie gehören zu den Zeilen einer Datei, die neu gewählt wird. Eine andere Datei, ein anderes Blatt oder eine andere Zuordnung setzt sie zurück. Ändert sich das gemeinsame Datum, bleibt die Liste der doppelten Zeilen stehen und zeigt das neue Datum; „Weiter“ prüft neu. Die Antworten zu einem Namen bleiben dabei, wenn alle seine Zeilen das gemeinsame Datum haben oder alle eines aus der Datei; sind sie gemischt, entfallen sie mit einem Hinweis.

### Gleichnamige Personen

Zwei Personen können gleich heißen und am selben Tag eingetreten sein. `"distinct": true` in `options.rows` sagt das für eine Zeile, allein oder mit einem eigenen Eintritt, nie zusammen mit `omit` und nur bei Zeilen, die als doppelt gelten. Gelöst ist die Dopplung erst, wenn **jede** verbleibende Zeile mit diesem Namen und Eintritt es sagt, auch eine, die nicht in der Liste steht. Die Wahl setzt es nur für die gezeigten, nicht weggelassenen Zeilen und entfällt, wenn danach eine von ihnen anders beantwortet wird. Gespeichert wird davon nichts. Dieselbe Kennung zweimal bleibt immer ein Fehler.

Stehen schon Personen mit diesem Namen und Eintritt in der Mitgliederliste, entscheidet ihre Zahl:

| Im Register | Wirkung |
| --- | --- |
| niemand | alle Zeilen werden angelegt |
| mindestens so viele wie Zeilen | alle Zeilen sind „bereits vorhanden“, nichts ändert sich |
| weniger als Zeilen | Zeilenfehler `namesake_in_register`: Der Import rät nicht, wer schon da ist. Lass die Zeilen aller Personen weg, die in der Mitgliederliste noch fehlen; bleiben danach mehrere, wähle für sie wieder „verschiedene Personen“. Leg die fehlenden Personen nach dem Import unter **Verwaltung → Personen** an, oder gleich, wenn sonst nichts zu importieren ist (dann gibt es keinen Knopf „Importieren“). |

Dieselbe Datei ohne Kennung noch einmal zu importieren stellt die Frage also erneut und ändert nach „verschiedene Personen“ nichts. Mit der Kennung aus dem Export fragt der Import nicht: Er erkennt jede Person für sich und ändert nur die, deren Zeile abweicht. `members.Service.ImportWith` prüft dieselben Regeln in der Transaktion.

### Warnungen der Vorschau

Alle stehen vor dem Knopf „Importieren“; sie verhindern den Import nicht, viele bekannte Namen verlangen aber eine Bestätigung. Die Listen haben höchstens 100 Einträge. Namen und Nummern mit 49 zeigen zuerst fünf, den Rest klappt „Alle … anzeigen“ auf.

- **Vielleicht schon im Verein:** Der Name einer neuen Zeile steht mit einem anderen Eintrittsdatum im Register (`name_warnings`). Alle Treffer gehen in den `digest` ein, auch die jenseits der Liste: Kommt bis zum Import einer dazu, gilt die Vorschau nicht mehr. Ab einer gewissen Zahl verlangt der Import eine [Bestätigung](#bestätigung-bekannter-namen).
- **Kontaktdaten bleiben draußen:** Zahl der Zeilen, deren Kontaktdaten nicht übernommen werden (`without_contacts`), weil die Person ohne Kennung schon im Register steht (`existing_contacts`) oder die Angabe ausgeschaltet bleibt, dazu Zeilennummer und Name je Zeile (`contact_rows`), auch auf der Seite nach dem Import; die Liste steht dort und in der Vorschau ganz am Ende der Seite, hinter allen Knöpfen, weil sie bis zu 100 Zeilen lang sein kann. Der Hinweis oben behält Zahl und Schritte und verweist dorthin. Bleibt sie nur ausgeschaltet, nennt die Vorschau zuerst den kurzen Weg: „Zurück“ und einschalten. Den Weg über den [Export](export.md) (exportieren, Angaben in der Export-Datei ergänzen, wieder einlesen) kündigt sie an; die Schritte und ihr Knopf „Zum Export“ stehen auf der Seite nach dem Import. Er wählt dort Kennung, Namen, Eintritt und die eingeschalteten Kontaktdaten vor. Gibt es nichts zu importieren, stehen die Schritte ohne Knopf in der Vorschau.
- **Nummern mit 49 am Anfang** (`check_phones`): Es kann die Ländervorwahl ohne `+` oder eine Ortsvorwahl ohne `0` sein. Der Import ändert sie nicht.
- **Mitgliedsnummern aus Zahlenzellen** (`number_hint`, einmal): Nullen am Anfang können fehlen. Ergänzt wird nichts.
- **Postleitzahl und Ort in einer Zelle** (`combined_address`): Der Import zerlegt Anschriften nicht.

### Bestätigung bekannter Namen

Wer eine alte Liste statt des Exports einliest, legt schnell den halben Verein doppelt an. Der Kern zählt deshalb die neuen Zeilen, deren Name mit einem anderen Eintritt im Register steht (`name_matches`, auch jenseits der 100 gezeigten; übersprungene Zeilen zählen nicht). Sind es **mindestens 5** oder **mindestens 2 und wenigstens die Hälfte der neuen Zeilen**, nennt die Vorschau diese Zahl in `confirm_names` (sonst 0), und `POST /members` verlangt sie im Formularfeld `confirm_names`. Fehlt sie oder stimmt sie nicht, antwortet der Kern `422 names_unconfirmed` und ändert nichts. Das Feld gehört nicht zu `options`; die Bestätigung braucht also keine neue Vorschau.

Im Assistenten steht dafür ein Kontrollkästchen direkt über „Importieren“, darunter der Weg über den Export (Auswahl „Zum Bearbeiten und erneuten Einlesen“, ändern, wieder einlesen) mit dem Knopf „Zum Export“, der diese Auswahl schon trifft. Ohne Haken importiert der Knopf nicht, sondern zeigt den Fehler am Kästchen. Jede neue Vorschau nimmt den Haken weg, „Später“ speichert ihn nicht.

## Datei

- **Erkennung:** Beginnt die Datei wie ein Zip-Archiv (`PK\x03\x04`) und ist der erste Eintrag `mimetype` mit dem Inhalt `application/vnd.oasis.opendocument.spreadsheet`, liest der Kern sie als ODS; jedes andere Zip-Archiv als XLSX (ein Zip mit falschem `mimetype` ergibt also `422 invalid_xlsx`), alles andere als CSV. Das Trennzeichen gilt nur für CSV. Eine Compound-File-Datei (altes `.xls`, verschlüsseltes `.xlsx`) lehnt er mit `422 invalid_xlsx` ab, statt sie als Text zu lesen. Die Dateiendung zählt im Kern nicht.
- **Format:** CSV nach RFC 4180 (Anführungszeichen, Zeilenumbrüche in Zellen). Die erste Zeile ist immer die Kopfzeile; ihre Zellen werden vorn und hinten von Leerzeichen befreit und dürfen, außer leer, nicht doppelt vorkommen. Zeilen, deren Zellen alle leer sind, werden übersprungen.
- **Trennzeichen:** `;`, `,` oder Tab. Automatisch nimmt der Kern das Zeichen, das in der Kopfzeile außerhalb von Anführungszeichen am häufigsten vorkommt (bei Gleichstand `;` vor `,` vor Tab; ohne eines davon `;`).
- **Kodierung:** UTF-8, mit oder ohne Byte Order Mark. Ist die Datei kein gültiges UTF-8, liest der Kern sie als Windows-1252, so wie Excel in Deutschland CSV speichert (`Müller` aus dem Byte `0xFC`).
- **Grenzen:** höchstens 2 MiB (sonst `413 too_large`), 5000 Datenzeilen (`422 too_many_rows`), 50 Spalten (`422 too_many_columns`), 100 Zeichen je Spaltenüberschrift (`422 header_too_long`). Eine zugeordnete Zelle mit mehr als 200 Zeichen (E-Mail: 254) ist ein Fehler ihrer Zeile (`cell_too_long`); nicht zugeordnete Spalten zählen nicht.
- **Zeilennummer:** die Zeile der Datei, in der der Datensatz beginnt (Kopfzeile = 1). Das ist die Zeilennummer der Tabellenkalkulation, solange keine Zelle einen Zeilenumbruch enthält. Bei XLSX und ODS ist es immer die Zeilennummer des Tabellenblatts.

### Blattauswahl

Eine XLSX- oder ODS-Datei kann mehrere Tabellenblätter haben, etwa „Aktive“ und „Ausgetreten“. Gelesen wird immer **ein** Blatt, ohne Angabe das erste. Das Formularfeld `sheet` wählt ein anderes: Index ab 0 als Dezimalzahl (nur Ziffern, höchstens drei). Die Vorschau antwortet mit `format` (`csv`, `xlsx`, `ods`), `sheets` (die Namen aller Blätter in ihrer Reihenfolge, ohne Steuer- und Formatzeichen, auf 100 Zeichen gekürzt; leer bei CSV) und `sheet` (Index des gelesenen Blatts). Ausgeblendete Blätter erscheinen wie alle anderen; Diagrammblätter einer XLSX-Datei zählen nicht als Blatt. Höchstens 64 Blätter (sonst `422 xlsx_too_large` bzw. `ods_too_large`). Nur das gewählte Blatt wird in die Tabelle gelesen, die anderen nur überflogen (ODS) oder gar nicht geöffnet (XLSX).

Ein `sheet`, das keine Zahl ist (`422 invalid_sheet` mit `fields.sheet: invalid`), oder ein Index ab der Zahl der Blätter, bei CSV jeder außer 0 (`fields.sheet: unknown`), wird abgelehnt. Der `digest` schließt Format und Blatt ein: Ein Import mit einem anderen `sheet` als die Vorschau ergibt `409 digest_mismatch`, auch wenn das andere Blatt dieselben Zeilen hat.

Im Assistenten erscheint die Auswahl nur bei mehr als einem Blatt. Ein Wechsel lädt die Vorschau des neuen Blatts mit dem Vorschlag für dessen Kopfzeile; die Bestätigung „Die erste Zeile enthält Spaltenüberschriften“ für die KI gilt je Blatt und ist danach wieder aus. Lässt sich das neue Blatt nicht lesen (etwa leer), bleibt das bisherige mit seiner Zuordnung. Scheitert schon die erste Vorschau einer XLSX- oder ODS-Datei (etwa weil das erste Blatt leer ist), gibt es noch keine Auswahl; die Fehlermeldung ergänzt dann, dass ein anderes Blatt nach vorn geschoben oder mit `vos import members --sheet N` importiert werden kann. Während eine Anfrage läuft, ist die Auswahl nur als `aria-disabled` gesperrt (ein natives `disabled` würde dem gerade bedienten Feld den Fokus nehmen); eine Änderung in dieser Zeit verwirft der Assistent. Blattnamen gehen nur an den Browser der Person, die importiert, nie an die KI, in Logs, das Prüfprotokoll, den Stand des Assistenten oder die Ausgabe von `vos`.

### XLSX

Gelesen wird das gewählte Tabellenblatt in der Reihenfolge von `xl/workbook.xml` (die `<sheet>`-Einträge, Ziel über `xl/_rels/workbook.xml.rels`; nur Ziele vom Typ `worksheet` sind Blätter). Die erste Zeile mit einer nicht leeren Zelle ist die Kopfzeile; die Regeln oben (Kopfzeile, leere Zeilen, Grenzen) gelten unverändert, leere Zellen jenseits der 50. Spalte zählen nicht. Zellen werden so übernommen:

| Zelle | Wert |
| --- | --- |
| Text (gemeinsame Zeichenkette, auch mit Formatierung, oder Text in der Zelle) | der Text |
| Zahl | kürzeste Dezimaldarstellung, `1.0` → `1`, `3.5` → `3.5` |
| Zahl mit Datumsformat (eingebaute Formate 14–22 und 45–47 oder eigenes Format mit `d`, `m` oder `y` außerhalb von `"…"` und `[…]`) | `JJJJ-MM-TT`; Seriennummer ab 1899-12-30 bzw. ab 1904-01-01 bei `date1904`, Uhrzeit abgeschnitten. Ohne `xl/styles.xml` bleiben Zahlen Zahlen. |
| Wahrheitswert | `TRUE` oder `FALSE` |
| Formel | ihr gespeichertes Ergebnis; Formeln werden nie ausgewertet |
| Fehler (`#DIV/0!` …) | leer |

So kommen Datumswerte aus Excel und LibreOffice als `JJJJ-MM-TT` an, gleich welches Datumsformat die Tabelle anzeigt.

**Schutz vor Zip-Bomben:** höchstens 64 Einträge im Archiv, je gelesenem Teil höchstens 16 MiB und alle Teile zusammen höchstens 32 MiB entpackt – gezählt beim Lesen, nicht aus den Angaben im Zip-Kopf –, höchstens 200 000 gemeinsame Zeichenketten und eine XML-Verschachtelung von höchstens 32 Ebenen (sonst `422 xlsx_too_large`). Gegen Verstärkung über gemeinsame Zeichenketten zählt jede Zelle ihren vollen Wert: eine Zelle höchstens 32 KiB, alle Zellen des Blatts zusammen höchstens 2 MiB wie eine CSV-Datei (sonst ebenfalls `422 xlsx_too_large`). Gelesen werden nur Arbeitsmappe, deren Beziehungen, Formate, gemeinsame Zeichenketten und das gewählte Blatt, alles im Speicher; nichts wird entpackt oder auf die Platte geschrieben. Eine `<!DOCTYPE>`- oder andere Direktive bricht ab (keine Entitäten), externe Verweise werden nie verfolgt. Ein ungültiges Archiv, ein fehlender Teil oder kaputtes XML ergeben `422 invalid_xlsx`. Strict-OOXML und `.xls` liest der Kern nicht.

### ODS

Eine OpenDocument-Tabelle (ODF 1.2/1.3, wie sie LibreOffice und OpenOffice speichern): Gelesen wird `content.xml`, darin das gewählte `table:table` von `office:spreadsheet`, auch Zeilen in `table:table-header-rows` und Zeilengruppen. Spalten, Formulare und Zeichnungen werden übersprungen. Die erste Zeile mit einer nicht leeren Zelle ist die Kopfzeile; die Regeln für CSV gelten wie bei XLSX. Zellen werden so übernommen:

| Zelle (`office:value-type`) | Wert |
| --- | --- |
| `float`, `percentage`, `currency` | `office:value` in kürzester Dezimaldarstellung (`0.5` für 50 %, `12.5` für 12,50 €) |
| `date` | `JJJJ-MM-TT` aus `office:date-value`, Uhrzeit abgeschnitten |
| `boolean` | `TRUE` oder `FALSE` |
| `string` und alles andere (auch `time`) | `office:string-value`, sonst der Text der Absätze (`text:p`, mehrere mit Zeilenumbruch verbunden; `text:s`, `text:tab`, `text:line-break`, Text in `text:span`, `text:a`; Leerraum wie in ODF zusammengefasst) |
| Formel | ihr gespeichertes Ergebnis; Formeln werden nie ausgewertet |
| Fehler (`calcext:value-type="error"`), Kommentar (`office:annotation`), verdeckte Zelle (`table:covered-table-cell`) | leer |

**Wiederholungen:** `table:number-columns-repeated` und `table:number-rows-repeated` (OASIS ODF 1.3, Teil 3, 9.1) werden nur ausgerollt, solange die Zelle bzw. Zeile nicht leer ist. Leere Wiederholungen – LibreOffice füllt jedes Blatt damit bis Spalte 1024 bzw. 16 384 und Zeile 1 048 576 – rücken nur die Spalte oder die Zeilennummer weiter und kosten nichts. Jede Kopie einer nicht leeren Zelle oder Zeile zählt voll gegen 50 Spalten, 5000 Datenzeilen und die Zellgrenzen unten; reißt erst eine Wiederholung eine Grenze, ist das `422 ods_too_large` (eine einzelne Zelle oder Zeile zu viel bleibt `too_many_columns` bzw. `too_many_rows`). Eine Wiederholung muss eine Zahl von 1 bis 2²⁴ sein, Zeilen und Spalten zusammen höchstens 2²⁴.

**Schutz vor Zip-Bomben:** dieselben Grenzen wie bei XLSX – höchstens 64 Einträge, je Teil 16 MiB und zusammen 32 MiB entpackt (gezählt beim Lesen), XML-Verschachtelung höchstens 32 Ebenen, eine Zelle höchstens 32 KiB, alle Zellen des Blatts zusammen höchstens 2 MiB (sonst `422 ods_too_large`; zu tiefe Verschachtelung ist `422 invalid_ods`). Eine `<!DOCTYPE>`- oder andere Direktive, ein fehlendes `content.xml`, kaputtes XML, eine Datei ohne Tabelle und eine **verschlüsselte** Datei (`META-INF/manifest.xml` mit `encryption-data`) ergeben `422 invalid_ods`. Gelesen werden nur `mimetype`, `META-INF/manifest.xml` und `content.xml`, alles im Speicher. Flat-ODS (`.fods`, eine einzelne XML-Datei), `.xls` und `.numbers` liest der Kern nicht.

## Felder und Prüfung

| Zielfeld | Pflicht | Inhalt |
| --- | --- | --- |
| `given_name` | ja | Vorname |
| `family_name` | ja | Nachname |
| `joined_on` | nein | Eintrittsdatum; wo es fehlt, gilt das Datum aus den [Rückfragen](#rückfragen), sonst ist es ein Fehler (`required`); `JJJJ-MM-TT` oder `TT.MM.JJJJ` (Tag und Monat auch einstellig) |
| `left_on` | nein | Austrittsdatum, Formate wie oben, leer ohne Austritt |
| `status` | nein | `active`/`aktiv` oder `left`/`ausgetreten`; wird nur geprüft |
| `department` | nein | Abteilung: ihr Name, wenn er eindeutig ist, oder ihr Pfad wie `Fußball / Jugend` (Groß- und Kleinschreibung und Leerzeichen um `/` zählen nicht); siehe [Abteilungen](#abteilungen) |
| `fee_type` | nein | Beitragsart der Abteilung der Zeile, Name oder Kurzschlüssel; nur mit `department` |
| `member_number` | nein | Mitgliedsnummer, eindeutig im Verein ohne Groß- und Kleinschreibung |
| `email`, `phone`, `street`, `postal_code`, `city` | nein | Kontaktdaten mit den Regeln der [Mitgliederliste](mitglieder.md) |
| `country` | nein | Land: Kürzel nach ISO 3166 (`DE`) oder Name auf Deutsch oder Englisch (`Deutschland`, `Germany`), Groß- und Kleinschreibung egal; Unbekanntes ist ein Fehler (`invalid`) |
| `id` | nein | ID des Mitglieds aus einem Export von VereinOS; erkennt vorhandene Mitglieder ([Aktualisieren](#vorhandene-mitglieder-aktualisieren)) |

Mitgliedsnummer und Kontaktdaten übernimmt der Import nur, solange die Angabe im Verein eingeschaltet ist. Eine Mitgliedsnummer, die nach allen Änderungen doppelt wäre, ist ein Zeilenfehler (`duplicate_in_file` in der Datei, `taken` im Register), ohne Namen der anderen Person; zwei Personen dürfen ihre Nummern tauschen. Über die Mitgliedsnummer erkennt der Import niemanden.

Eine ID der Datei wird nie als ID übernommen; jedes neue Mitglied bekommt eine neue. Der Status ergibt sich wie im Register aus `left_on` ([Mitglieder](mitglieder.md)); steht er in der Datei, muss er dazu passen: `left` ohne Austrittsdatum oder mit einem Austritt in der Zukunft und `active` mit einem Austritt bis heute sind Fehler (`status_conflict`). Bei einem erkannten Mitglied gilt das Austrittsdatum, das sich nach dem Import ergibt; ohne Spalte `left_on` also das im Register. Ein Wert vor einer Formel-Zelle, den der Export mit `'` schützt (`'=…`, `'-…`, `'+…`, `'@…`), wird ohne den Apostroph gelesen.

**Vorschlag der Zuordnung:** deterministisch über eine Liste von Synonymen je Feld. Die Überschrift wird kleingeschrieben und auf Buchstaben und Ziffern reduziert (`Vor-Name` → `vorname`); je Feld gilt die erste Spalte von links, die passt und noch frei ist:

| Feld | Synonyme |
| --- | --- |
| `given_name` | givenname, vorname, vornamen, rufname, firstname, forename, first |
| `family_name` | familyname, nachname, familienname, name, zuname, lastname, surname, last |
| `joined_on` | joinedon, eintritt, eintrittsdatum, eintrittam, beitritt, beitrittsdatum, mitgliedseit, joined, joindate, membersince |
| `left_on` | lefton, austritt, austrittsdatum, austrittam, ausgetretenam, left, leavedate |
| `status` | status, mitgliedsstatus |
| `department` | department, abteilung, sparte, section |
| `fee_type` | feetype, beitragsart, beitragsgruppe, tarif |
| `member_number` | membernumber, mitgliedsnummer, mitgliedsnr, mitgliednummer, mitgliednr, mitgliedernummer, mgnr, membershipnumber, memberno |
| `email` | email, emailadresse, mail, mailadresse, emailaddress |
| `phone` | phone, telefon, telefonnummer, telefonnr, tel, festnetz, rufnummer, mobil, mobilnummer, mobiltelefon, handy, handynummer, phonenumber, telephone, mobile |
| `street` | street, straße, strasse, straßehausnummer, strassehausnummer, straßeundhausnummer, strasseundhausnummer, straßenr, strassenr, adresse, anschrift, address, streetaddress |
| `postal_code` | postalcode, plz, postleitzahl, postcode, zip, zipcode |
| `city` | city, ort, wohnort, stadt, town |
| `country` | country, land, staat |
| `id` | id, mitgliedsid, memberid, vereinoskennung („Kennung“ allein nicht) |

**Je Zeile** gelten die Regeln des [Mitgliederverzeichnisses](mitglieder.md) (Namen, Datum, Austritt nicht vor dem Eintritt) mit deren Codes (`required`, `too_long`, `invalid_chars`, `invalid_date`, `before_joined`). Dazu kommt `retention_expired`: Liegt der Austritt so weit zurück, dass die Löschfrist schon abgelaufen ist (Jahr des Austritts + `member_retention_years` < laufendes Jahr), würde die nächste Bereinigung das Mitglied sofort wieder löschen; solche Daten legt der Kern gar nicht erst an.

**Duplikate:** Zwei Zeilen sind dieselbe Person, wenn Vorname, Nachname (Groß- und Kleinschreibung nach Unicode gefaltet, Leerraum zusammengefasst) und Eintritt gleich sind. Steht eine Person mehrmals in der Datei, ist jede weitere Zeile ein Fehler (`duplicate_in_file`, Feld „ganze Zeile“), außer alle gelten als [verschiedene Personen](#gleichnamige-personen). Ist sie schon im Register, wird die Zeile als „bereits vorhanden“ übersprungen, kein Fehler; über Name und Eintritt wird nie ein Mitglied geändert, weil eine falsche Zuordnung sonst unbemerkt fremde Daten überschreiben würde. Ändern lassen sich Mitglieder nur über ihre ID (nächster Abschnitt).

## Vorhandene Mitglieder aktualisieren

Der Export schreibt die Kennung in die Spalte „VereinOS-Kennung“ (in älteren und englischen Dateien `id`), der Vorschlag ordnet sie dem Feld `id` zu. So läuft eine Korrektur: Mitgliederliste mit der Auswahl „Zum Bearbeiten und erneuten Einlesen“ exportieren, in der Tabellenkalkulation korrigieren, wieder importieren.

- **Erkennung nur über die ID:** Eine Zeile, deren ID im Register vorkommt, ist eine Änderung dieses Mitglieds. Hat sie keine Abweichung in den zugeordneten Feldern, ist sie „unverändert“ und schreibt nichts (auch `updated_at` bleibt). Zeilen ohne ID bleiben wie bisher: neu oder „bereits vorhanden“ über Name und Eintritt, nie geändert.
- **Unbekannte ID** (das Mitglied wurde gelöscht oder die Liste stammt aus einer anderen Installation): Die Zeile gilt wie eine Zeile ohne ID, wird also neu angelegt – mit **neuer** ID – oder über Name und Eintritt als „bereits vorhanden“ übersprungen. Die Vorschau zählt die neuen unter `unknown_id` und weist darauf hin, dass es auf Antrag gelöschte Personen sein können. Der Kern sperrt solche IDs nicht und merkt sich gelöschte Personen nicht (Entscheidung 2026-11-09); die Person, die importiert, entscheidet.
- **Ungültige ID:** Hat die Zelle nicht die Form der IDs des Kerns (UUID in Kleinbuchstaben), ist das ein Fehler (`invalid_id`). Dieselbe ID zweimal in der Datei ist `duplicate_in_file`.
- **Leere Zellen ändern nichts,** in keinem Feld. Der Import löscht nie einen Wert.
- **Überschrieben** werden nur zugeordnete Felder: Namen, Eintritt, Mitgliedsnummer und Kontaktdaten wie beim Bearbeiten in der Mitgliederliste (auch Groß- und Kleinschreibung zählt als Änderung; ein Eintritt nach dem Austritt ist `after_left`). Läge der Eintritt vor dem Geburtsdatum, ist das `before_birth`. Wer das Geburtsdatum nicht sehen darf (`core.members.birthdate`), kann bei eingeschalteter Angabe keinen Eintritt vorverlegen (`birth_date_hidden`), damit sich das Datum nicht durch Probieren finden lässt.
- **Austritt** (`left_on`, nur wenn zugeordnet):
  - Mitglied ohne Austritt → das Datum der Datei wird eingetragen, wie „Austritt eintragen“, auch ein künftiges.
  - Mitglied mit künftigem Austritt → ein anderes Datum ersetzt ihn. Zurücknehmen geht nur in der Mitgliederliste.
  - Mitglied mit wirksamem Austritt (bis heute) → jedes abweichende Datum ist ein Fehler (`already_left`, „Ein Austritt lässt sich nicht ändern; bei Rückkehr neu aufnehmen“).
  - `retention_expired` gilt auch hier; ein Austritt vor dem Eintritt ist `before_joined`.
- **Duplikate nach der Änderung:** Ergäbe eine Änderung Vorname, Nachname und Eintritt eines anderen Mitglieds oder einer neuen Zeile der Datei, ist die Zeile ein Fehler (`duplicate_member`). Zwei Mitglieder, die ihre Namen tauschen, sind kein Fehler.
- **Rechte beim Austritt:** Für jedes Mitglied mit neuem oder geändertem Austritt prüft der Kern vor dem Import dieselben Regeln wie bei „Austritt eintragen“: Wer die Rollen des zugehörigen Kontos nicht entziehen darf, bekommt `403 forbidden`; der Austritt der letzten Person, die den Verein wirksam verwaltet, ergibt `409 last_admin`. In beiden Fällen ändert der Import nichts. Nach dem Import wird das Konto ausgetretener Mitglieder wie sonst gesperrt (ab dem Austrittsdatum).

**Auf Antrag gelöschte Personen:** Nach einer Löschung auf Antrag (Art. 17 DSGVO) bleibt im Register keine Spur der Person. Steht sie noch in der Quelldatei, etwa in einer alten Liste oder einem früheren Export, zählt die Vorschau sie als „neu“ und der Import legt sie wieder an. Die Quelldatei ist deshalb vor dem Import um solche Personen zu bereinigen; der Assistent weist im Schritt „Datei wählen“ darauf hin.

## KI-Vorschlag

Passen die Überschriften nicht zu den Synonymen, kann der Assistent im Schritt „Zuordnung“ auf Knopfdruck einen Vorschlag des [KI-Gateways](datenschutz/ki.md) holen. Der Bereich erscheint nur, wenn ein Anbieter eingerichtet, die Aufgabe `import.mapping` freigegeben und der Schlüssel lesbar ist (`GET /suggestion` mit `available`). Ohne KI funktioniert alles wie bisher von Hand.

- **Hinweis:** „Es werden nur Spaltenüberschriften und die Form von höchstens 5 Beispielwerten an *Anbieter* (*Host*, *Land*) gesendet, keine Werte; Namen von Mitgliedern werden ersetzt.“ Ohne Namen des Anbieters steht dort der Host, bei `local` „eigenes Netz“; für ein Land außerhalb von EU/EWR folgt ein Satz dazu.
- **„Die erste Zeile enthält Spaltenüberschriften“** (ab Werk aus, nicht im Stand von „Später“ gespeichert): Ohne Haken geht jede Überschrift, die der Import nicht kennt, als Platzhalter hinaus. Mit Haken gehen Überschriften lesbar hinaus, solange die Zeile nicht nach Daten aussieht. Namen von Mitgliedern (auch ausgetretener), die in einer Überschrift stehen, ersetzt der Kern immer (`members.Service.NamesIn`).
- **„Vorschlag holen“:** Nur der Knopf löst einen Aufruf aus, während des Aufrufs ist er gesperrt. Der Vorschlag überschreibt nur die Felder, die er nennt, und nur mit Überschriften der Datei; diese Felder tragen „Vorschlag der KI“ (AI Act), bis sie geändert werden. Bestätigt wird wie sonst über „Weiter“, die Vorschau und den Import. Gespeichert wird nichts.
- **Fehler** lassen die Zuordnung unverändert und zeigen einen Text: nicht verfügbar (`409 ai_unavailable`), ausgelastet (`503 ai_busy`), keine Antwort in 60 Sekunden (`504 ai_timeout`), Fehler des Anbieters oder unbrauchbare oder zu große Antwort (`502 ai_failed`).

Der Kern sendet höchstens 5 Zeilen, und von ihnen nur die Form der Werte. Jeder Aufruf schreibt `ai.call` mit dem Benutzer als Auslöser ins Prüfprotokoll; Logs nennen bei Fehlern nur den Code. Eine frische Bestätigung braucht der Vorschlag nicht, weil er nichts speichert und die Pseudonymisierung Pflicht ist; der Import verlangt sie weiter.

## Abteilungen

Mit den Feldern `department` und `fee_type` trägt der Import Zugehörigkeiten zu [Abteilungen](abteilungen.md) ein, eine je Zeile:
- **Neues Mitglied** → Zugehörigkeit ab seinem Eintrittsdatum, mit der Beitragsart der Zeile (leer: ohne).
- **Vorhandenes Mitglied** (an seiner ID erkannt oder als „bereits vorhanden“) **ohne jede Zugehörigkeit zu dieser Abteilung**, auch keine beendete → ab seinem Eintrittsdatum nach dem Import. Sonst bleibt es unverändert; eine andere Beitragsart ändert der Import nicht.
- Die Vorschau zählt die Zeilen, die eine Zugehörigkeit anlegen („3 neue Abteilungszugehörigkeiten“); **Importieren** gibt es auch, wenn nur solche Zeilen etwas ändern.

Abteilungen und Beitragsarten legt der Import **nie** an. Fehler der Zeile: keine Abteilung mit diesem Namen oder Pfad (`unknown_department`), mehrere Abteilungen mit diesem Namen (`ambiguous_department`, dann hilft der Pfad), keine solche Beitragsart in der Abteilung oder eine Beitragsart ohne Abteilung (`unknown_fee_type`), Austritt am oder vor dem Eintrittstag, sodass die Zugehörigkeit nicht beginnen kann (`department_after_left`), eine Zeile ohne Kennung, deren Name und Eintritt mehrere Mitglieder im Register haben (`ambiguous_member`; der Import rät nicht, wem die Zugehörigkeit gehört – die Abteilung dann in der Mitgliederliste eintragen oder die Spalte „VereinOS-Kennung“ (in älteren Dateien „id“) ergänzen; waren alle Gleichnamigen schon einmal in der Abteilung, gibt es nichts einzutragen und keinen Fehler). Unabhängig von den Abteilungsspalten ist ein geänderter Eintritt nach dem Beginn einer Zugehörigkeit ein Fehler (`after_department_start`, Feld `joined_on`); die Transaktion fängt dasselbe über den Trigger aus Migration 0040 ab, falls sich zwischen Vorschau und Import etwas ändert.

Die Zugehörigkeiten schreibt der Import über dieselbe Dienstfunktion wie die API (`departments.Service.AddTx` über `changeMemberships`) in der Transaktion des Imports: Membership-Guard, Grenze von 50 Zugehörigkeiten je Mitglied und `member.department_add` im Prüfprotokoll gelten genauso; lehnt einer davon ab, wird der ganze Import zurückgerollt (`422 invalid_rows` bei einer Regel, die sich seit der Vorschau geändert hat). Der `digest` enthält die Kennungen der aufgelösten Abteilung und Beitragsart, nicht ihre Namen. Ohne den Dienst der Abteilungen (etwa in Tests) ist eine Zuordnung von `department` oder `fee_type` `400 invalid` mit `unknown`.

## Ganz oder gar nicht

Die Vorschau antwortet mit einem `digest`: SHA-256 über die Zuordnung, die Antworten (`options`), die eingeschalteten und die mit dem Import einzuschaltenden Angaben, die Namenswarnungen (je Name eine Prüfsumme über die Eintrittsdaten der Namensgleichen), die zugeordneten, getrimmten Werte aller Zeilen und für jedes an seiner ID erkannte Mitglied die ID und die Werte der zugeordneten Felder im Register (bei zugeordnetem `status` auch den Austritt). Ändert jemand zwischen Vorschau und Import ein erkanntes Mitglied oder löscht es, ergibt der Import `409 digest_mismatch`. Das gilt auch noch nach der Digest-Prüfung: Jede Änderung trägt die Registerwerte aus der Vorschau mit, und die Transaktion vergleicht sie mit dem frisch gelesenen Stand; weicht einer ab, bricht sie ohne Änderung ab. Der Import schickt Datei, Zuordnung und `digest` noch einmal; der Kern prüft alles neu und importiert nur, wenn der `digest` gleich ist (sonst `409 digest_mismatch`) und keine Zeile einen Fehler hat (sonst `422 invalid_rows`). So läuft genau das, was der Mensch in der Vorschau bestätigt hat ([Architektur](architektur.md), Abschnitt 5). Spalten ohne Feld und das Trennzeichen gehen nicht in den `digest` ein, solange die gelesenen Werte gleich bleiben.

`members.Service.Import` bekommt die neuen Mitglieder und die Änderungen (`ImportUpdate`, mit Kontaktdaten in `ImportMember.Details`). Vorher prüft es alle Werte noch einmal und lässt für jeden Austritt den `leaveGuard` laufen (Rechte, letzte Verwaltung). Dann läuft **eine Transaktion**: Sie liest das Register, wendet die Änderungen im Speicher an und prüft die Regeln oben noch einmal, überspringt vorhandene Personen, legt die übrigen mit ihrem Austrittsdatum an (`member.create`), schreibt die Änderungen (`member.update` mit `fields`), dann die Austritte (`member.leave`, beim Ersetzen mit `replaced=true`), alle mit dem Detail `source=import`, und zuletzt `import.members`. Den Austritt der letzten wirksamen Verwaltung fängt der Trigger aus Migration 0036 auch dann ab, wenn sich zwischen Prüfung und Transaktion etwas geändert hat. Schlägt irgendetwas fehl, wird alles zurückgerollt: kein Mitglied angelegt oder geändert, kein Eintrag. Nach dem Commit sperrt der Kern die Konten der Ausgetretenen wie nach „Austritt eintragen“; ein Fehler dabei wird nur geloggt und von der täglichen Bereinigung nachgeholt.

## API

Präfix `/api/v1/club-import`, jede Antwort `Cache-Control: no-store`. Alle Endpunkte dieses Abschnitts brauchen `core.members.write` (ohne Anmeldung `401 unauthenticated`, ohne Recht `403 forbidden`).

| Endpunkt | Antwort |
| --- | --- |
| `POST /members/preview` | `multipart/form-data` mit `file` (Pflicht), `mapping` (optional, JSON-Objekt Zielfeld → Spaltenüberschrift; leere Werte heißen „keine Spalte“; ohne `mapping` gilt der Vorschlag), `sep` (optional: `;`, `,`, Tab; leer oder fehlend = automatisch) und `sheet` (optional, Index des Tabellenblatts ab 0, Standard 0; [Blattauswahl](#blattauswahl)) und `options` (optional, JSON, höchstens 32 KiB: `enable` = Angaben, die der Import einschaltet, `joined_on`, `fill_postal`, `fill_phone`, `rows` = Zeile → `{"omit":true}` oder `{"joined_on":…}`, `{"distinct":true}` oder beides; [Rückfragen](#rückfragen)). `200` mit `format`, `sheets`, `sheet`, `sep`, `header`, `mapping`, `missing` (Pflichtfelder ohne Spalte; solange es welche gibt, prüft der Kern keine Zeile), `rows`, `new` (davon `unknown_id` mit unbekannter ID), `updated`, `unchanged`, `existing`, `invalid`, `omitted`, `disabled` (zugeordnete, ausgeschaltete Angaben mit Werten in Zeilen, die sie übernehmen würden), `enabling` (davon die, die der Import einschaltet), `without_contacts`, `existing_contacts` (davon Personen, die ohne Kennung schon im Register stehen), `existing_disabled` (deren ausgeschaltete Angaben), `contact_rows` (`line` und `name` der Zeilen aus `without_contacts`), `questions` (`joined_on`, `postal_code`, `phone`, je `null` oder `count` und bis zu 3 `examples`), `duplicates` (`line`, `group`, `name`, `joined_on`, `base_joined_on` = Eintritt vor den Antworten je Zeile, `details` = Feld → Zelle, wo sich die Zeilen der Gruppe unterscheiden, je höchstens 200 Zeichen, `shared`, `omitted`, `open`, `more` = eine bleibende Zeile derselben Person steht nicht in der Liste), `check_phones`, `name_warnings` (diese Listen und `contact_rows` höchstens 100, mit `…_truncated`), `name_matches` und `confirm_names` ([Bestätigung bekannter Namen](#bestätigung-bekannter-namen)), `number_hint`, `combined_address`, `errors` (je `line`, `field` – leer für die ganze Zeile –, `code`, `cells` der Zeile, je Zelle höchstens 200 Zeichen), `errors_truncated`, `changes` (höchstens 100, je `line`, `field`, `old`, `new`, je Wert höchstens 200 Zeichen), `changes_truncated`, `sample` (erste 5 Zeilen) und `digest`. Mit `enable` ohne `core.club.write`: `403 forbidden` mit `rights: ["core.club.write"]`, ebenso beim Import. |
| `POST /members` | Dasselbe mit `digest` und, wenn die Vorschau es verlangt, `confirm_names`. Nur in frisch bestätigter Sitzung (`403 reauth_required`, geprüft vor dem Lesen der Datei). `409 digest_mismatch`, `422 mapping_incomplete`, `422 invalid_rows`, danach `422 names_unconfirmed`, für einen Austritt `403 forbidden` oder `409 last_admin`, sonst `200 {"created":…, "updated":…, "skipped":…}` (`skipped` = bereits vorhandene und unveränderte Zeilen). Löscht den Stand des Assistenten. |
| `GET /suggestion` | `200 {"available":…, "recipient":…, "host":…, "country":…, "third_country":…}`; ohne verfügbaren KI-Vorschlag `available: false` und leere Angaben |
| `POST /members/suggestion` | `multipart/form-data` mit `file` (Pflicht), `sep` und `sheet` (wie oben) und `header_confirmed` (`true` oder leer, sonst `400 invalid`); andere Felder `400 invalid_body`. `200 {"mapping":{…}}` (Zielfeld → Spaltenüberschrift der Datei), gespeichert wird nichts. `409 ai_unavailable`, `503 ai_busy`, `504 ai_timeout`, `502 ai_failed` und die Fehler der Datei wie oben |
| `GET /wizard` | Der gespeicherte Stand des eigenen Kontos oder `null` (`200`) |
| `PUT /wizard` | Stand speichern: `{"step":0–3,"sep":"\|;\|,\|\t","sheet":0–63,"mapping":{…}}` (`sheet` darf fehlen und gilt dann als 0, so lesen sich auch ältere Stände), `200` mit dem Gespeicherten. Nur `application/json` (sonst `415`), höchstens 2 KB (sonst `400 too_large`), unbekannte Felder `400 invalid_body`, ungültige Werte `400 invalid` mit Feldcodes (`mapping.<feld>`: `unknown`, `invalid`, `repeated`; `sheet` außerhalb von 0–63: `unknown`). |
| `DELETE /wizard` | Stand löschen, `204` (auch ohne Stand) |

Fehler der Anfrage: kein `multipart/form-data` `415 unsupported_media_type`; ein unbekanntes Formularfeld `400 invalid_body`; ein Feld doppelt, `sep` unbekannt, `mapping` kein JSON-Objekt, eine Spalte, die es nicht gibt, oder eine Spalte für zwei Felder `400 invalid` mit Feldcodes; `options` mit unbekannten Feldern oder Angaben, ungültigen Daten, fremden Zeilen, einem eigenen Datum oder `distinct` für eine nicht doppelte Zeile, `distinct` zusammen mit `omit` oder ohne verbleibende Zeile einer Person `400 invalid` mit `fields.options: invalid`; ein Blatt, das die Datei nicht hat, `422 invalid_sheet` mit `fields.sheet`; eine Datei, die sich nicht lesen lässt, `422` mit Code (`empty_file`, `invalid_csv` mit `fields.line`, `invalid_xlsx`, `xlsx_too_large`, `invalid_ods`, `ods_too_large`, `duplicate_header` …). Die Vorschau einer XLSX- oder ODS-Datei antwortet mit `sep: ""`. Keine Antwort nennt abgelehnte Werte außer den Zellen fehlerhafter Zeilen und den Werten der Änderungen in der Vorschau; beide gehen nur an die Person, die importiert und die Daten ohnehin lesen darf (`no-store`), nie in Logs, Prüfprotokoll oder den Stand des Assistenten.

**Kein Dateisystem:** Der Kern liest das Formular Teil für Teil mit `MultipartReader`, nie mit `ParseMultipartForm`, das große Dateien in eine temporäre Datei schreibt. Die Datei liegt nur im Speicher der Anfrage (höchstens 2 MiB) und im Browser.

## Kommandozeile `vos import members`

Derselbe Import für Admins im Terminal, über dieselbe API und mit denselben Rechten ([Kommandozeile](cli.md)):

```sh
vos import members --file mitglieder.xlsx --dry-run          # nur Vorschau
vos import members --file liste.ods --sheet 2 --dry-run      # Vorschau des zweiten Tabellenblatts
vos import members --file mitglieder.csv --sep ';' --map family_name=Zuname --map status=
```

- `--file` (Pflicht, CSV, XLSX oder ODS) wird lokal gelesen; ist die Datei größer als 2 MiB, bricht `vos` ab, bevor etwas gesendet wird. `--sep` gilt nur für CSV.
- `--sheet N` wählt bei XLSX und ODS das Tabellenblatt, gezählt ab 1 wie in der Tabellenkalkulation (ohne `--sheet` das erste). Eine Zahl außerhalb von 1–64 oder `--sheet` bei einer Datei, die der Kern als CSV liest, ist ein Bedienfehler (Exit-Code 2, nichts gesendet); ein Blatt, das die Datei nicht hat, meldet der Kern. Hat die Datei mehrere Blätter, beginnt die Vorschau mit „Sheet N of M read; --sheet chooses another.“ – **nur Nummern, nie Blattnamen**, aus demselben Grund wie bei Zellinhalten.
- `vos` holt erst die Vorschau mit dem Vorschlag des Kerns. `--map feld=Spalte` (wiederholbar) setzt die Spalte eines Felds auf diesen Vorschlag, `--map feld=` entfernt sie; danach folgt eine zweite Vorschau mit der zusammengeführten Zuordnung. Ein unbekanntes Feld ist ein Bedienfehler (Exit-Code 2), eine Spalte, die es in der Datei nicht gibt, meldet der Kern.
- Auf stderr stehen die Zuordnung (Feld → Spalte), fehlende Pflichtfelder, die Zusammenfassung (Zeilen, neu – davon mit unbekannter ID –, geändert, unverändert, vorhanden, mit Fehlern), bei unbekannten IDs ein Hinweis, die Änderungen nur als „line N: field1, field2“ **ohne Werte** und die Fehler mit Zeile, Feld und Code, dazu je ein Hinweis, wenn eine Liste abgeschnitten ist. **Zellinhalte und Musterzeilen zeigt `vos` nie**, damit keine Namen im Verlauf des Terminals landen; Steuer- und Formatzeichen (etwa Bidi-Steuerzeichen) in Spaltenüberschriften ersetzt es durch `?`.
- Die [Rückfragen](#rückfragen) beantworten `--joined-on JJJJ-MM-TT`, `--fill-postal`, `--fill-phone`, `--row-date ZEILE=JJJJ-MM-TT`, `--distinct ZEILE` und `--omit ZEILE` (alle drei wiederholbar; `--distinct` gilt nur, wenn es jede verbleibende Zeile mit dem Namen und Eintritt bekommt, und verträgt sich mit `--row-date`). Ohne sie nennt `vos` auf stderr Anzahl und Zeilen und die passende Option, nie Werte; bei `namesake_in_register` nennt es die Zeilen und den Weg mit `--omit`. Hat der Verein Angaben aus der Datei ausgeschaltet, importiert `vos` nichts und nennt beide Wege (Exit-Code 1, auch mit `--dry-run`): `--enable FELD` (wiederholbar) schaltet sie mit dem Import ein, nur mit `core.club.write`; `--map FELD=` lässt sie weg.
- Verlangt die Vorschau die [Bestätigung bekannter Namen](#bestätigung-bekannter-namen), importiert `vos` nur mit `--confirm-names N` und genau dieser Zahl; ohne sie endet es mit Exit-Code 1 und nennt die Zahl, nie Namen, dazu für den Weg über den Export den Befehl `vos export members --columns id,given_name,family_name,joined_on --out members-export.csv`; die Spalten, die du ändern willst, etwa `email`, wenn der Verein sie eingeschaltet hat, hängst du an `--columns` an.
- `--dry-run` endet nach der Vorschau: Exit-Code 0 ohne Fehler, sonst 1. Ohne `--dry-run` importiert `vos` nur, wenn kein Pflichtfeld fehlt und keine Zeile einen Fehler hat (sonst Exit-Code 1, nichts geändert), und nur, wenn es neue oder geänderte Mitglieder oder neue Abteilungszugehörigkeiten gibt (auch nur Änderungen). Der Import schickt Datei, Zuordnung und `digest` der Vorschau; verlangt der Kern eine frische Bestätigung, fragt `vos` nach einem Code der Authenticator-App wie bei `vos export`. Eine zusätzliche Ja/Nein-Frage gibt es nicht: Die Vorschau zeigt `--dry-run`, die frische Bestätigung ist der zweite Schritt. Danach steht auf stdout „Imported: N created, U updated, M skipped …“. Legt der Import Abteilungszugehörigkeiten an, nennt die Vorschau ihre Zahl („Department memberships to add: N“) und die Ausgabe danach „Department memberships added: N.“; dann importiert `vos` auch, wenn sonst nichts neu oder geändert ist. Lehnt der Kern einen Austritt ab (`403 forbidden`, `409 last_admin`), sagt `vos` das und importiert nichts.
- Hat sich Datei oder Register seit der Vorschau geändert (`409 digest_mismatch`), sagt `vos` das und importiert nichts. Einen KI-Vorschlag gibt es in der Kommandozeile nicht.

## Prüfprotokoll und Logs

Ein Import schreibt in derselben Transaktion, wenn er Angaben einschaltet, `member.fields_set`, je neuem Mitglied `member.create` (Detail `fields` = die gesetzten Angaben, auch `email`), je geändertem `member.update` (Detail `fields` = die geänderten Felder mit Komma), je eingetragenem oder ersetztem Austritt `member.leave` (beim Ersetzen `replaced=true`), alle mit dem Detail `source=import`, und einmal `import.members` (Auslöser `user/<konto-id>`, kein Ziel, Details `count_created`, `count_updated`, `count_skipped` = vorhandene und unveränderte Zeilen, `count_omitted` = weggelassene Zeilen (nur, wenn es welche gibt), `columns` = die übernommenen Zielfelder mit Komma, `rows` = Zahl der Datenzeilen, `format` = `csv`, `xlsx` oder `ods`, `sheet` = Index des gelesenen Blatts ab 0, mit zugeordneter Abteilung `count_departments` = angelegte Zugehörigkeiten; diese stehen zusätzlich je als `member.department_add`). Nie Namen, Daten, alte oder neue Werte, Dateinamen oder Blattnamen. Vorschau und Assistenten-Stand schreiben nichts; der KI-Vorschlag schreibt nur `ai.call` des [KI-Gateways](datenschutz/ki.md). Siehe [Prüfprotokoll](datenschutz/pruefprotokoll.md).

Logs nennen nach einem Import nur die Zahlen, Format und Blattindex, bei Fehlern Methode, Pfad und einen Fehler ohne Werte und ohne IDs.

## Import in Module

Ein Modul kann Listen anmelden, die der Verein aus einer Tabelle übernimmt, etwa Hunde oder Nachweise ([Vertrag](../sdk/pflicht-endpunkte.md#import-von-listen-optional)). Der Kern liest die Datei, sucht die Mitglieder, prüft jede Zeile und ruft dann das Modul; das prüft noch einmal und legt alles an oder nichts. Vorhandene Einträge ändert es nie.

### Der Assistent für Listen

**Verwaltung → Import** fragt „Was willst du einlesen?“, sobald es mehr als eine Möglichkeit gibt: die Mitglieder (mit `core.members.write`) oder eine Liste eines Moduls. `?liste=mitglieder` öffnet den Mitgliederimport, `?modul=<id>&liste=<kind>` eine Liste. Kachel und Seite öffnen sich auch mit dem Recht einer einzigen Liste. Fehlt etwas (Leserecht, Erlaubnis, sichtbare Mitglieder), steht es vor der Dateiauswahl, mit dem, wer helfen kann.

1. **Datei** wählen, auf Wunsch vorher die Vorlage mit den passenden Überschriften herunterladen.
2. **Spalten** zuordnen, ohne KI, mit den Hilfetexten des Moduls.
3. **Das geht hinaus:** jede zugeordnete Spalte mit ihrem Feld, die Spalten eines Mitglieds zusammen, darunter, was hierbleibt. Textspalten sind markiert, mit dem Hinweis, dass darin keine Angaben zu Einsätzen oder gesuchten Personen stehen dürfen. Er erinnert, sperrt aber nicht. Erst der Knopf „An ‚{Modul}‘ schicken und prüfen“ schickt eine Anfrage mit `mapping`. Andere Datei, anderes Blatt und andere Zuordnung führen wieder hierher.
4. **Vorschau** mit Zahlen, Fehlern je Zeile und fünf Musterzeilen. „Einlesen“ gibt es nur ohne Fehler und wenn etwas neu ist.

**Später** merkt sich Schritt, Trennzeichen, Blatt und Zuordnung, nie die Datei. Beim Weitermachen setzt der Browser die gemerkten Spalten ein, soweit die Überschriften passen; hinaus geht auch dann nichts vor Schritt 3. Ist nach dem Speichern unklar, ob alles angekommen ist, auch weil die Verbindung des Browsers abriss, wiederholt der Assistent nichts von selbst, sondern bietet „Neu prüfen“ an. Bis eine Prüfung derselben Datei mit denselben Spalten es zeigt, sagt er nirgends, dass nichts gespeichert wurde, auch nicht, wenn „Neu prüfen“ scheitert. In der ersten Minute nach dem Speichern gelten Zeilen, die noch neu sind, nicht als Beweis: Der Kern kann noch dabei sein.

### Wer darf einlesen

| Nötig | Wofür | Sonst |
| --- | --- | --- |
| das Recht der Liste (`right` im Manifest) | jeder Aufruf | `403 forbidden` mit dem Recht in `rights` |
| `core.members.read`, für alle oder für Abteilungen | Vorschau und Speichern einer Liste mit Mitgliedsfeld | `403 forbidden` |
| die [Zustimmung](#zustimmung-für-mitglieder) für diese Liste | Vorschau und Speichern einer Liste mit Mitgliedsfeld | `409 consent_missing` |
| frisch bestätigte Sitzung | Speichern | `403 reauth_required` |

Der Kern prüft das bei jedem Aufruf, bevor er die Datei liest, und noch einmal unmittelbar vor jedem Aufruf des Moduls. Gäste und gesperrte Konten kommen nicht hinein (`401`). Das Modul erfährt von den Rechten der Person nur seine eigenen.

### Zustimmung für Mitglieder

Eine Liste mit einem Feld `type: member` gibt dem Modul für jedes Mitglied in der Tabelle eine Kennung. Bevor das zum ersten Mal geschieht, stimmt eine Person mit `core.modules.manage` in frisch bestätigter Sitzung zu. Das gilt auch für Module, die schon installiert waren, und für solche, die Mitglieder über ein anderes Recht kennen: Die Migration 0059 trägt nichts ein.

Den Text zeigt derselbe Dialog im Assistenten und auf der Seite des Moduls unter „Mitglieder beim Einlesen“; dort lässt sich die Erlaubnis auch zurücknehmen. Er lautet für ein Modul aus einem Katalog:

> „{Modul}“ von {Anbieter} bekommt beim Einlesen der Liste „{Liste}“ für jedes Mitglied in deiner Tabelle eine Kennung, dazu diese Angaben: {Felder}. Aus dem Feld {Mitgliedsfeld} gehen weder Name noch Mitgliedsnummer an das Modul. An der Kennung erkennt es das Mitglied wieder; andere Module bekommen eine andere. Löschst du ein Mitglied, meldet VereinOS das auch diesem Modul. Du kannst die Erlaubnis zurücknehmen; schon Eingelesenes bleibt im Modul.
>
> Häkchen: „Ich erlaube das für diese Liste.“

Englisch:

> When you import the list “{list}”, “{module}” by {publisher} receives an identifier for each member in your table, together with these details: {fields}. From the field {member field}, neither name nor membership number goes to the module. It recognises the member by the identifier; other modules receive a different one. If you delete a member, VereinOS tells this module as well. You can withdraw the permission; what has already been imported stays in the module.
>
> Checkbox: “I allow this for this list.”

Bei einem von Hand installierten Modul beginnt er mit „‚{Modul}‘ wurde von Hand am Server installiert. VereinOS kann nicht prüfen, woher es kommt. Es bekommt …“, bei unbekannter Herkunft mit „VereinOS kann nicht prüfen, woher ‚{Modul}‘ stammt. Es bekommt …“. In beiden Fällen steht kein Anbieter da, dafür „Erlaube das nur, wenn du weißt, woher das Modul kommt.“ Ohne Häkchen wird nichts gesendet. Hat sich inzwischen etwas geändert (`409`), zeigt der Dialog den neuen Text und wartet auf ein neues Häkchen.

- **Genau eine Liste** eines Moduls eines Anbieters und einer [Herkunft](modul-faehigkeiten.md#herkunft). `shown_sha256` hält fest, was der Text nennt: Schlüssel, Name und Recht der Liste, dazu Schlüssel, Name und Art aller Felder.
- **Update:** Ändert es etwas davon, gilt die Zustimmung nicht mehr (`changed`), und der nächste Import wartet auf eine neue. Andere Updates lassen sie bestehen. Das Ja zum Update ersetzt sie nicht. Solange ein Update oder Zurücksetzen nicht abgeschlossen ist, gilt sie nur, wenn sie auch zur neuen Version passt; beim Zurücksetzen gilt sie so lange nicht.
- **Anderer Anbieter** oder **entferntes Modul:** Die Zustimmung wird gelöscht.
- **Andere Herkunft:** Ein von Hand installiertes Modul nennt denselben Anbieter wie das aus dem Katalog von VereinOS, erbt dessen Zustimmung aber nie. Eine Zustimmung zählt nur für die Herkunft, für die sie gegeben wurde, oder wenn das Modul inzwischen geprüft aus dem Katalog kommt. Meldet der Supervisor ein Modul als von Hand installiert oder ungeprüft, löscht der Kern unpassende Zustimmungen beim [Abgleich](modul-faehigkeiten.md#wechsel-der-herkunft); schon vorher gelten sie nicht. Nennt er gar keine Herkunft, bleibt die Zeile stehen. Das Ja für ein von Hand installiertes Modul gilt auch für ein anderes von Hand installiertes mit gleicher Kennung und gleicher Liste; so ein Austausch braucht Zugang zum Server, und VereinOS kann die Herkunft dann nicht prüfen.
- **Jedes Mal bestätigt:** Vor jeder Vorschau und jedem Speichern fragt der Kern den Supervisor, von welchem Anbieter und woher das installierte Modul stammt. Nur wenn beides zur Zustimmung passt, geht etwas hinaus. Passt es nicht oder antwortet der Supervisor nicht (Zeitlimit 15 Sekunden), gilt die Zustimmung nicht und erscheint überall als `missing`; antwortet er wieder und passt beides, gilt sie wieder. Seine Angabe ist in der Regel höchstens 10 Sekunden alt, auf einem langsamen Server bis rund 22: Er hält eine Antwort 10 Sekunden vor, und sie zusammenzustellen darf 12 Sekunden dauern. So lange kann nach einem Austausch auf dem Server noch die alte Angabe gelten.
- **Nach einer Wiederherstellung** aus einem Backup gelten die Zustimmungen von damals wieder, auch solche, die seitdem zurückgenommen wurden: Prüfe sie und nimm sie bei Bedarf erneut zurück.
- **Zurücknehmen** wirkt ab dem nächsten Aufruf des Moduls. Was schon dort ist, bleibt.
- **Nur im Browser:** nicht über `vos`, Umzug oder Transport. Ein Modul, das der Supervisor nicht kennt (nur mit `vos-core oidc-client set` eingerichtet), kann keine bekommen, weil seine Herkunft unbekannt ist.

Die Endpunkte stehen unter [Supervisor, Verwaltung im Kern](supervisor-schnittstelle.md#zustimmung-für-import-listen).

### Mitglieder finden

Ein Mitgliedsfeld hat vier Ziele in der Zuordnung: `<feld>.number`, `<feld>.name` (ganzer Name), `<feld>.given_name` und `<feld>.family_name`. Ist es Pflicht, genügt die Nummer, der ganze Name oder beide Namensspalten. Ist nur eine der beiden zugeordnet, nennt `missing` die andere, auch bei freiwilligen Feldern. Ganzer Name und Namensspalten zugleich ergeben `400 invalid`. Das Modul erfährt davon nichts: Es bekommt in jedem Fall nur die Kennung unter `<feld>`.

- Steht eine Mitgliedsnummer in der Zeile, zählt nur sie. Eine unbekannte Nummer ist ein Fehler, auch wenn der Name passt. Passt der Name nicht zur Nummer, gibt es den Hinweis `name_differs`; er sperrt nicht.
- Ohne Nummer zählt der Name als „Vorname Nachname“ oder „Nachname, Vorname“. Groß- und Kleinschreibung und doppelte Leerzeichen sind egal, ähnliche Namen gelten nie.
- Bei zwei Namensspalten müssen Vorname und Nachname je für sich passen; der Kern klebt sie nicht zusammen. „Anna Maria | Schmidt“ findet deshalb „Anna | Maria Schmidt“ nicht. Ist in einer Zeile ohne Nummer nur ein Teil gefüllt, ist das `required` am leeren Teil.
- Ausgetretene Mitglieder findet der Import nicht.
- Wer Mitglieder nur in seinen Abteilungen lesen darf, findet nur dort welche. Für jemanden in einer anderen Abteilung lautet die Antwort wie für jemanden, den es nicht gibt.
- Sind Mitgliedsnummern im Verein ausgeschaltet, schlägt der Kern keine Spalte dafür vor.
- Vorschläge: Zuerst zählen die Namen aus dem Manifest, dann „{Feldname} Vorname“, „{Feldname} Nachname“ und „{Feldname} Mitgliedsnummer“ (de und en). Hat die Liste genau ein Mitgliedsfeld, auch „Vorname“, „Nachname“ und „Mitgliedsnummer“ allein, und „Name“ neben „Vorname“ gilt als Nachname, wenn kein anderes Feld „Name“ beansprucht.

Zeilenfehler des Kerns: `required`, `invalid_date`, `too_long`, `member_not_found`, `member_ambiguous`, `duplicate_row` (gleiches eindeutiges Merkmal weiter oben). Fehler des Moduls haben den Code `module` und seinen Text in `message`.

### Was an das Modul geht

Ohne `mapping` in der Anfrage ruft der Kern das Modul nie: Erst muss die Person die Zuordnung gesehen und bestätigt haben. Danach gehen nur die zugeordneten Spalten der fehlerfreien Zeilen hinaus, dazu ihre Zeilennummern, die Kennung der importierenden Person bei diesem Modul und ihre Rechte dort. Aus einem Mitgliedsfeld wird das Pseudonym, das das Modul auch bei Löschung und Auskunft bekommt. Eine zugeordnete Freitextspalte geht mit, wie sie ist, auch wenn Namen darin stehen.

Nur eine Funktion im Kern bildet diese Pseudonyme und ruft das Modul (`callModule` in `core/internal/clubimport/modulecall.go`, gesichert durch `TestOneWayToModule`). Unmittelbar davor fragt sie den Supervisor nach Anbieter und Herkunft und liest die Zustimmung aus der Datenbank; ein Fehler heißt nein.

### Speichern

Der Kern liest und prüft die Datei neu und vergleicht den `digest` der Vorschau (Datei, Zuordnung, Liste, gefundene Mitglieder, `state` des Moduls). Dann prüft eine Transaktion noch einmal Rechte, Zustimmung, Manifest und alle gefundenen Mitglieder, schreibt `import.module_started` und sperrt das Modul. Scheitert etwas davon, wird nichts gesendet. Schließt jemand den Browser, läuft das Speichern zu Ende.

| Antwort | Bedeutung |
| --- | --- |
| `200 {"created":…,"existing":…}` | gespeichert; der Stand für „Später“ ist gelöscht |
| `409 changed` | Datei, Liste, Mitglieder oder Modulstand haben sich geändert; nichts gespeichert, neue Vorschau nötig |
| `409 busy` | in dieses Modul wird gerade gespeichert, oder es laufen schon 4 Vorschauen und Speichervorgänge für Listen; beides gilt auch für die Vorschau; kurz warten |
| `502 module_unavailable` | Modul nicht erreicht, nichts gespeichert |
| `504 unclear` | Ausgang unklar. Der Kern sendet nie von selbst noch einmal. Eine neue Vorschau zeigt, was schon da ist, sobald die Sperre endet |

**Sperre:** Solange ein Speichern läuft, nimmt der Kern kein zweites für dieses Modul an und ruft dessen `/vos/erase` nicht auf; [Löschungen](datenschutz/loeschung.md#ablauf) warten. Nach einem klaren Ergebnis endet sie sofort, sonst 40 Sekunden nach dem Beginn; dann laufen wartende Löschungen gleich an. Der laufende Kern misst die Zeit selbst: Wird die Uhr des Servers umgestellt, endet die Sperre weder früher noch später. Sie steht auch in der Datenbank. Nach einem Neustart gilt, was davon übrig ist, höchstens 40 Sekunden ab dem Start. Grenze: Geht die Uhr beim Neustart um mehr als diesen Rest vor, gilt sie als abgelaufen.

### API für Listen

Präfix `/api/v1/club-import`, `no-store`.

| Endpunkt | Antwort |
| --- | --- |
| `GET /access` | `{"lists": true}`, wenn die Person das Recht einer Liste hat; sonst `false`. Fragt den Supervisor nie |
| `GET /lists` | `{"lists":[…]}`: die Listen laufender Module, deren Recht die Person hat, mit `module`, `module_name`, `kind`, `name`, `description`, `right`, `after`, `unique`, `fields` (je `key`, `name`, `description`, `type`, `required`, `max_length`, `targets` = Schlüssel für `mapping`). `blocked` nennt, was vor dem Hochladen fehlt, und das Recht, mit dem jemand helfen kann, nie eine Person: `members_read_missing` (`core.roles.write`), `consent_missing` (`core.modules.manage`). Bei einem Mitgliedsfeld dazu `members`: `can_consent` (die Person darf selbst zustimmen), `consent` (`missing`, `given`, `changed`; `missing` auch, solange der Supervisor Anbieter und Herkunft nicht bestätigt), `numbers` (Mitgliedsnummern eingeschaltet), `visible` (sieht mindestens ein Mitglied; `null` ohne `core.members.read`) |
| `POST /lists/{module}/{kind}/preview` | `multipart/form-data` mit `file`, `sep`, `sheet` wie oben und `mapping` (höchstens 32 KiB). Ohne `mapping` nur Kopfzeile, Vorschlag, `missing` und Muster. Mit `mapping` und ohne fehlende Pflichtfelder `checked: true`, `new`, `existing`, `failed`, `errors` (je `line`, `field`, `code`, `value`, `message`; höchstens 500, sonst `errors_truncated`), `warnings` (höchstens 100) und `sample` (5 Zeilen, in `members` der Name des gefundenen Mitglieds je Feld). Ohne Fehler `state` und `digest`. `422 too_large_for_module`, wenn die Anfrage an das Modul größer als 4 MiB wäre; `502 module_unavailable`. Mit `mapping` ergibt sie `409 busy`, solange in dieses Modul gespeichert wird: Zeilen, die dann noch neu sind, beweisen nichts. Das Modul wird nicht gefragt |
| `POST /lists/{module}/{kind}` | Speichern: dasselbe mit `mapping`, `digest` und `state` der Vorschau, alle Pflicht (sonst `400 invalid`) |
| `GET /lists/{module}/{kind}/template?lang=de` oder `en` | XLSX nur mit Überschriften, alle Spalten als Text, damit führende Nullen bleiben; ein Mitgliedsfeld wird zu Mitgliedsnummer (wenn eingeschaltet), Vorname und Nachname. Wären das mehr als die 50 Spalten, die der Import liest, steht für jedes Mitgliedsfeld der ganze Name in einer Spalte, reicht auch das nicht, ohne Mitgliedsnummer. Es genügt das Recht der Liste |
| `GET`, `PUT`, `DELETE /lists/{module}/{kind}/wizard` | Stand für „Später“ je Konto und Liste, wie `/wizard`, `step` 0–3, höchstens 8 KB. Es genügt das Recht der Liste, auch solange die Liste gesperrt ist: Der Stand enthält weder Datei noch Zeilen und erreicht das Modul nicht |

Eine Liste, die es nicht gibt oder deren Modul nicht läuft, ergibt `404 not_found`.

**Protokoll:** `import.module_started` vor dem Senden, `import.module` danach mit dem Ausgang ([Prüfprotokoll](datenschutz/pruefprotokoll.md)). Die Vorschau schreibt nichts. Logs nennen Modul, Liste, Ausgang, Anzahlen und HTTP-Status, nie Zellen, Namen, Kennungen oder Texte des Moduls.

## Technik

Datei-Leser `sdk/vostable`, auch für Module (CSV-Leser `csv.go` mit Tabelle für Windows-1252, XLSX-Leser `xlsx.go` und ODS-Leser `ods.go` nur mit `archive/zip` und `encoding/xml` samt Fuzz-Tests `FuzzReadXLSX` und `FuzzReadODS`, die in `./scripts/check` je 10 s laufen, und mit LibreOffice gespeicherten Testdateien mit erfundenen Daten in `testdata/` (`mitglieder-libreoffice.xlsx` und dieselbe Liste mit `soffice --convert-to ods` als `.ods`)). Paket `core/internal/clubimport` (Zielfelder und Vorschlag `targets.go`, Prüfung `clubimport.go`, Antworten und Kontaktdaten `answers.go`, KI-Vorschlag `suggest.go` mit der Schnittstelle `Suggester`, Assistenten-Stand `wizard.go`, API `http.go`, Schreibtisch-Quelle `desk.go`; für Module Prüfung `lists.go`, Vorschläge und Vorlage `lists_columns.go`, Aufruf `modulecall.go`, Stand `lists_wizard.go`, API `lists_http.go`), Zustimmung und Sperre in `core/internal/importgate` (Migration `0059_module_imports.sql`), XLSX-Schreiber für Vorlage und [Export](export.md) in `core/internal/xlsx`, Verdrahtung samt Adapter `aiSuggester` auf das KI-Gateway in `core/cmd/vos-core/clubimport_wiring.go`, `members.Service.Import`, `CheckImport`, `DiffImport`, `ImportRegister`, `NamesIn` in `core/internal/members/import.go`, Tabelle `import_wizard` (Migration `0034_import_wizard.sql`), Oberfläche `web/app/src/pages/admin-import.tsx` mit den Bausteinen in `components/club-import/` (Datei, Zuordnung, Rückfragen, Vorschau) und `lib/club-import.ts`, Auswahl und Listen in `pages/import.tsx`, `components/list-import/` und `lib/list-import.ts`, Kommandozeile `core/cmd/vos/import.go`. Nur Go-Standardbibliothek (`encoding/csv`, `archive/zip`, `encoding/xml`, `mime/multipart`, `crypto/sha256`), kein neues Recht, keine neue Abhängigkeit und keine Migration für das Aktualisieren (die Spalte `id` gibt es, ein neuer Schlüssel ist nicht nötig).

## Später

- **Import in Module** (Issue 37): Beispielmodul mit einer Liste, führende Nullen bei Mitgliedsnummern ergänzen, KI-Zuordnung, Kommandozeile; Bausteine nach `web/ui`. Die Verwaltung sieht auf dem Schreibtisch nicht, dass jemand auf eine Erlaubnis wartet; die Person muss sie ansprechen.
- **Kommandozeile:** KI-Vorschlag in `vos import members` (`--suggest` mit Rückfrage zur Kopfzeile) und Zuordnung als Datei speichern und wiederverwenden (`--save-mapping`, `--mapping datei.json`).
- **Weitere Datenarten** (Rollen, Kontakte, Kalender), je mit Zweck, Löschfrist und Zielmodell; eigenes Recht „KI nutzen“.
- **Blätter:** Ist das erste Blatt leer oder kaputt, schlägt im Assistenten schon die erste Vorschau fehl und die Blattauswahl erscheint nicht; die Fehlermeldung nennt dann bei XLSX und ODS den Ausweg (`vos import members --sheet` oder das Blatt nach vorn schieben). Eine Blattauswahl ohne gelungene Vorschau fehlt noch. Mehrere Blätter in einem Import zusammenführen und Flat-ODS (`.fods`) sind nicht vorgesehen.

Bewusst nicht: Erkennung über Name und Eintritt oder über die Mitgliedsnummer für Änderungen, Geburtsdatum und Bankdaten, Zurücknehmen eines Austritts und Löschen von Mitgliedern, die in der Datei fehlen.
