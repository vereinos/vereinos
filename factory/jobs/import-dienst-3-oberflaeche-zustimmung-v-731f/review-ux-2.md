# UX-Review Runde 2

Aus Sicht von Horst sind alle sieben Befunde aus Runde 1 behoben. Grundlage: Änderung seit 624b4d76c, de/en-Texte, Hilfe und Bilder bei 360 px (hell). CLI und KI sind nicht betroffen. Die Fehlerfälle nach einem unklaren Ergebnis habe ich im Code und in den Texten geprüft, nicht im Bild und ohne eigenen Testlauf.

## Stand zu Runde 1

1. Unklares Ergebnis: behoben. Kein Fehlertext behauptet mehr von sich aus, dass nichts gespeichert wurde. Nach einem unklaren Speichern steht davor „Ob gespeichert wurde, ist weiter offen.“, auch bei fehlendem Recht oder fehlender Erlaubnis, mit dem Hinweis, wer helfen kann. In der ersten Minute heißt es „Vielleicht läuft das Einlesen noch“, ohne Knopf zum Einlesen. Erst danach steht „Es wurde nichts gespeichert“.
2. Hinweis unter der Dateiauswahl: behoben, verständlich und ohne „Kern“.
3. „Später“ ohne Datei: behoben (Karte neutral, kein „Zuordnung ist gespeichert“ ohne Zuordnung).
4. Geänderte Liste ohne Recht zum Erlauben: behoben, im Assistenten und auf der Modulseite.
5. Handy-Hinweis auf der Modulseite: behoben.
6. „Das geht hinaus“: behoben. Vorname und Nachname stehen in einem Eintrag, der Warnsatz ist kurz.
7. Kleine Texte: behoben.

## Befunde

Nur Kleinigkeiten, keine hält den Job auf.

1. [niedrig] `list-wizard.tsx`, Hinweis „weiter offen“ (`listImport.unclear.banner`): Prüft Horst dieselbe Datei erneut und die Vorschau zeigt Fehlerzeilen, bleibt der Hinweis „Prüfe dieselbe Datei … dann siehst du es“ stehen, obwohl er das gerade getan hat. → In diesem Fall ein Satz wie „Ob dein letzter Versuch gespeichert wurde, lässt sich so nicht sagen. Sieh im Modul nach, was dort steht.“
2. [niedrig] „Später“ oder Neuladen auf der Seite „Unklar“: Der offene Stand wird nicht gemerkt (in build.md als Grenze genannt). Horst schadet das kaum, weil die Vorschau Vorhandenes zeigt und nichts doppelt angelegt wird. → Später nachziehen, falls das Feld ohnehin erweitert wird.
3. [niedrig] `listImport.unclear.soon`: Die Meldung „Vielleicht läuft das Einlesen noch“ erscheint in der Fehlerfarbe, ist aber nur eine Auskunft. → Als normalen Hinweis zeigen, weiterhin vorgelesen.

Urteil: OK
