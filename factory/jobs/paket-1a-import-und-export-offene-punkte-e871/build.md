## Runde 1
Status: FERTIG
Commits:
- 0726edc09 e2e: show the heading in the pictures of 100 names
- e2a6933d3 Import: people of the same name, confirmation, export to re-import

Geändert:
- core/internal/members/import.go – `Distinct` je Zeile (flüchtig), Prüfung in der Transaktion, `namesake_in_register`
- core/internal/clubimport/ (clubimport, answers, http, targets) – Antwort `distinct`, `name_matches`/`confirm_names`, `422 names_unconfirmed`, Digest-Version 8, Synonym `vereinoskennung`
- core/internal/clubexport/ (clubexport, write, xlsx) – `lang` für `/members`, deutsche Überschriften in CSV und XLSX
- core/cmd/vos/ (import, export, main) – `--distinct`, `--confirm-names`, `--lang` für Mitglieder
- web/app: lib, components/club-import, pages/admin-import und admin-export, locales de/en – Auswahl je Namensgruppe, Bestätigung, Listen, Export-Auswahl, Texte
- web/e2e/flows/core: import, export, import-einschalten – Abläufe zu Kriterien 8 und 9
- docs/: import, export, cli, datenschutz/import, hilfe/de und hilfe/en import
- Tests neben dem Code: distinct_test.go (neu), import_test.go, http_test.go, export_test.go, admin-import.test.tsx, admin-export.test.tsx

Prüfungen:
- ./scripts/check – grün (vor beiden Commits)
- ./scripts/browsercheck --core – grün, 228/228 (vor dem zweiten Commit; .cache/browsercheck/20261228T105816Z)
- Der zweite Commit ändert nur zwei Bildausschnitte in import-einschalten.spec.ts; danach lief nur dieser Ablauf erneut, 4/4 grün (20261228T111302Z)

Review-Punkte: keine (Runde 1)

Bilder: bilder/ – 100 Namen (Vorschau und Ergebnis, 360 px), gleiche Namen, Bestätigung und Export-Auswahl (Computer und 360 px)

Hinweise für Reviewer:
- Grenzen: keine Migration, keine neuen Rechte, keine Abhängigkeit, nichts unter .claude/. `distinct` und `confirm_names` werden nicht gespeichert.
- Schwelle und Zahl der Bestätigung berechnet nur der Kern; die Oberfläche übernimmt `confirm_names`.
- `namesake_in_register` nennt beide Schritte: Zeile weglassen, fehlende Person in der Mitgliederliste anlegen.
- Englische Oberfläche: die Datei behält die Schlüssel als Überschrift, deshalb nennen die englischen Texte „id“ und „VereinOS-Kennung“ nur als Überschrift deutscher Dateien.
- „Eigene Auswahl“ bleibt nach dem Anklicken gewählt, auch wenn die Spalten gerade zu einem anderen Zweck passen.
- import-einschalten importiert jetzt je Ansicht 102 Personen mehr; der Ablauf läuft als letzter, andere Abläufe zählen deshalb nichts davon mit.
- Die Bilder bei 360 px zeigen den sichtbaren Ausschnitt, nicht die ganze Seite; dass die Liste hinter dem letzten Knopf beginnt und davor keine Liste mehr als 5 Einträge zeigt, prüft `expectListLast` im Ablauf.

## Runde 2
Status: FERTIG
Commits: 943e0060b Import: clearer ways out for same names and known names

Geändert:
- core/internal/clubimport/clubimport.go – Abteilungsprüfung der Gleichnamigen einmal je Name und Abteilung
- core/cmd/vos/ (import, main, import_test) – Hinweis zu `namesake_in_register`, Export-Befehl, „member list“ statt „register“
- web/app: preview-step, questions-step, admin-import (+ Test), locales de/en – Texte, Link „Zum Export“, Fokus, Gestaltung
- web/e2e/flows/core/import.spec.ts – Ablauf „eine Person schon in der Liste“, Link in der Bestätigung
- docs/import.md, docs/datenschutz/import.md, docs/hilfe/{de,en}/import.md – angepasst

Prüfungen (beide auf dem committeten Stand):
- ./scripts/check – grün
- ./scripts/browsercheck --core – grün, 228/228 (.cache/browsercheck/20261228T112945Z)

Review-Punkte:
- UX 1, Code 3 (`namesake_in_register`): behoben, Wortlaut weicht wie erlaubt von der Spec ab. Reihenfolge: Zeilen aller noch fehlenden Personen weglassen, Import abschließen, danach unter Verwaltung → Personen anlegen. Der Vorschlag aus Code 3 („so viele Zeilen weglassen, wie schon in der Liste stehen“) ist nicht übernommen: Bei 1 Person im Register und 3 Zeilen blieben 2 Zeilen, also wieder der Fehler.
- UX 2: behoben, ganzer Weg im Text und Knopf „Zum Export“ mit Vorauswahl.
- UX 3, UI 1: behoben, Trennlinie vor der Wahl, Überschrift `text-title-medium`. Keine zusätzliche Zwischenzeile, die Linie war die zweite vorgeschlagene Lösung.
- UX 4: behoben.
- UX 5, UI 4: behoben in allen Texten des Imports und der Export-Auswahl, die die Spalte oder ihren Wert meinen. „mit neuer Kennung“ in `unknownIdHint` und „Kennung des Mitglieds“ (Spalte `member_id` anderer Datenarten) bleiben.
- UX 6, Code 2: behoben, auch in den Zusammenfassungen der CLI („already in the member list“).
- UI 2: behoben mit `summaryClass`, unterstrichen; auf der Fehlerfläche mit deren Textfarbe.
- UI 3: behoben, Fokus in einem Effekt nach dem Rendern, bei jedem Versuch erneut.
- Code 1, Code 4: behoben.

Bilder: bilder/ vollständig erneuert, neu: `gleiche-namen-einer-schon-da-*`, `export-json-hinweis-360`, zwei Bilder im dunklen Design.

Hinweise für Reviewer:
- „Zum Export“ in der Bestätigung verlässt den Assistenten; Datei und Antworten sind dann weg. Gewollt, weil es dort die falsche Datei ist.
- Der Text der CLI-Ausgabe hat sich geändert („register“ → „member list“), auch in der Zeile „Imported: …“ auf stdout.
- Keine neuen Rechte, Daten, Migration oder Abhängigkeiten, nichts unter .claude/.
- Für Code 1 gibt es keinen Laufzeittest; das Verhalten prüfen die vorhandenen Tests (`TestDistinctAgainWithoutID`).

## Runde 3
Status: FERTIG
Commits: 8ac8f0053 Import: shorter way out for same names, export command to copy

Geändert:
- web/app/src/locales/{de,en}.json, docs/hilfe/{de,en}/import.md, docs/import.md – Weg bei `namesake_in_register`; docs/import.md nennt auch den neuen CLI-Befehl
- core/cmd/vos/import.go – Export-Befehl ohne „...“; Tests in import_test.go und export_test.go
- web/app/src/components/club-import/preview-step.tsx – `mb-2` am Fehlertext der Bestätigung
- web/app/src/pages/admin-import.test.tsx – an den neuen Text angepasst

Prüfungen (auf 8ac8f0053):
- ./scripts/check – grün
- ./scripts/browsercheck --core – 1. Lauf rot (Exit 2, 222/224, .cache/browsercheck/20261228T120309Z), Wiederholung ohne Änderung grün (Exit 0).
  Im 1. Lauf antwortete der Kern um 12:15:44 und 12:15:47 UTC mit HTTP 500 (`audit: append: disk I/O error (6410)`, SQLITE_IOERR_GETTEMPPATH), in person-aendern und person-einrichten, desktop-dunkel. Ursache nicht geklärt. Der Commit ändert keinen Code des Kern-Servers.

Review-Punkte:
- Code 1, UX 1: behoben; „gleich, wenn sonst nichts zu importieren ist“ und erneut „Sind verschiedene Personen“ stehen in Oberfläche und Hilfe. Die Meldung steht weiter je Zeile (UX 1, UI 2: für diesen Job nicht verlangt).
- Code 2, UX 2: behoben. Der Befehl enthält nur Spalten, die es immer gibt; Kontaktspalten fehlen, wenn der Verein sie ausgeschaltet hat, deshalb nennt der Hinweis sie als Ergänzung. Ausgabedatei `members-export.csv`, damit sie seltener mit der Importdatei zusammenfällt. Ein Test führt den Befehl wörtlich aus.
- UI 1: behoben.

Hinweise für Reviewer: Bilder in bilder/ nicht erneuert. Keine Änderung an Rechten, Daten oder Abhängigkeiten.
