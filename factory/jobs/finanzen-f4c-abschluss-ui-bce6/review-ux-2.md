# UX-Review Runde 2
Geprüft: Commit de422707 (closing.tsx, de.json, Hilfe de), build.md „Runde 2“ mit Wortlauten, Screenshots 20261126T164543Z (abschluss: desktop hell/dunkel, mobil hell/dunkel; offenes Jahr 2026 mit nicht erfüllten Punkten).

## Vorrunde
1. Standardjahr – behoben. closingYear wählt das älteste offene Jahr vor dem laufenden Kalenderjahr, sonst das jüngste offene; Tabellentest und Seitentest vorhanden. Die Abweichung von der Spec ist dokumentiert (Verfahren, README, Hilfe).
2. Kette/Zählungen – behoben. Die Meldung sagt, was weitergeht (buchen und zählen ja, abschließen erst nach Klärung), an wen (Person, die VereinOS betreut) und was weiterzugeben ist (Kasten mit Jahr, Prüfpunkt, Datum und Uhrzeit, ohne Namen und Konten, `select-all`). Die Ursache ist entschärft („Fehler beim Wiederherstellen oder Schaden am Speicher“). Ohne Kopierknopf ist das vertretbar.
3. Anfangsbestände – für die Oberfläche ausreichend behoben. Das Jahr bleibt offen, buchen geht weiter. Die Korrektur kommt „mit einer späteren Version“ (keine Zusage). Der vorbeugende Rat steht auch in der Einrichtungshilfe.

## Befunde
1. [niedrig] Anfangsbestände nicht übernehmbar – Wer schon im Problem steckt, hat weiterhin keinen Weg und kann das Jahr nicht schließen. Das ist festgelegt und ehrlich formuliert. → F4a-iii im Backlog hoch halten. Bis dahin sollte die Meldung dieselbe Weitergabe-Angabe anbieten wie bei Kette/Zählungen.
2. [niedrig] Screenshots – Die neuen Elemente sind nur über Tests belegt: Angabenkasten, Bankabweichungs-Hinweis, Erklärzeile im Nachweis, Dialog mit Jahresknopf, Nachweis, Druck. Die Screenshots zeigen weiter nur das offene Jahr (2026, noch nicht vorbei). Daher ist das Standardjahr im Browser nicht sichtbar, und die Vorschau „Bisher“ ist nur mit „nicht gesetzt“ zu sehen. → Fixture für den Browsercheck im Folgejob (bereits als nicht erledigt vermerkt).
3. [niedrig] Mobil, 360 px – Der Beginn der Seite ist ruhig und gut lesbar (Hilfe-Link, Jahr, Prüfliste mit Zeichen und Wort). Die Prüfliste ist lang, deshalb steht der Knopf mit seinem Grund weit unten. Der Grund steht aber direkt am Knopf („Gesperrt: …“), das reicht. → Optional: einen Satz „x von 9 Punkten erfüllt“ oben.
4. [niedrig] Desktop – Die Barkassen-Zählknöpfe stehen untereinander mit Konto in jedem Namen, lang bei 7 Konten. Nur Testdaten, kein Handlungsbedarf.
5. [niedrig] Offen aus Runde 1 – „Prüfentwurf“, „Belegnummern bestätigen“ ohne Erklärung; erste Dialogzeile nicht fett. Beides ist als später vermerkt.

Positiv: Texte vollständig über i18n (de/en), der Erklärsatz zu Kettenkopf und Prüfwert ist verständlich, der Hinweis bei Bankabweichung klar („kläre zuerst die Buchung“), der Dialogknopf „Jahr {year} abschließen“ ist allein verständlich, die Bankabweichung blockiert nicht, der Server entscheidet.

Urteil: OK
