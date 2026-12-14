## Runde 1
Status: FERTIG
Commits: cf93e30 imkerei: batch tests wait for the page instead of fixed flushes
Geändert:
- `web/imkerei/src/batch.test.tsx` – jeder Test wartet vor dem ersten Zugriff auf den Zustand, den er prüft (`atHive`, `apiaryLoaded`, `until`, `eventually`); das lokale `until` mit festen 60 Runden ist entfallen; Abwesenheitsprüfungen erst nach geladenem Zustand.
- `web/imkerei/src/test/helpers.tsx` – `until` misst mit `performance.now()` statt `Date.now()`; neuer Helfer `eventually(get)` (wiederholt einen werfenden Getter wie `field()`/`button()` bis Erfolg, wirft nach dem Zeitlimit dessen letzten Fehler).
- `docs/tests-unter-last.md` – neuer Abschnitt mit Messung, Ursache, Behebung, Nachher.

Ursache (AK 1):
1. Fast alle Tests der Datei griffen direkt nach `renderApp`/`click`/`submit` synchron mit `field()`/`button()` zu oder prüften Text. Sie hingen davon ab, dass eine feste Zahl Makrotasks (3 × 6 nach dem Rendern, 6 nach einem Klick) reicht, bis `/api/me`, die Bindung an IndexedDB (fake-indexeddb) und die Abfragen der Seite fertig sind. Wie viele Runden das braucht, hängt von der Verzahnung von `setTimeout(0)` und den IndexedDB-Rückrufen ab und verschiebt sich unter Last → `no label "Notizen"` u. ä.
2. Auf der Durchsichtseite steht die Überschrift des Volks vor dem Formular; Warten auf die Überschrift allein reicht nicht.
3. Das `until` aus `test/helpers.tsx` lief in dieser Datei nie in sein Zeitlimit, weil `Date` per Fake-Timer eingefroren ist und es mit `Date.now()` maß; das lokale `until` zählte stattdessen feste 60 Runden.

Nachweis: Direkt war der Fehler hier nicht reproduzierbar (`LOAD=8 … 20` 20/20, `LOAD=24 … 10` 10/10, Last bis 43). Deshalb `flush()`-Runden vorübergehend per Umgebungsvariable verkürzt (nicht committet): vorher mit 1 statt 3 `flush()` in `renderApp` 4/24 rot (`no label "Notizen"`, `no submit button …`), mit 1 Runde je `flush()` 20/24 rot. Nachher 24/24 grün bei 1 Runde je `flush()` und 0/1/3 `flush()` in `renderApp`, ebenso bei 30 Runden bzw. 10 `flush()` (keine Abhängigkeit von Zwischenzuständen), auch mit `--sequence.shuffle`.

Prüfungen:
- `./scripts/check` – grün (`# skipped 0`, „all checks passed“).
- AK 2: `LOAD=4 scripts/flaky-repeat imkerei src/batch.test.tsx 20` – 20/20 grün; `LOAD=8 SHUFFLE=1 scripts/flaky-repeat imkerei src/batch.test.tsx 20` bei gleichzeitig wiederholtem `cd web && pnpm test` – 20/20 grün (Last 24).
- `pnpm typecheck` in `web/imkerei` – grün.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Kein Produktcode geändert, kein Zeitlimit erhöht, kein Test und keine Prüfung entfernt. Einige Tests prüfen jetzt etwas mehr (z. B. „lists only open ones“ prüft auch das zweite DELETE; der Übersetzungstest wartet auf Validierungs-, 400-, Umzugs- und Start-Zustand, bevor `missing` geprüft wird – vorher konnten diese Zustände ungerendert bleiben und fehlende Schlüssel verdecken).
- `apiaryLoaded` erkennt den geladenen Stand an „Volk 2“ in der Völkerliste und am Fehlen der Ladezeile („werden geladen“); `atHive` an Überschrift plus `form textarea`.
- `eventually` ist bewusst generisch (Getter, der wirft), damit die bestehenden Fehlermeldungen (`no label "…"`) bei echtem Fehlschlag erhalten bleiben. Andere Testdateien nutzen `until` weiter unverändert; dort ändert sich nur die Uhr des Zeitlimits.
