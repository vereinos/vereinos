# Abteilungen

Mehrspartenvereine bilden in VereinOS ihre **Abteilungen** ab, etwa Fußball, Turnen oder Tennis, auch mit Unterabteilungen wie „Fußball / Jugend“. Jede Abteilung kann **Beitragsarten** haben, zum Beispiel „Erwachsene“ oder „Kinder“. Mitglieder gehören einer oder mehreren Abteilungen an, jeweils mit Beginn und Ende. Du findest alles unter **Verwaltung → Struktur → Abteilungen**; daneben liegen die [Gruppen](/hilfe/gruppen).

## Einrichten {#einrichten}

Hat der Verein noch keine Abteilungen, schlägt die Startseite der Verwaltung den Assistenten **Abteilungen einrichten** vor. Er fragt nach den Abteilungen und ihren Beitragsarten und legt sie an. Gibt es einen Grundbeitrag für alle, leg eine Abteilung „Gesamtverein“ an: Jedes Mitglied gehört ihr an, die Beitragsart sagt, welchen Grundbeitrag es zahlt. „Später“ erinnert dich weiter, „Jetzt nicht“ blendet den Hinweis aus. Neu starten kannst du den Assistenten über das Menü (drei Punkte) der Seite **Abteilungen**. Dafür brauchst du das Recht „Abteilungen und Beitragsarten verwalten“ (`core.departments.write`).

## Abteilungen pflegen {#pflegen}

Die Seite zeigt die Abteilungen als Baum, je mit ihren Beitragsarten und der Zahl der Mitglieder, die heute darin sind; ein Klick auf die Zahl öffnet die Mitgliederliste mit diesem Filter. Das Menü jeder Abteilung legt eine **Unterabteilung** oder **Beitragsart** an, **benennt um**, **verschiebt** sie oder **löscht** sie. Es gibt höchstens fünf Ebenen. Löschen geht nur, solange eine Abteilung keine Unterabteilungen, Beitragsarten und Mitglieder hat; das Menü nennt den Grund. Eine Beitragsart änderst oder löschst du über ihren Chip. Beträge gehören nicht hierher, sondern ins Modul Beiträge.

## Mitglieder eintragen {#mitglieder}

Auf der Seite eines Mitglieds steht der Abschnitt **Abteilungen**. Dort fügst du eine Abteilung mit Beitragsart und Beginn hinzu. Bei „Neues Mitglied“ kannst du die Abteilung gleich mit auswählen; sie gilt dann ab dem Eintrittsdatum.
- **Beitragsart wechseln:** Die bisherige Zugehörigkeit endet am Vortag, ab dem gewählten Tag gilt die neue. Beides bleibt als Nachweis erhalten.
- **Beenden:** wenn jemand die Abteilung verlässt.
- **Korrigieren:** nur für Tippfehler, etwa einen falschen Beginn.
- **Löschen:** nur für einen Eintrag, der nie hätte entstehen sollen.

Tritt ein Mitglied aus dem Verein aus, enden seine Zugehörigkeiten am Austrittstag von selbst. Beendete Zugehörigkeiten löscht VereinOS nach derselben Frist wie Mitglieder, siehe [Verarbeitungsverzeichnis](/hilfe/verarbeitungsverzeichnis).

## Filtern, Export und Import {#export-import}

Die Mitgliederliste filtert nach Abteilung, wahlweise mit Unterabteilungen. Unter **Verwaltung → Export** gibt es die Abteilungen und die Zugehörigkeiten als eigene Datenarten, die Mitgliederliste hat eine Spalte „Abteilungen“. Der **Import** einer Mitgliederliste nimmt die Spalten „Abteilung“ (Name oder Pfad wie „Fußball / Jugend“) und „Beitragsart“ mit: Neue Mitglieder und Mitglieder, die noch nie in der Abteilung waren, kommen ab ihrem Eintrittsdatum hinein. Abteilungen legt der Import nie an; eine unbekannte Abteilung zeigt die Vorschau als Fehler mit der Zeile.

## Datenschutz {#datenschutz}

Die Zugehörigkeit zu einer Abteilung ist eine personenbezogene Angabe. Manche Abteilungen lassen auf Gesundheit schließen, etwa Rehasport; wähle Namen und Rechte mit Bedacht. Das Prüfprotokoll nennt nur Kennungen, nie Namen. Die Auskunft für ein Mitglied enthält seine Zugehörigkeiten.
