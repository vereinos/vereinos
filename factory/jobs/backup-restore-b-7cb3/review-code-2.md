# Code-Review Runde 2
Prüfungen: ./scripts/check – grün

Geprüft: Commit 31d3bb9af, Merge 2e5863fa3 (main) und Diff gegen review-code-1.md.

## Behobene Befunde aus Runde 1
- Befund 1 (zweite gleiche Ablehnung): behoben. `setLoad({ state: 'ready', status: next })` erzeugt bei jeder Abfrage ein neues Objekt, und der Effekt in `backup-restore-dialog.tsx` hängt jetzt von `[status]` statt vom Zeichenketten-Schlüssel ab. `checking.current` wird in `check()` gesetzt und im Effekt zurückgenommen. Der Test `shows the same refusal of an uploaded backup twice in a row` fälscht die Ablehnung ohne Zwischenzustand `preparing` und prüft zwei Runden. Er prüft Verhalten (Meldung sichtbar), nicht Implementierung.
- Befund 2 (Upload beim Unmount): behoben. `useEffect(() => () => upload.current?.abort(), [])` bricht ab, `finally` räumt auf, und weil `controller.signal.aborted` gilt, wird dabei keine Fehlermeldung gesetzt. Der Test `ends the upload when the page goes away` prüft `xhr.aborted` nach `unmountAll()`.
- Befund 3 (Tests): ergänzt. Abbrechen mit DELETE, `rolled_back` im Assistenten und Version/Identität sind abgedeckt.
- Befund 4 (`retry`): behoben. `retry` läuft über `pollNow`-Ref im vorhandenen Intervall, und der Cleanup räumt auf.
- Befund 5 (Dateigröße): behoben. `backup-restore-result.tsx` (228 Zeilen) enthält `Bar`, `RestoreProgress` und `RestoreResultCard`. Die Aufteilung ist sinnvoll, ohne neue Abstraktion und ohne toten Code.
- Befund 6 (Merge von main): erledigt. `./scripts/check` ist danach grün, darunter die Tooltip- und Vokabular-Tests.

## Effekte am Statusobjekt
Es gibt keine Endlosschleife. Die Effekte setzen nur State, der nicht in ihren Abhängigkeiten steht, und sie laufen höchstens einmal je Abfrage. Doppelabrufe verhindern `inFlight` (Dialog und Abschnitt) sowie die Abbruch-Signale beim Aufräumen. Das Polling läuft nur, solange `active(status)`, `down` oder `watchId` gilt.

## Befunde
1. [niedrig] web/app/src/components/backup-restore-dialog.tsx:161-180 – Der Effekt wertet jede neue Antwort aus, sobald `checking.current` gesetzt ist. Läuft gerade eine Abfrage des Abschnitts (Intervall bei aktiver Sitzung), die vor dem POST von `prepare` gestartet wurde, und liefert sie nach Beginn von `check()` den alten Zustand, dann kann die Seite einmal zu früh wieder auf `identity` oder `source` springen. Das Fenster ist klein, denn das Polling läuft nur bei aktiven Zuständen. → Optional: in `check()` zuerst die Antwort des POST abwarten und nur Antworten nach `onRefresh()` auswerten, oder auf `preparing` bzw. neuen Sitzungs-ID/Code-Wechsel warten. Kein Blocker.
2. [niedrig] Hilfe-Links zeigen bis Etappe c auf `backup` bzw. `kern-update`. Das ist in build.md vermerkt und kein Fehler.

Konventionen: Englische Bezeichner und Kommentare, i18n de und en gemeinsam gepflegt, keine festen Farben, keine neue Abhängigkeit, Identität wird nach dem Senden geleert.

Urteil: OK
