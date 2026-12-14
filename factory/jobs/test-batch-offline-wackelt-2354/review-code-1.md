# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
Zusätzlich nachgestellt: `src/batch-offline.test.tsx` 10× hintereinander mit `--sequence.shuffle` unter Last (24 Busy-Loops auf 24 Kernen) – 0/10 rot. Ergebnis deckt sich mit den Angaben in build.md (20/20 bzw. 2×20/20).

## Befunde
Keine.

Anmerkungen (kein Änderungsbedarf):
- Ursache plausibel und nachvollziehbar belegt: Der Test prüfte in `atHive`-Fällen nur die Überschrift `h2#batch-hive`, bevor `useFormHive` fertig war (Netzausfall → IndexedDB-Fallback über `orOffline`); das Formular/die Knöpfe konnten unter Last noch fehlen. `atHive` wartet jetzt zusätzlich auf den Knopf „Jetzt nicht“ im Abschnitt `section[aria-labelledby="batch-hive"]`, der erst nach der fertigen Formular-Abfrage erscheint – das ist eine strengere, nicht eine schwächere Bedingung.
- `until()` (lokal in der Testdatei, Zeile 38) ist bereits rundenbasiert begrenzt (`rounds = 80`) und wirft nach Ablauf `condition not met`; es gibt keine echte Wartezeit/Sleep und kein unbegrenztes Polling. Das gilt unverändert auch für `sendAll()` und `atHive()` – beide sind deterministisch über `flush()`-Runden, nicht über Zeitlimits.
- `sendAll()` verdeckt keinen echten Fehler: Es ruft `syncNow({ force: true })` wiederholt auf, bis die Warteschlange leer ist, und bricht nach 80 Runden mit Fehler ab, wenn das nie eintritt (z. B. bei einem echten Sync-Fehler). Die Ursache (das erste `syncNow({ force: true })` kann ein bereits laufendes Promise ohne `force` zurückgeben, siehe `lib/sync.ts` Zeile 136–139) ist im Produktcode plausibel, wird aber laut build.md bewusst nicht behoben (außerhalb des Spec-Umfangs) und ist im Backlog vermerkt – das ist nachvollziehbar, da Spec nur den Test-Fix verlangt.
- Kein Produktcode geändert, Diff beschränkt sich auf die Testdatei; passt zu „Reiner Testfix“.
- Folgeprüfungen (`expect(sent(...))`, `expect(server.batches[...])`) nach `sendAll()` sind unverändert streng, keine Abschwächung von Prüfungen.

Urteil: OK
