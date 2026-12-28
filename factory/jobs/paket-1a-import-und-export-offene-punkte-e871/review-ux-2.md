# UX-Review Runde 2

Geprüft: Commit 943e0060b gegen review-ux-1.md, dazu die Bilder `gleiche-namen-einer-schon-da-360`, `gleiche-namen-frage-360`, `bestaetigung-360` und `bestaetigung-fehler-360`.

## Stand der Befunde aus Runde 1
1. [mittel] `namesake_in_register` – behoben. Text und Hilfe (de/en) sagen, wessen Zeilen weg müssen und in welcher Reihenfolge; das gilt auch ab drei Zeilen. „Verwaltung → Personen“ ist genannt.
2. [mittel] Bestätigung bekannter Namen – behoben. Der Weg geht bis zum Einlesen, darunter steht „Zum Export“ mit Vorauswahl.
3. [niedrig] Rückfrage Doppelte – behoben. Trennlinie vor „beide übernehmen“, Gruppenüberschrift größer.
4. [niedrig] `textOwn` – behoben.
5. [niedrig] „VereinOS-Kennung“ – an den genannten Stellen des Imports einheitlich.
6. [niedrig] CLI – behoben. Befehl genannt, „member list“ statt „register“.

## Horst-Probe
Horst (Lehrer, ehrenamtlich Vorsitzender, keine IT-Kenntnisse), am Handy.

- **Zwei gleichnamige Mitglieder:** E-Mail-Adressen vergleichen, „beide übernehmen“ wählen, „Weiter“. Die Wahl ist jetzt sichtbar von Zeile 3 getrennt. Schafft er allein.
- **Export zum Bearbeiten:** „Wofür brauchst du die Datei?“ ist verständlich. Schafft er allein.
- **Alte Liste mit neuen Daten:** Er liest, dass er diese Datei nicht einlesen soll, tippt „Zum Export“ und weiß, dass er die Änderungen in die neue Datei einträgt. Schafft er allein.
- **Eine Person steht schon in der Liste, die zweite nicht:** Er weiß jetzt, welche Zeilen weg müssen und dass er die Person erst danach anlegt. Wer fehlt, muss er unter „Personen“ nachsehen; dass das in einem zweiten Fenster geht, ohne Datei und Antworten zu verlieren, steht nur in der Hilfe. Schafft er mit der Hilfe.

## Befunde
Nur Kleinigkeiten, nichts davon hält den Merge auf.

1. [niedrig] `clubImport.code.namesake_in_register` – Die Hilfe sagt „Bleiben mehrere Zeilen, wähle für sie wieder Sind verschiedene Personen“ und nennt das zweite Browserfenster, die Meldung in der Oberfläche nicht. Wer das übersieht, bekommt danach den Fehler „steht mehrmals“ und muss noch einmal zurück. → Bei Gelegenheit den Satz zu den verbleibenden Zeilen ergänzen. Die Meldung steht zudem je Zeile in voller Länge in der Tabelle (am Handy zweimal fast ein halber Bildschirm).
2. [niedrig] CLI, `exportToEdit` in `core/cmd/vos/import.go` – Die drei Punkte in `--columns id,given_name,family_name,joined_on,...` scheitern beim Kopieren als unbekannte Spalte. → Ohne Punkte ausschreiben und in einem Halbsatz sagen, dass weitere Spalten dazukommen können.

Assistent, „Später“, „Jetzt nicht“ und i18n (de/en) sind unverändert in Ordnung. Der Fokus auf das Kästchen nach jedem Versuch ist eine Verbesserung.

Nicht gesehen: Bilder in Englisch (keine vorhanden) und im dunklen Design (vorhanden, nicht geöffnet).

Urteil: OK
