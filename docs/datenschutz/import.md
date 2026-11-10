# Verarbeitungsverzeichnis: Import der Mitgliederliste (Kern)

**Zweck:** Vorstand und Verwaltung übernehmen eine bestehende Mitgliederliste aus einer CSV- oder XLSX-Datei (Excel, LibreOffice, OpenJVerein, Export von VereinOS), im Browser oder mit `vos import members`, in das [Mitgliederverzeichnis](mitgliederverzeichnis.md), statt jedes Mitglied einzeln anzulegen. Der Assistent kann seinen Stand für „Später“ merken, damit das Konto dort weitermacht. Bedienung und Regeln: [Import](../import.md).

**Betroffene:** die Personen in der Datei; für den Assistenten-Stand Personen mit einem Konto und dem Recht `core.members.write`.

**Datenarten:**

| Daten | Zweck | Frist |
| --- | --- | --- |
| Die hochgeladene Datei mit allen ihren Spalten | Prüfen (Vorschau) und Übernehmen der zugeordneten Spalten | **Im Kern nicht gespeichert:** Sie liegt nur im Speicher der einen Anfrage (höchstens 2 MiB) und ist danach weg; kein Temp-File, kein Cache (`Cache-Control: no-store`). Die Vorschau gibt nur die Zellen fehlerhafter Zeilen (höchstens 100 Fehler) und 5 Musterzeilen an den Browser zurück. Die Datei selbst bleibt beim Absender. |
| Übernommene Mitglieder: Vorname, Nachname, Eintritts- und Austrittsdatum | Mitgliederverwaltung | Wie jedes Mitglied im [Mitgliederverzeichnis](mitgliederverzeichnis.md): bis zum Ablauf der Löschfrist nach dem Austritt. Personen, deren Frist schon abgelaufen ist, lehnt der Import ab (`retention_expired`). Nicht zugeordnete Spalten (etwa Anschrift oder Bankdaten) werden nie übernommen. |
| Nur auf Knopfdruck „Vorschlag holen“: Spaltenüberschriften und die Form von höchstens 5 Zeilen, pseudonymisiert; dazu im Speicher die Namen von Mitgliedern, die in einer Überschrift stehen (`members.Service.NamesIn`) | Vorschlag der Zuordnung durch das [KI-Gateway](ki.md) | **Im Kern nicht gespeichert:** Die Namen dienen nur der Pseudonymisierung im Speicher der Anfrage und werden nie gesendet, geloggt oder gespeichert. Was an den Anbieter geht und wie lange er es hält, regelt die Einrichtung des KI-Gateways. |
| Assistenten-Stand (Tabelle `import_wizard`, Migration `0034_import_wizard.sql`): Konto-Kennung, Schritt, Trennzeichen, Zuordnung Zielfeld → Spaltenüberschrift, Zeitpunkt der letzten Speicherung | Den Assistenten fortsetzen („Später“) und auf dem Schreibtisch daran erinnern | **90 Tage** nach der letzten Speicherung; ältere Stände löscht der Kern beim Lesen und mit der Bereinigung, die bei jedem Start und dann täglich läuft. **Sofort** nach dem Import, mit „Jetzt nicht“ und mit dem Konto (Fremdschlüssel mit `ON DELETE CASCADE`). |

Der Assistenten-Stand enthält keine Datei, keine Namen und keine Kennungen von Mitgliedern, nur Feldschlüssel und Spaltenüberschriften (je höchstens 100 Zeichen, zusammen höchstens 2 KB). Personenbezogen ist er nur, weil er einem Konto gehört.

**Datensparsamkeit:** Übernommen werden nur die fünf Felder des Registers, jedes nur aus der Spalte, die die Person ausdrücklich zuordnet; alles andere in der Datei bleibt außen vor. Bereits über die Löschfrist hinaus ausgetretene Personen werden abgewiesen. Vorhandene Mitglieder werden nicht geändert.

**Löschung auf Antrag (Art. 17):** Der Kern merkt sich gelöschte Personen nicht, auch nicht als Kennung. Eine alte Liste, die eine auf Antrag gelöschte Person noch enthält, würde sie beim Import wieder anlegen. Wer importiert, muss die Quelldatei vorher um solche Personen bereinigen; der Assistent weist im ersten Schritt darauf hin.

**Zugriff:** nur mit `core.members.write`, das auch das Anlegen einzelner Mitglieder erlaubt, und für den Import selbst mit einer frisch bestätigten Sitzung (zweiter Faktor), weil viele Datensätze auf einmal entstehen. Module sind nicht beteiligt; der Kern ruft kein Modul auf.

**Prüfprotokoll:** Je übernommenem Mitglied `member.create` mit dem Detail `source=import`, einmal `import.members` (Auslöser `user/<konto-id>`, Details `count_created`, `count_skipped`, `columns`, `rows`), in derselben Transaktion wie der Import. Nie Namen, Daten oder Dateinamen. Vorschau und Assistenten-Stand schreiben nichts; der KI-Vorschlag schreibt nur `ai.call` des [KI-Gateways](ki.md). Siehe [Prüfprotokoll](pruefprotokoll.md).

**Logs:** nur Zahlen, Feldnamen und Fehlercodes; keine Namen, keine Daten, keine Dateinamen, keine Inhalte des Assistenten-Stands.

**Empfänger:** keine. Die Vorschau sieht nur die Person, die importiert; den Stand sieht nur das Konto selbst.

**Rechtsgrundlage:** Art. 6 Abs. 1 lit. b DSGVO (Mitgliederverwaltung nach der Satzung) für den Import, Art. 6 Abs. 1 lit. f DSGVO für den Assistenten-Stand.

**Auskunft (Art. 15):** `GET /api/v1/club-import/wizard` zeigt dem Konto seinen Stand; die [DSGVO-Auskunft](auskunft.md) enthält ihn in `core/desk.json` unter `import_wizard` (Stand und Zeitpunkt), auch einen, der wegen seines Alters beim nächsten Lesen gelöscht würde. Eintrag im Verarbeitungsverzeichnis des Kerns: `import_wizard` in `records.Core`. Importierte Mitglieder erscheinen in der Auskunft wie alle anderen.
