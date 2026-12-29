# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Commit ecb80e749, Arbeitsverzeichnis sauber; mit Web-Teil, `TestReadOnlyRoot` mit beiden Fällen `--- PASS`)

## Befunde

Keine.

## Befunde aus Runde 1
1. [mittel] behoben – `scripts/readonlycheck` setzt nach jedem Bauen `chmod 755` auf das Testprogramm. Das gilt auch für eine schon vorhandene Datei mit 0700. Die Nachstellung mit `umask 077` steht in `build.md`, ich habe sie nicht wiederholt.
2. [niedrig] behoben – Die Ausgabe geht ohne Pipe nach `.cache/store-readonly.log`, der Exit-Code des Containers bleibt erhalten, und ohne `--- PASS: TestReadOnlyRoot ` endet das Skript mit 1. Bei Skip oder „no tests to run“ gibt es diese Zeile nicht (nach Lesen des Skripts; die Fehlerfälle laut `build.md` geprüft).

## Testkorrektur `web/e2e/flows/core/gruppen.spec.ts`
Richtig.
- Ursache: „Gruppe von Hand“ nahm Clara in eine Gruppe auf, die es danach löscht. `abkuerzungen` übernimmt Claras Gruppen und konnte so eine inzwischen gelöschte Gruppe treffen. Mit Bernd steht Clara nicht mehr in dieser Gruppe.
- Kein neuer Konflikt gefunden: `abkuerzungen` nimmt nur Clara als Vorlage. Die Abläufe, die Bernd verwenden (`personen`, `abteilungsleitung`, Gruppenliste und Druckansicht von „Übungsleiter“), prüfen keine Gruppe, die der Test anlegt. Die vier Projekte legen je eine eigene Gruppe an.
- Der Test prüft dasselbe Verhalten wie vorher (anlegen, aufnehmen, umbenennen, entfernen, löschen).
- Browsercheck: nicht selbst wiederholt. Im Lauf `.cache/browsercheck/20261228T192317Z` steht „6410“ nullmal in `core.log`. Ein einzelner grüner Lauf belegt das Ende eines seltenen Wettlaufs nicht; das folgt aus dem Code.

Urteil: OK
