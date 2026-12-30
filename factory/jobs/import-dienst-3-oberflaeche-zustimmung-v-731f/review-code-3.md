# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (82f02eaa7, Worktree sauber)

Den Browsercheck habe ich nicht selbst ausgeführt, er ist laut build.md für denselben Inhalt grün. Geprüft ist die Änderung 45037ef2b bis 82f02eaa7.

## Stand zu Runde 2
- **Code 1 (mittel):** behoben. `callModule` beendet eine Vorschau bei gehaltener Sperre mit `ErrBusy`, bevor das Modul gefragt wird. Getestet sind: während des Speicherns (gleiche und zweite Liste), Lesen ohne `mapping` geht weiter, unklarer Ausgang mit Neustart und Ablauf der Sperre, auch in der Verdrahtung. `docs/import.md` ist nachgezogen.
- **Security 1:** behoben und getestet. Scheitert das Lesen in Schritt 1, bleibt der Assistent dort. Senden in Schritt 3 gibt es nur mit der Übersicht. Ich habe keinen Weg gefunden, der in Schritt 3 ohne Übersicht und ohne Knopf hängen bleibt.
- **Security 2:** behoben und getestet. Andere Felder nach dem Erlauben führen zu Schritt 1, es geht nichts hinaus.
- **UX 1 und 3:** behoben und getestet. UX 2 ist mit Code 1 bis auf den in build.md genannten Rest erledigt.

Mitgliederimport: Seit 45037ef2b ist an seinem Code nichts geändert. Die neuen Texte liegen nur unter `listImport`, seine Tests sind grün.

## Befunde
Keine.

Urteil: OK
