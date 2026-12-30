# Verarbeitungsverzeichnis: Import der Mitgliederliste (Kern)

**Zweck:** Vorstand und Verwaltung übernehmen eine bestehende Mitgliederliste aus einer CSV-, XLSX- oder ODS-Datei (Excel, LibreOffice, OpenJVerein, Export von VereinOS), bei mehreren Tabellenblättern aus dem gewählten, im Browser oder mit `vos import members`, in das [Mitgliederverzeichnis](mitgliederverzeichnis.md), statt jedes Mitglied einzeln anzulegen. Der Assistent kann seinen Stand für „Später“ merken, damit das Konto dort weitermacht. Bedienung und Regeln: [Import](../import.md).

**Betroffene:** die Personen in der Datei; für den Assistenten-Stand Personen mit einem Konto und dem Recht `core.members.write`.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Die hochgeladene Datei mit allen ihren Spalten und Tabellenblättern | Prüfen (Vorschau) und Übernehmen der zugeordneten Spalten des gewählten Blatts | **Im Kern nicht gespeichert:** Sie liegt nur im Speicher der einen Anfrage (höchstens 2 MiB) und ist danach weg; kein Temp-File, kein Cache (`Cache-Control: no-store`). Die Vorschau gibt nur die Zellen fehlerhafter Zeilen (höchstens 100 Fehler), 5 Musterzeilen und die Namen der Tabellenblätter (die personenbezogen sein können, etwa „Familie Müller“) an den Browser zurück; Blattnamen gehen nie an die KI, in Logs, ins Prüfprotokoll, in den Assistenten-Stand oder in die Ausgabe von `vos`. Die Datei selbst bleibt beim Absender. |
| Übernommene und geänderte Mitglieder: Vorname, Nachname, Eintritts- und Austrittsdatum; soweit im Verein eingeschaltet und zugeordnet Mitgliedsnummer, E-Mail, Telefon, Straße, Postleitzahl, Ort, Land | Mitgliederverwaltung; je Angabe wie unter [Angaben zu Mitgliedern](mitglieder-angaben.md) | Wie jedes Mitglied im [Mitgliederverzeichnis](mitgliederverzeichnis.md): bis zum Ablauf der Löschfrist nach dem Austritt. Personen, deren Frist schon abgelaufen ist, lehnt der Import ab (`retention_expired`). Schaltet der Verein eine Angabe aus, löscht der Kern sie sofort. Nicht zugeordnete Spalten (etwa Geburtsdatum oder Bankdaten) und ausgeschaltete Angaben werden nie übernommen. |
| Antworten auf die Rückfragen (`options`: Angaben einschalten, Datum für alle, Nullen ergänzen, je Zeile eigenes Datum, „verschiedene Personen“ (`distinct`) oder weglassen), die Bestätigung bekannter Namen (`confirm_names`, nur eine Zahl) und die Hinweise dazu (Beispiele für Postleitzahl und Telefon, doppelte Zeilen mit den Angaben, in denen sie sich unterscheiden, Namen mit anderem Eintrittsdatum im Register, Zeilen und Namen der Personen, deren Kontaktdaten nicht übernommen werden, Telefonnummern zum Prüfen) | Fehlendes ergänzen und Fehler der Tabellenkalkulation erkennen, bevor Personen doppelt oder mit falschen Daten angelegt werden | **Im Kern nicht gespeichert:** nur im Speicher der Anfrage und im Browser der Person, die importiert (`no-store`; höchstens 3 Beispiele, Listen höchstens 100 Einträge). Nie in Logs, Prüfprotokoll oder Assistenten-Stand, nie an die KI. |
| ID der Mitglieder aus der Datei (Spalte „VereinOS-Kennung“ eines Exports, in älteren Dateien „id“) und die bisherigen Werte der erkannten Mitglieder | Abgleich mit dem Register: welche Zeile welches Mitglied ändert, und die Änderungen (bisher → neu) in der Vorschau | **Im Kern nicht gespeichert:** Die ID dient nur zum Abgleich im Speicher der Anfrage und wird nie als ID übernommen; neue Mitglieder bekommen eine neue. Die bisherigen und neuen Werte gehen nur an den Browser der Person, die importiert (`no-store`, höchstens 100 Änderungen), nie in Logs, Prüfprotokoll oder Assistenten-Stand. Keine neue Datenart, keine neue Frist, keine Sperrliste gelöschter Personen. |
| Nur auf Knopfdruck „Vorschlag holen“: Spaltenüberschriften und die Form von höchstens 5 Zeilen, pseudonymisiert; dazu im Speicher die Namen von Mitgliedern, die in einer Überschrift stehen (`members.Service.NamesIn`) | Vorschlag der Zuordnung durch das [KI-Gateway](ki.md) | **Im Kern nicht gespeichert:** Die Namen dienen nur der Pseudonymisierung im Speicher der Anfrage und werden nie gesendet, geloggt oder gespeichert. Was an den Anbieter geht und wie lange er es hält, regelt die Einrichtung des KI-Gateways. |
| Assistenten-Stand (Tabelle `import_wizard`, Migration `0034_import_wizard.sql`): Konto-Kennung, Schritt, Trennzeichen, Nummer des Tabellenblatts (nie sein Name), Zuordnung Zielfeld → Spaltenüberschrift, Zeitpunkt der letzten Speicherung | Den Assistenten fortsetzen („Später“) und auf dem Schreibtisch daran erinnern | **90 Tage** nach der letzten Speicherung; ältere Stände löscht der Kern beim Lesen und mit der Bereinigung, die bei jedem Start und dann täglich läuft. **Sofort** nach dem Import, mit „Jetzt nicht“ und mit dem Konto (Fremdschlüssel mit `ON DELETE CASCADE`). |

Der Assistenten-Stand enthält keine Datei, keine Namen und keine Kennungen von Mitgliedern, nur Feldschlüssel und Spaltenüberschriften (je höchstens 100 Zeichen, zusammen höchstens 2 KB). Personenbezogen ist er nur, weil er einem Konto gehört.

**Datensparsamkeit:** Übernommen werden nur die Felder des Registers, jedes nur aus der Spalte, die die Person ausdrücklich zuordnet; alles andere in der Datei bleibt außen vor. Kontaktdaten nimmt der Import nur an, wenn der Verein die Angabe eingeschaltet hat; der Assistent fragt danach mit Zweck und Löschfrist, einschalten darf nur, wer den Verein einrichten darf (`core.club.write`), und es geschieht erst mit dem Import, in derselben Transaktion: Wer vorher abbricht, hat nichts eingeschaltet. Bereits über die Löschfrist hinaus ausgetretene Personen werden abgewiesen. Vorhandene Mitglieder werden nur geändert, wenn ihre Zeile ihre ID aus dem Register trägt, und nur in den zugeordneten Feldern; über Name und Eintritt wird nie ein Mitglied geändert, damit keine falsche Zuordnung fremde Daten überschreibt. Ein wirksamer Austritt lässt sich nicht ändern, ein künftiger nicht zurücknehmen. Eine leere Zelle ändert nichts, der Import löscht nie einen Wert. Doppelte Mitgliedsnummern meldet er ohne Namen der anderen Person. Dass ein Eintritt vor dem Geburtsdatum läge, erfährt nur, wer das Geburtsdatum sehen darf; für andere ist jeder frühere Eintritt gleich abgelehnt.

**Löschung auf Antrag (Art. 17):** Der Kern merkt sich gelöschte Personen nicht, auch nicht als Kennung. Eine alte Liste, die eine auf Antrag gelöschte Person noch enthält, würde sie beim Import wieder anlegen. Wer importiert, muss die Quelldatei vorher um solche Personen bereinigen; der Assistent weist im ersten Schritt darauf hin. Trägt die Zeile eine ID, die das Register nicht kennt, zählt die Vorschau sie eigens („mit unbekannter ID“) und weist darauf hin, dass es auf Antrag gelöschte Personen sein können; eine Sperre gibt es bewusst nicht (Entscheidung 2026-11-09), die Person, die importiert, entscheidet.

**Zugriff:** nur mit `core.members.write`, das auch das Anlegen und Ändern einzelner Mitglieder erlaubt, und für den Import selbst mit einer frisch bestätigten Sitzung (zweiter Faktor), weil viele Datensätze auf einmal entstehen oder sich ändern. Austritte prüft der Kern wie bei „Austritt eintragen“ (`leaveGuard`): keine Rechteausweitung über den Import, immer mindestens eine wirksame Verwaltung. Am Import der Mitgliederliste sind Module nicht beteiligt.

**Prüfprotokoll:** Schaltet der Import Angaben ein, `member.fields_set` (nur Feldnamen). Je übernommenem Mitglied `member.create` (mit den Namen der gesetzten Angaben in `fields`), je geändertem `member.update` (nur die Feldnamen in `fields`), je eingetragenem oder ersetztem Austritt `member.leave`, alle mit dem Detail `source=import`, einmal `import.members` (Auslöser `user/<konto-id>`, Details `count_created`, `count_updated`, `count_skipped`, `count_omitted`, `columns`, `rows`, `format`, `sheet`), in derselben Transaktion wie der Import. Nie Namen, Daten, alte oder neue Werte, Dateinamen oder Blattnamen. Vorschau und Assistenten-Stand schreiben nichts; der KI-Vorschlag schreibt nur `ai.call` des [KI-Gateways](ki.md). Siehe [Prüfprotokoll](pruefprotokoll.md).

**Logs:** nur Zahlen, Feldnamen, Format, Blattindex und Fehlercodes; keine Namen, keine Daten, keine IDs aus der Datei, keine Dateinamen, keine Blattnamen, keine Inhalte des Assistenten-Stands.

**Empfänger:** keine. Die Vorschau sieht nur die Person, die importiert; den Stand sieht nur das Konto selbst.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliederverwaltung nach der Satzung) für den Import, Art. 6 Abs. 1 lit. f DSGVO für den Assistenten-Stand.

**Auskunft (Art. 15):** `GET /api/v1/club-import/wizard` zeigt dem Konto seinen Stand; die [DSGVO-Auskunft](auskunft.md) enthält ihn in `core/desk.json` unter `import_wizard` (Stand und Zeitpunkt), auch einen, der wegen seines Alters beim nächsten Lesen gelöscht würde. Eintrag im Verarbeitungsverzeichnis des Kerns: `import_wizard` in `records.Core`. Importierte Mitglieder erscheinen in der Auskunft wie alle anderen.

## Import in Listen von Modulen

**Zweck:** Eine Tabelle des Vereins in die Liste eines Moduls übernehmen ([Import in Module](../import.md#import-in-module)).

**Betroffene:** die Personen in der Tabelle, die importierende Person und die Person, die zustimmt.

| Daten | Zweck | Frist |
| --- | --- | --- |
| Die hochgeladene Datei und ihre Zeilen | Prüfen und Weitergeben der zugeordneten Spalten | **Im Kern nicht gespeichert:** nur im Speicher der Anfrage. Der Browser bekommt höchstens 500 Fehler und 100 Hinweise mit dem Inhalt der betroffenen Zelle, 5 Musterzeilen und den Namen der darin gefundenen Mitglieder (`no-store`) |
| Name und Mitgliedsnummer der Mitglieder im Register | Mitglieder der Tabelle finden, nur im Bereich, den die Person lesen darf | Nur im Speicher der Anfrage |
| Zustimmung (Tabelle `module_import_consents`): Modul, Liste, Anbieter, Herkunft des Moduls, Prüfsumme des Gezeigten, Zeitpunkt, Konto | Kennungen von Mitgliedern nur nach einem Ja weitergeben und das nachweisen | Bis zum Zurücknehmen, zum Entfernen des Moduls oder zum Wechsel des Anbieters oder der Herkunft |
| Stand für „Später“ (Tabelle `import_list_wizard`): Konto, Modul, Liste, Schritt, Trennzeichen, Nummer des Blatts, Zuordnung | Den Assistenten fortsetzen und auf dem eigenen Schreibtisch daran erinnern | **90 Tage** nach der letzten Speicherung; sofort nach dem Import, mit „Jetzt nicht“, mit dem Konto und mit dem Modul |
| Sperre (Tabelle `module_import_saves`): Modul, Zeitpunkt | Kein zweites Speichern und keine Löschung während eines Speicherns | Höchstens 40 Sekunden gültig, nach einem Neustart höchstens 40 Sekunden ab dem Start, danach mit der nächsten Bereinigung gelöscht; kein Personenbezug |

**Empfänger:** das Modul, dem die Liste gehört, und nur nach bestätigter Zuordnung: Der Assistent nennt im Schritt „Das geht hinaus“ jede Spalte, bevor er sie mit dem Knopf dort zum ersten Mal schickt, auch wenn die Zuordnung von „Später“ stammt. Es bekommt die zugeordneten Spalten, Zeilennummern, die paarweise Kennung und die Modulrechte der importierenden Person und statt Name und Nummer das Pseudonym des Mitglieds. Andere Module bekommen ein anderes Pseudonym. Freitextspalten können Namen enthalten; sie gehen mit, wenn die Person sie zuordnet; der Assistent markiert sie und weist darauf hin, dass darin keine Angaben zu Einsätzen oder gesuchten Personen stehen dürfen. Was das Modul speichert und wie lange, steht in seinem Beitrag zum Verarbeitungsverzeichnis.

**Wiederherstellung:** Ein zurückgespieltes Backup bringt auch Zustimmungen zurück, die seitdem zurückgenommen wurden. Die Verwaltung prüft sie danach und nimmt sie bei Bedarf erneut zurück.

**Rechtsgrundlage:** die des Moduls für seine Daten; für Einlesen, Zustimmung und Stand Art. 6 Abs. 1 lit. f DSGVO.

**Ausforschen:** Ohne `core.members.read` kommt niemand bis zur Suche. Wer nur Abteilungen lesen darf, bekommt für ein Mitglied in einer anderen Abteilung dieselbe Antwort wie für eine unbekannte Person.

**Löschung:** Ein Mitglied, das vor dem Senden gelöscht wurde, geht nicht mehr hinaus. Eine Löschung während des Speicherns erreicht das Modul danach ([Löschung](loeschung.md#ablauf)).

**Im Browser:** Datei, Zellen und Fehler stehen nur im Speicher der Seite, nicht in Adresse, `localStorage` oder Logs.

**Auskunft:** der Stand für „Später“ in `core/desk.json` unter `import_list_wizards`. Die Zustimmung erscheint über den Eintrag im Prüfprotokoll. Verarbeitungsverzeichnis: `import_list_wizard`, `module_import_consents` und `module_import` in `records.Core`.

**Grenzen:** Der Kern kann nicht prüfen, was in einem Feld steht, und nicht, ob ein Modul wirklich alles oder nichts speichert. Listen für Einsätze und Daten gesuchter Personen sind nicht erlaubt; das ist eine Regel für Module, keine Sperre.
