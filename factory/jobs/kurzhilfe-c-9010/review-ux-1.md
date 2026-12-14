# UX-Review Runde 1

Geprüft: 11 Kurzhilfen und `ai.apiKeyRemoveHint` (de/en) gegen Diff, Texttabelle in build.md und die Locale-Texte (`maybeRunning`, `dataBack`, `noBackup`). Keine Browserchecks.

Gesamteindruck: Die Texte sind kurz (9–12 Wörter), freundlich und sagen jeweils Wirkung und Rückweg. Die Abweichungen von der Spec sind begründet und stimmen mit dem Code überein. Das gilt besonders für `takeBack` (kein Abbruch eines laufenden Updates) und `coreUpdate` (Backup nicht immer vorhanden). „Funktion“, „Zugang“ und „Administration“ kommen nicht vor, und es gibt kein „Rolle“, „Konto“ oder „Admin“. Der Wechsel auf ein sichtbares Hinweis-Kästchen bei „Schlüssel entfernen“ ist richtig, denn auf dem Handy gibt es kein Hover.

## Befunde
1. [niedrig] `hint.modules.takeBack` – Der Text sagt „wie vor dem Update“, nennt die Daten aber nicht. Der Dialog sagt dazu „bekommt seine Daten von vor dem Update zurück“ (`dataBack`). Ein Kassierer könnte meinen, nur das Programm gehe zurück. → Ergänzen: „Die vorige Version läuft wieder, auch die Daten sind wie vor dem Update.“ Das geht nur, wenn es bei Modulen ohne Daten nicht falsch wird. Sonst so lassen, denn der Dialog erklärt es.
2. [niedrig] `hint.transport.start` – „Wendet den Plan an, Module werden vorher gesichert.“ Der Satz gilt nicht, wenn der Transport nur Funktionen oder die Vereinsstruktur enthält, und nicht ohne Backup-Schlüssel. „Plan“ ist der Begriff der Seite und passt. → Mit „… Module mit Daten werden vorher gesichert“ wäre es genauer, falls das stimmt. Sonst so lassen.
3. [niedrig] `hint.modules.update` – Der Text nennt Änderungen ansehen und die Woche zum Zurücksetzen, aber nicht, dass das Modul kurz neu startet. Das ist nicht kritisch, denn „Zum Update“ öffnet nur den Dialog. → Kein Handlungsbedarf.
4. [niedrig] `en.json` `hint.modules.remove` – „Then you choose if data stays.“ klingt knapp. → „Then you choose whether its data stays.“ („its“ wie im Deutschen „seine“).
5. [niedrig] `hint.modules.endPublisher` – „neu abonnieren geht“ ist umgangssprachlich, aber verständlich. Der Satz ist mit 12 Wörtern an der Grenze. → Kein Handlungsbedarf.
6. [niedrig] `hint.ai.remove` – „Die KI ist danach aus“ sagt nicht, dass die Eingaben der Einrichtung weg sind. Der Rückweg „neu einrichten“ steht aber drin. → In Ordnung.

Zustände: Rückwege sind in allen Hilfen genannt (zurücksetzen, neu verbinden, neu einrichten, neu abonnieren, alte Version kommt zurück). Gesperrte Knöpfe nennen ihren Grund per `aria-describedby`. Das Kästchen zeigt den Satz sichtbar, auch auf Touch. Die Gesperrt-Zustände ohne Grund (Terminal bestätigen, Entfernen im Dialog) sind bewusst ausgelassen und nachvollziehbar.

Urteil: OK
