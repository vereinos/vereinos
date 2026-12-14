# UX-Review Runde 2
Umfang: Prüfung der Befunde aus Runde 1 gegen Commit 78acd460 anhand der Golden-Files form_*, form_empty_*, holder_report_* (de/en) und build.md Abschnitt Runde 2. Keine Rechtsbewertung (R1–R3 beim Maintainer).

## Stand der Runde-1-Befunde
1. Entwurf: behoben. Erklärsatz, Folge für Unterschrift und Ankündigung stehen da.
2. Doppelte Überschrift/Jargon: behoben. Eine Überschrift „Wann wir wie viel abbuchen (Vorabankündigung)“, Tabelle über aria-labelledby, ein Erklärsatz. Auskunft gleich.
3. Wofür: behoben. Spalte „Wofür“ im Formular. In der Auskunft steht der Hinweis „Ein Betrag kann die Beiträge mehrerer Mitglieder und Zeiträume zusammenfassen.“ Das ist als Lösung ausreichend.
4. Art.-14-Hinweis: behoben. Frage/Antwort-Liste, Fachwörter erklärt, Kontaktweg über Anschrift und Mandatsreferenz. Dass keine E-Mail/Telefon im Modul existiert, ist nachvollziehbar.
5. Bisherige IBAN: behoben, die bewusste Abweichung vom Vorschlag ist begründet. Der Text („Wird nicht mehr belastet. Ab dem nächsten Einzug buchen wir von der neuen IBAN ab …“) ist verständlich und beantwortet die Frage, welche IBAN belastet wird. Er folgt der Fachlogik (B3a) statt meinem Vorschlag, das ist richtig.
6. Spalten „Angekündigt am/durch“: behoben.
7. Erklärzeile für SEPA-Begriffe: behoben (.small unter den Gläubigerangaben).
8. „Wenden Sie sich dafür an Ihre Bank.“: behoben, außerhalb des Pflichttexts.
9. „e. V..“ und ISO-Datum: behoben (en: „15 Jul 2027“).
10. „Ändern sie sich“: behoben.
11. Druckhinweis Handy: behoben (de/en).
12. Leere Zustände: behoben (form_empty_de/en: „Derzeit keinem Mitglied zugeordnet“, „Derzeit sind keine Beiträge fällig.“).

## Neue Befunde
1. [niedrig] Golden-Files, Spalte „Wofür“ – „Beitragsart 1“ erscheint auch im englischen Formular, und es ist der Ersatztext für eine unbekannte Beitragsart. Das ist im Test gewollt, im Echtbetrieb steht der Name der Beitragsart → Kein Handlungsbedarf, nur sicherstellen, dass der Ersatztext im Katalog de/en steht.
2. [niedrig] form_empty – Bei leerem Plan steht weiter der „Entwurf“-Satz über einer Tabelle ohne Zeilen, und der Satz „Jede Zeile … nennt, wofür sie ist“ passt dann nicht → Optional bei leerem Plan Entwurf-Hinweis weglassen. Kein Blocker.
3. [niedrig] Auskunft, Hinweis „Letzter Einzug“ ohne Wert – nicht geprüft, da kein Golden-File ohne Einzug vorliegt → Optional prüfen, dass ein Strich oder „noch keiner“ erscheint.

## Positiv
- Klare Reihenfolge, einfache Sprache, Fachbegriffe in Klammern oder erklärt, de/en gleich aufgebaut.
- Pflichttexte unverändert, Zusatzsätze getrennt.

Urteil: OK
