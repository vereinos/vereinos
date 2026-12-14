# Tests: wackelige Tests unter Last stabilisieren

## Ziel
`./scripts/check` wird im Gesamtlauf (`pnpm -r test`, mehrere vitest-Prozesse gleichzeitig, 24 Kerne) oder auf langsamen Rechnern wie dem Windows-PC immer wieder rot, obwohl die Tests einzeln grün sind. Entwickler und die Fabrik verlieren dadurch Zeit und gewöhnen sich an rote Läufe. Danach laufen die betroffenen Tests unter reproduzierbarer Last stabil, weil die Ursache behoben ist und nicht bloß ein Zeitlimit hochgesetzt wurde.

## Umfang
Reihenfolge = Priorität. Für jeden Test gilt: erst unter Last reproduzieren, Ursache benennen (im Commit und als kurzer Absatz in `docs/tests-unter-last.md`), dann beheben.

1. **Reproduktion als Skript** `scripts/flaky-repeat` (POSIX-sh, läuft in Git Bash). Aufruf `scripts/flaky-repeat <paket> <testdatei> [runs]`: ruft `pnpm exec vitest run <datei>` N-mal (Standard 20) in `web/<paket>` auf, wahlweise mit Last (`LOAD=n` startet n parallele Läufe derselben Datei, `SHUFFLE=1` hängt `--sequence.shuffle` an). Am Ende gibt es eine Zeile `x/N grün` und Exit 1 bei mindestens einem Fehler. Für Go gibt es kein Skript, der Befehl steht in der Doku (`go test -race -count=50 -cpu 1,4,16 -run TestConcurrentDeliverSameKey ./core/internal/inbox`).
2. **`web/app/src/pages/admin-modules-manage.test.tsx`, „module management translations“.** Annahme zur Ursache: Ein einziger Test rendert in einer Schleife für jeden `JOB_CODES`-Eintrag plus drei Endzustände die ganze `App`. Die Wurzeln werden erst im `afterEach` abgebaut, also laufen alle vorherigen Apps samt Polling und DOM weiter. Das braucht unter Last mehr als 5000 ms. Behebung: die Schleife in je einen Test pro Code/Endzustand aufteilen (`it.each`) oder die vorige App in der Schleife abbauen (`root.unmount()` im `act`). Die Prüfung „keine fehlenden Schlüssel“ bleibt vollständig erhalten.
3. **`web/app/src/pages/admin-inbox.test.tsx`.** Der erste Test läuft unter Last in eine Zeitüberschreitung, die übrigen scheitern als Folgefehler. Zu prüfen ist, ob er die Kosten des ersten Imports und Renders allein trägt (kalter Modul-Graph) und ob Zustand zwischen Tests überlebt (Mocks, `localStorage`, i18n-Instanz, offene Intervalle). Wenn es nur der Kaltstart ist: einen gezielten Aufwärm-Import in `beforeAll` oder `testTimeout` nur für diese Datei. Das ist nur zulässig, wenn die Messung im Commit den Kaltstart belegt.
4. **`web/imkerei/src/batch.test.tsx`, „a hive that moved away …“.** `flush()` in `web/imkerei/src/test/helpers.tsx` wartet eine feste Anzahl von sechs Makrotasks ab. Reicht das nicht (z. B. Neuladen nach dem DELETE), fehlt das Warten auf eine Abfrage. Behebung: in `helpers.tsx` einen kleinen Helfer `until(cond, {timeout})` **ergänzen**, der so lange `flush()` wiederholt, bis die Bedingung erfüllt ist, und ihn im betroffenen Test einsetzen. `flush()` selbst bleibt unverändert, `batch.test.tsx` wird nur an dieser einen Stelle geändert.
5. **Parallelität der Workspace-Läufe.** `pnpm -r test` startet bis zu vier Pakete gleichzeitig, jedes mit vitest-Workern gleich der Kernzahl, und überbucht die Maschine damit. Gemessen wird Gesamtlaufzeit und Fehlerquote mit `--workspace-concurrency=1` gegenüber einem begrenzten `maxWorkers` (z. B. `'50%'`) in den vitest-Konfigurationen. Die bessere Variante wird übernommen (Root-`web/package.json` `test`-Skript oder `test.maxWorkers` je `vite.config.ts`).
6. **`core/internal/inbox` `TestConcurrentDeliverSameKey`.** Unter Windows schlägt `os.Rename` auf eine Zieldatei fehl, die ein paralleler Aufruf gerade anlegt oder geöffnet hält. Der Rückfall `openChecked` in `files.go` greift nur, wenn die Datei schon vollständig da ist. Hier liegt der Fehler im Produktcode: Bei Rename-Fehler kurz und begrenzt erneut prüfen (z. B. bis zu 5 Versuche mit wachsender Wartezeit, insgesamt < 200 ms), erst dann den Fehler melden. Ein tabellengetriebener Test simuliert den gesperrten Rename über eine einsetzbare Rename-Funktion im Store.

## Nicht im Umfang
- Pauschales Hochsetzen von `testTimeout` (die vorhandenen 15000 ms in `web/imkerei/vite.config.ts` bleiben, sie werden nicht erhöht).
- `web/topbar`, `web/chat/src/i18n.test.tsx` (nur je einmal beobachtet): nur mit dem Skript prüfen und das Ergebnis in die Doku schreiben.
- Bereiche der parallelen Jobs: Imkerei „Planung erfassen“, „Sammel-Durchsicht aus fälligen Völkern“ (Seiten und Tests der Sammel-Durchsicht außer der einen Stelle in Punkt 4) und `scripts/browsercheck`/Bericht.
- CI-Einrichtung, Playwright-Tests (`web/e2e`).

## Akzeptanzkriterien
1. `docs/tests-unter-last.md` beschreibt je Test die Reproduktion vor der Änderung (Befehl, Last, beobachtete Quote, z. B. „7/20 grün mit LOAD=4“) und die gefundene Ursache in einem Satz.
2. `LOAD=4 scripts/flaky-repeat app src/pages/admin-modules-manage.test.tsx 20` meldet `20/20 grün`.
3. `LOAD=4 SHUFFLE=1 scripts/flaky-repeat app src/pages/admin-inbox.test.tsx 20` meldet `20/20 grün`.
4. `LOAD=4 scripts/flaky-repeat imkerei src/batch.test.tsx 20` meldet `20/20 grün`.
5. `cd web && pnpm test` dreimal hintereinander grün, während ein zweiter `pnpm test` parallel läuft. Die Laufzeit vorher und nachher steht in der Doku.
6. `go test -race -count=50 -cpu 1,4,16 -run 'TestConcurrent' ./core/internal/inbox` ist grün. Der neue Test zum gesperrten Rename belegt: Zwei Fehlversuche und danach eine vorhandene Datei ergeben Erfolg, dauerhafter Fehler ergibt einen eingepackten Fehler (`%w`).
7. Kein `testTimeout` wurde erhöht. Eine neue dateibezogene Ausnahme gibt es nur gemäß Punkt 3 des Umfangs, mit Messung im Commit.
8. Die Zahl der Testfälle sinkt nicht (Aufteilen ist erlaubt, Streichen nicht). Die Prüfung „keine fehlenden Übersetzungsschlüssel“ deckt weiter alle `JOB_CODES` in de und en ab.

## Sicherheit & Datenschutz
Keine neuen Daten, Rechte oder Endpunkte. Der Rename-Wiederholversuch in `files.go` bleibt auf das Inbox-Verzeichnis beschränkt und loggt nur den Hash, keine Dateinamen und keine personenbezogenen Daten. Testdaten bleiben erfunden.

## Später
- Nächtlicher Wiederholungslauf aller Web-Tests mit `--sequence.shuffle` in der Fabrik, damit neue wackelige Tests früh auffallen.
- `waitFor`-artigen Helfer auch in `web/app/src/test/render.tsx` anbieten und `flush(); flush();`-Ketten dort schrittweise ersetzen.
