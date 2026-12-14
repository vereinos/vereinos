# Code-Review Runde 3
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); build.md Runde 3 nennt grün (Exit 0, „# skipped 0“, Log `WT/.cache/check-r3.log`).

## Befunde
Keine.

## Ohne Befund geprüft
- **Verkettung CLI:** `configCommands` (core/cmd/vos/stand.go:345) hängt `&&` an jede Zeile außer der letzten per `for i := range cmds[:len(cmds)-1] { cmds[i] += " &&" }`. Da `cmds[:len(cmds)-1]` dasselbe Backing-Array wie `cmds` nutzt, wirkt die Änderung auf die zurückgegebene Liste; die letzte Zeile (Neustart) bleibt ohne `&&`. Gilt sowohl ohne Backup (zwei Zeilen) als auch mit Backup bei kürzerer Frist (drei Zeilen). Wird von `stand.go:310` (plan) und `stand_apply.go:203` (apply) gemeinsam genutzt, also identisches Verhalten für beide Pfade.
- **Verkettung Web:** `lib/transport.ts:configCommands` verbindet mit `' &&\n'` (`cmds.join`), ebenfalls ohne `&&` nach der letzten Zeile. `transport-config.tsx` übernimmt die Funktion unverändert für Codeblock (`<code>`) und kopierten Text (`navigator.clipboard.writeText`), wie im build.md vermerkt – keine eigene Verkettungslogik dort, die auseinanderlaufen könnte.
- **Konsistenz der Befehls-Reihenfolge:** Kern-Backup (falls kürzere Frist) → `config set` → Neustart, in CLI und Web identisch; stimmt mit Security-Review-2-Befund und der Spec-Vorgabe „Abbruch beim ersten Fehler“ überein.
- **Tests:** `stand_test.go` (längere Frist, Frist 0, blockierter Plan ohne Schritt bleibt unverändert ohne Befehlszeile), `stand_apply_test.go` (kürzere Frist mit Backup, Frist 0, längere Frist ohne Backup), Golden `testdata/stand-plan.golden`, `lib/transport.test.ts` (mit/ohne Backup), `admin-transport.test.tsx` (Codeblock, kopierter Text, Frist 0), e2e `transport.spec.ts` (Codeblock mit `&&`) decken je ein Akzeptanzkriterium aus Runde 3 ab: Kette mit `&&`, letzte Zeile ohne `&&`, Verhalten identisch für Backup-Fall und Fall ohne Backup. Tests prüfen den sichtbaren/kopierten Text (Verhalten), nicht die interne Schleife.
- **Golden-Datei:** `core/cmd/vos/testdata/stand-plan.golden` zeigt die Kette im `plan`-Beispiel (Zeilen enden auf `&&` außer der letzten); passt zu `docs/stand.md`, das dasselbe Beispiel zweimal zeigt (Abschnitt-Text und Tabellen-Beispiel).
- **Doku:** `docs/stand.md` (Tabelle `config_set`, beide Beispielblöcke, Datenschutz-Absatz) und `docs/hilfe/{de,en}/transport.md#konfiguration` beschreiben die Kette korrekt und konsistent zueinander (de/en inhaltsgleich); keine veralteten Reste der alten Formulierung „erst wenn er ohne Fehler endet, die übrigen ausführen“ gefunden.
- **Einrückung Sprachdateien:** `shorterZero` in de.json/en.json war in Runde 2 um zwei Leerzeichen zu weit eingerückt (`        "shorterZero"` statt `      "shorterZero"`); jetzt auf gleicher Ebene wie die Nachbarschlüssel. JSON bleibt gültig (geprüft mit `json.load`).
- **Geänderte Warntexte:** `transport.config.shorter`/`shorterZero` (de/en) ersetzen die Aufforderung „erst wenn … ausführen“ durch die Feststellung „endet er mit Fehler, laufen die übrigen nicht“ bzw. „if it fails, the others do not run“ – passt zur neuen Kette, die das selbst erzwingt, und vermeidet den in build.md genannten Widerspruch. Die CLI-Warnung (`retentionWarning`, „back up the core first with …“) bleibt bewusst unverändert, da sie zusätzlich zur Kette eine Begründung liefert und nicht zur Handlungsaufforderung wird, die der Kette widerspräche.
- **Einfachheit/Ressourcen:** Keine neue Abhängigkeit, kein toter Code, keine Schleifen mit Polling; die Verkettung ist eine einzeilige Schleife über eine kurze, feste Liste.
- **Kommentare:** Neuer Go-Kommentar und JSDoc an `configCommands` erklären das Warum (Abbruch beim ersten Fehler, `sudo`-Passwortproblem) knapp und zutreffend.

Urteil: OK
