# Browserprüfung core/backup stabil

Kleine Korrektur ohne Spec-Station.

## Problem

`./scripts/browsercheck --core --flow core/backup` ist wiederholt rot, immer im Schritt
„Backup: Server übernimmt den Schlüssel nicht“, in wechselnden Projekten. Der Assistent zeigt den
allgemeinen Fehler statt „Zeit abgelaufen“, obwohl der gemockte POST
`/api/v1/system/backup/recipient` 202 liefert. Im Gesamtlauf zusätzlich einmal ein axe-Befund
`color-contrast` (desktop-hell).

## Ursache

Zeitablauf im Test, kein Fehler im Assistenten. Der Assistent zeigt „wartet“
(`data-backup-install="waiting"`) schon, während der POST unterwegs ist – für die Person richtig.
Der Test sprang genau dann mit `page.clock.fastForward(31_000)` vor. Damit feuerte das
15-s-Zeitlimit von `apiCall` für den noch offenen POST: Abbruch, `ApiError`, allgemeiner Fehler.
Der Trace zeigt das: `fulfill` 202 bei 13990 ms, `clockFastForward` bei 13996 ms, danach keine
Abfrage des Stands mehr (die käme erst nach der Antwort). Unter Last wird das Fenster zwischen
Antwort und Verarbeitung im Browser größer, daher sporadisch.

Kontrast: Der Befund ließ sich nicht nachstellen (kein Bericht mehr vorhanden). Wahrscheinliche
Ursache: `vos.check` startet axe einen Frame nach dem Klick, während der Farbübergang
(`transition-colors`, Hover des gerade geklickten Knopfs) noch läuft; axe misst dann eine
Zwischenfarbe. `vos.check` wartet jetzt, bis endliche Animationen und Übergänge fertig sind
(höchstens 2 s).

## Akzeptanzkriterien

1. Der Test springt erst vor, wenn der POST beantwortet ist (erste Abfrage des Stands beantwortet).
2. `vos.check` prüft erst nach laufenden Übergängen.
3. `./scripts/browsercheck --core --flow core/backup` 5× hintereinander grün in allen 4 Projekten.
4. `./scripts/check` grün (`# skipped 0`).
