# UX-Review Runde 2
Geprüft: `git diff aeb16665..47d2d766` (Hilfe de/en, README, printout, Oberfläche, Locales) und build.md „Runde 2“. Kein eigener Browserlauf, keine Bildansicht.

## Befunde
1. [erledigt] Hilfe de/en und README zu „immer Entwurf“ – Die Texte sagen jetzt: „Entwurf“ bis zum Prüfvermerk, danach Prüfvermerk mit Prüfungstag und Ergebnis, und die Schaltfläche heißt nur „Kassenbericht“. Sie sagen auch, dass der Vermerk die Buchungen deckt und nicht das Soll. Die Falschaussage ist weg, der Rat „erst nach der Prüfung vorlegen“ auch.
2. [erledigt] CSV-Köpfe – „Abweichung … (Ist − Soll)“ steht in `budgetcsv.go`, in README und in der Hilfe (de/en, mit Beispiel). Die Rechenrichtung ist für die Tabellenkalkulation eindeutig.
3. [ok] Schaltfläche mit Prüfvermerk – „Kassenbericht“ plus Hinweis „Für die Mitgliederversammlung, mit dem Prüfvermerk der Kassenprüfung.“ gibt es in de und en. Die Prüfung `overview.data?.year === year` verhindert, dass beim Jahreswechsel kurz der falsche Text steht. Die Hilfe nennt beide Beschriftungen.
4. [ok] Leerer Bereich – „Keine Planposition und keine Buchung.“ ersetzt die Nulltabelle. Die Summenzeile des Bereichs bleibt. Das ist klarer für Leser auf Papier.
5. [ok] Druck-Übersicht – „Die Posten je Kategorie stehen im Kassenbericht.“ beantwortet meinen Befund 7. Sie ist nur auf Deutsch, wie das übrige Dokument, und steht in der Hilfe de und en.
6. [niedrig] Hilfe en – Die Schaltfläche heißt dort weiter „Cash report (draft)“ im Fließtext, mit Hinweis auf „Entwurf“. Das ist stimmig, weil das Dokument deutsch bleibt. Keine Änderung nötig.
7. [niedrig] Nicht übernommen, Wortlaut der Abweichung (alter UX 2/3) und „Gesamt“ (UX 4) – Die Begründung trägt. Der Wortlaut ist eine Maintainer-Entscheidung vom 2026-11-29. Die Rechenrichtung steht jetzt im CSV-Kopf und in der Hilfe, so dass der Rest nur Geschmack ist. Nicht als Pflichtbefund gewertet.

Zustände unverändert bedacht: ohne Plan fehlt der Abschnitt, bei Entwurf oder ohne Recht fehlen Aktion und Route, offline oder beim Laden ist die Aktion deaktiviert.

Urteil: OK
