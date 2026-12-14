## Runde 1
Status: FERTIG
Commits: fbdd4a8 imkerei: wait for the hive step's controls in batch-offline tests
Geändert: `web/imkerei/src/batch-offline.test.tsx` – Helfer `atHive` (wartet auf Überschrift und Schritt-Knöpfe) und `sendAll` (erzwingt Senden, bis die Warteschlange leer ist); kein Produktcode geändert.
Prüfungen: ./scripts/check – grün (Exit 0)

### Ursache
1. **`no label "Notizen"` (Zielfall):** Testrennen, kein Produktfehler. In `pages/batch/batch-inspect.tsx` (`HiveStep`) steht die Überschrift `h2#batch-hive` sofort da, das Formular erst, wenn `useFormHive` fertig ist: ohne Netz scheitert erst der Abruf, dann liest `orOffline` das Volk aus IndexedDB. Bis dahin zeigt die Seite `<Loading />`, und das ist richtig so. Der Test wartete nur auf die Überschrift und suchte dann sofort mit `field(...)` nach dem Formular. Unter Last war das Formular manchmal noch nicht da. Dasselbe Muster (`submit`, `button('Jetzt nicht')` bzw. `button('Volk auslassen')` direkt nach dem Warten auf die Überschrift) kam in der Datei noch achtmal vor.
   Behebung: `atHive(app, name)` wartet auf die Überschrift **und** auf „Jetzt nicht“ im Abschnitt `section[aria-labelledby="batch-hive"]`. Der Knopf erscheint erst, wenn die Formular-Abfrage fertig ist: im Formular selbst (`more`) oder neben dem Hinweis „Formular ohne Netz nicht verfügbar“. Der Helfer steht an allen 9 Stellen, an denen danach eine Aktion folgt.
2. **Zweiter Wackler in derselben Datei** („queues a new step with network too …“, `condition not met` nach `syncNow({ force: true })`): Er trat erst auf, nachdem der erste Fehler behoben war und die ganze Datei unter Last lief (2 von 20 Läufen). Akzeptanzkriterium 2 verlangt aber die ganze Datei, deshalb habe ich ihn mit behoben. Ursache: Das Einreihen von „Auslassen“ startet einen Sende-Lauf. Ist dieser noch unterwegs, wenn der Test `syncNow({ force: true })` aufruft, gibt `syncNow` nur das laufende Promise zurück, und `force` geht verloren (`lib/sync.ts`, Zeile 136–139). Der laufende Lauf hat den Skip noch mit `fail = 0` versucht und in den Backoff geschickt, also leert sich die Warteschlange nicht.
   Behebung im Test: `sendAll()` ruft `syncNow({ force: true })` in `until` auf, bis die Warteschlange leer ist. Steht an beiden Stellen mit diesem Muster.

### Nachweis unter Last
- Vorher (zum Nachstellen): 24 Kerne mit 24 Busy-Loops ausgelastet, Zielfall 10× mit `--sequence.shuffle`: **2 von 10 rot**, `Error: no label "Notizen"`.
- Nachher, ganze Datei (19 Tests) 20× hintereinander mit `--sequence.shuffle`, 24 Busy-Loops (Load ~26): **20/20 grün**.
- Nachher, 48 Busy-Loops (Load ~48) und je 4 Läufe der Datei gleichzeitig, 5 Runden: **20/20 grün**.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Mögliche Produkt-Kleinigkeit, **nicht** geändert (laut Spec außerhalb des Umfangs, weil das Verhalten der Synchronisierung betroffen ist): `syncNow({ force: true })` verwirft `force`, solange ein Lauf unterwegs ist. „Jetzt senden“ (`sendAgain`) setzt vorher zwar `nextTryAt: 0` in IndexedDB. Hat der laufende Lauf seine Liste aber schon gelesen, sendet er den Eintrag nicht, und es folgt kein weiterer Lauf. Der Eintrag geht dann erst beim nächsten Auslöser raus. Vorschlag für das Backlog: Bei `force` während eines Laufs `again` setzen (und `force` merken).
- Der Helfer `field` in `src/test/helpers.tsx` bleibt unverändert. `atHive` deckt Formular und Knöpfe in einem Schritt ab, eine wartende Variante von `field` war deshalb nicht nötig.
