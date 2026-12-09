# Verarbeitungsverzeichnis

Jeder Verein, der personenbezogene Daten verarbeitet, muss ein Verzeichnis seiner Verarbeitungstätigkeiten führen und es der Aufsichtsbehörde auf Anfrage vorlegen (Art. 30 DSGVO). VereinOS stellt es für dich zusammen: unter „Verwaltung → Verarbeitungsverzeichnis“. Dafür brauchst du das Recht „Datenschutzanfragen bearbeiten“.

## Was drinsteht {#inhalt}

- **Kern:** alles, was VereinOS selbst verarbeitet, etwa Mitglieder, Zugänge, Prüfprotokoll, Postfach, Backups, Auskünfte und Löschungen.
- **Module:** jedes installierte Modul beschreibt seine Verarbeitungen selbst. VereinOS fragt sie bei jedem Öffnen der Seite neu ab.
- **Je Verarbeitung:** Zweck, Betroffene, Datenarten, Rechtsgrundlage, Empfänger, Empfängerkategorien, Drittlandübermittlung (Land, Empfänger, Garantie wie ein Angemessenheitsbeschluss), Frist und Speicherort. Module können zusätzlich eigene Maßnahmen nennen.
- **Ältere Module:** Ein Modul, das Empfängerkategorien, Drittlandübermittlung und eigene Maßnahmen noch nicht liefert, trägt den Hinweis „Angaben fehlen“. Das ist kein Fehler; eine neuere Version des Moduls ergänzt sie. Bis dahin tragt ihr sie bei Bedarf im Ausdruck von Hand nach.
- **Maßnahmen:** was VereinOS zum Schutz der Daten tut, etwa Verschlüsselung, Anmeldung mit Passkey, Rechte, Prüfprotokoll und verschlüsselte Backups.

Namen von Mitgliedern oder Zugängen stehen nicht darin. Im Kopf stehen nur der Name des Vereins und die Angaben zum Verantwortlichen, die ihr selbst eintragt (siehe unten).

## Wenn ein Modul fehlt {#fehlende-module}

Antwortet ein Modul nicht rechtzeitig oder liefert es keine gültigen Angaben, nennt die Seite es oben in einem Warnfeld. Seine Verarbeitungen fehlen dann im Verzeichnis. Prüfe unter „Verwaltung → Module“, ob es läuft, und lade die Seite danach neu. Bleibt der Fehler, melde ihn dem Anbieter des Moduls.

## Angaben zum Verantwortlichen {#verantwortlicher}

Zum Verzeichnis gehören Name und Kontakt des Vereins, seine Vertretung (der Vorstand nach § 26 BGB) und, falls ihr einen habt, der Datenschutzbeauftragte. Fehlt davon etwas, zeigt die Seite oben einen Hinweis mit der Liste der fehlenden Angaben.

- Wähle **Angaben ergänzen** (sind schon alle eingetragen: **Angaben bearbeiten**). Es öffnet sich ein Formular.
- Trage **Anschrift**, **Vertretung** (etwa die Vorstandsmitglieder mit ihrer Funktion) und **Kontakt** (E-Mail-Adresse oder Telefon) ein. Anschrift und Vertretung dürfen mehrere Zeilen haben.
- Wähle beim **Datenschutzbeauftragten** „Benannt“ und trage Name und Kontakt ein, oder „Nicht benannt“. Dann steht im Verzeichnis „Kein Datenschutzbeauftragter benannt“.
- **Speichern** übernimmt die Angaben in Seite, Ausdruck und Downloads. **Abbrechen** schließt das Formular, ohne etwas zu ändern; der Hinweis bleibt dann stehen, bis du die Angaben ergänzt.

Den Namen des Vereins änderst du in den Vereinseinstellungen. Was du noch nicht eingetragen hast, erscheint im Ausdruck und in der Markdown-Datei als leere Zeile zum Ausfüllen von Hand.

Die Angaben nennen Personen. Sie sind nur für Berechtigte sichtbar, und VereinOS überschreibt sie bei jeder Änderung. Wer wann welche Angabe geändert hat, steht im Prüfprotokoll, ohne die Inhalte.

## Drucken und herunterladen {#herunterladen}

- **Drucken** gibt die Seite ohne Navigation aus, gut lesbar auf Papier oder als PDF.
- **Markdown** ist eine Textdatei, die du in jedem Editor weiterbearbeiten kannst.
- **JSON** enthält dieselben Angaben maschinenlesbar, etwa für eine Datenschutz-Software.

Das Verzeichnis zeigt den Stand beim Aufruf. Die Seite nennt die Uhrzeit in deiner Zeitzone, die Dateien in UTC (koordinierte Weltzeit; sie zeigt im Winter eine Stunde, im Sommer zwei Stunden weniger als die Uhr in Deutschland). Hebe einen Ausdruck oder eine Datei mit Datum auf, wenn du einen Stand nachweisen willst. Jedes Herunterladen steht im Prüfprotokoll.

## Was ihr selbst ergänzt {#ergaenzen}

VereinOS kennt nur, was in VereinOS passiert. Ergänzt selbst, was der Verein außerhalb tut, etwa Papierlisten, eine Tabelle der Kasse, Verträge mit Dienstleistern oder abschließbare Schränke. Eine Vorlage dafür bieten die Datenschutzbehörden, zum Beispiel der [Bayerische Landesbeauftragte für den Datenschutz](https://www.datenschutz-bayern.de).
