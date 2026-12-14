# UX-Review Runde 2
Geprüft: Commit 8650a445 (mine.tsx, locales de/en `mine.*`, Hilfe de, Tests laut build.md).

## Befunde
Die vier mittleren Befunde aus Runde 1 sind behoben:
- 1 (Original): Hinweis nennt "die Kasse deines Vereins (Kassenwartin oder Kassenwart)" und "Fürs Finanzamt zählt nur das unterschriebene Original", de/en und Hilfe.
- 2 (Zustände): "ungültig (zurückgezogen) – frag bei der Kasse nach" und "ungültig, ersetzt durch Nr. X – bitte die neue verwenden", de/en.
- 3 (Datenschutz): "Nur du siehst hier deine Angaben … wird aus Sicherheitsgründen protokolliert" steht als zweiter Absatz im Hinweis oben auf der Seite.
- 4 (Leerzustand): "Für dich sind keine Spenden erfasst." plus "Fehlt etwas? Frag bei der Kasse deines Vereins nach."; die Hilfe ist neutral formuliert.
Ebenfalls behoben: "Zuwendungsbestätigung Nr. X", vereinfachter Nachweis mit 300-Euro-Erklärung, "Sache: <Bezeichnung>" (ohne Bezeichnung "Sache"), Offline-Hinweis über den Bestätigungen, englisch einheitlich "donation receipt", Hilfe mit Mitgliederteil zuerst und "Für die Kasse" am Ende.

1. [niedrig] mine.covered.proof (en) – "up to 300 €, your bank statement and the club's document are enough" ist holprig. → "For gifts up to 300 €, your bank statement and the club's document are enough for the tax office."
2. [niedrig] Fehlerzustand – Verzicht auf Sondertext ist nachvollziehbar (gemeinsames ErrorView). Das Wort "Kern" in den gemeinsamen Fehlertexten bleibt für Laien sperrig → als Folgeaufgabe für alle Module notieren.

Urteil: OK
