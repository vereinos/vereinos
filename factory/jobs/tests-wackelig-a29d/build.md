## Runde 1
Status: FERTIG
Commits:
- 7107960 scripts: add flaky-repeat to rerun a vitest file under load
- 58905bc web/app: one test per outcome in module management translations
- 6deb8f2 web/app: warm up the first render in admin inbox and mail tests
- b914682 web/imkerei: wait for the reload after leaving out a moved hive
- e342bda web: cap vitest workers at half the cores in every package
- d4bf202 inbox: retry a refused rename of an upload briefly
- e0d2102 docs: tests under load, reproduction and causes per test

Geändert:
- `scripts/flaky-repeat` (neu): Reproduktionsskript (POSIX-sh, `LOAD`, `SHUFFLE`, Zeile `x/N grün`, Exit 1 bei Rot, Exit 2 bei falschem Aufruf); `scripts/check`: in die shellcheck-Liste aufgenommen.
- `web/app/src/pages/admin-modules-manage.test.tsx`: Übersetzungstest per `describe.each(Sprache)` + `it.each(Codes und Endzustände)` aufgeteilt, eine App je Test; aus 2 Tests werden 32, jeder prüft `missing == []`, `JOB_CODES` bleiben in de und en vollständig abgedeckt.
- `web/app/src/test/render.tsx`: neuer Helfer `warmUp(path, rights)` für `beforeAll` (rendert einmal, baut ab, nimmt Stubs zurück).
- `web/app/src/pages/admin-inbox.test.tsx`, `admin-mail.test.tsx`: `beforeAll(() => warmUp(…))`, Kaltstart im Commit gemessen.
- `web/imkerei/src/test/helpers.tsx`: neuer Helfer `until(cond, { timeout })`; `flush()` unverändert.
- `web/imkerei/src/batch.test.tsx`: der eine Test wartet mit `until` auf die neue Überschrift (dazu die Importzeile, siehe Hinweise).
- `web/{app,chat,imkerei,topbar}/vite.config.ts`, `web/ui/vitest.config.ts`: `test.maxWorkers: '50%'` (Variante B, gemessen).
- `core/internal/inbox/files.go`, `inbox.go`: `moveIn` mit begrenztem Wiederholversuch (5 Versuche, 10/20/40/80 ms = 150 ms) und einsetzbarer `rename`-Funktion im Service; Warnung nur mit `sha256`.
- `core/internal/inbox/files_test.go` (neu): tabellengetriebener `TestCommitRenameRefused` (4 Fälle).
- `docs/tests-unter-last.md` (neu): Reproduktion, Messungen vorher/nachher mit Last, Ursache je Test, Offenes; `CONTRIBUTING.md`: ein Absatz mit Verweis.

Prüfungen: ./scripts/check – grün (Last 15 bis 17 während des Laufs).
Weitere Messungen (Protokolle in `WT/.cache/flaky/`, 24 Kerne, parallel liefen drei Fabrik-Jobs):
- Akzeptanz 2: `LOAD=4 scripts/flaky-repeat app src/pages/admin-modules-manage.test.tsx 20` → 20/20 grün (Last 36).
- Akzeptanz 3: `LOAD=4 SHUFFLE=1 scripts/flaky-repeat app src/pages/admin-inbox.test.tsx 20` → 20/20 grün (Last 23).
- Akzeptanz 4: `LOAD=4 scripts/flaky-repeat imkerei src/batch.test.tsx 20` → 20/20 grün (Last 23); vorher 19/20.
- Akzeptanz 5: `cd web && pnpm test` 3x mit parallelem zweiten Lauf → 3/3 grün (78/87/71 s), Parallelläufe ebenfalls 3/3 grün (Last 15 bis 74); vorher 0/3 (und 0/3 parallel).
- Akzeptanz 6: `go test -race -count=50 -cpu 1,4,16 -run 'TestConcurrent' ./core/internal/inbox` → ok (167 s, Last bis 34). `-race` braucht cgo, das Alpine-Image von `scripts/go-run` hat keinen C-Compiler; gelaufen im Image `golang:1` mit `CGO_ENABLED=1`.
- Akzeptanz 7: kein `testTimeout` geändert; die einzige neue dateibezogene Maßnahme ist `warmUp` in `beforeAll` (Punkt 3), Messung im Commit 6deb8f2.
- Akzeptanz 8: Testzahl `web/app` 858 → 888, sonst unverändert (imkerei 1311, chat 146, topbar 123, ui 42).
- Nur geprüft: chat `src/i18n.test.tsx` 20/20, topbar `src/topbar.test.ts` 20/20 (je `LOAD=4`).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **admin-inbox war hier nicht reproduzierbar:** `LOAD=4 SHUFFLE=1` und auch `LOAD=12` waren vor der Änderung 20/20 grün. Der Kaltstart ist aber gemessen (erster Test 164 bis 268 ms gegenüber einem Median von 31 bis 45 ms, mit Aufwärmen 62 bis 96 ms). Dasselbe Ausfallbild (erster Test > 5000 ms, danach alle übrigen als Folgefehler) trat im Parallellauf bei `admin-mail.test.tsx` auf. Deshalb hat auch diese Datei `warmUp` bekommen, mit eigener Messung. Bei `admin-modules-manage` brachte `warmUp` messbar nichts (der erste Test rendert selbst mehrere Apps), dort habe ich es nicht eingesetzt.
- **Variante B statt A:** In den Parallelläufen war die Fehlerquote gleich (je 1/3 rot, beide Male `web/imkerei/src/i18n.test.tsx`). Allein ist B schneller (36 s gegenüber 44 bis 45 s). Die Last durch die anderen Jobs schwankte stark (15 bis 147), die Laufzeiten mit Parallellauf sind deshalb verrauscht.
- **batch.test.tsx:** Neben der einen Teststelle hat sich auch die Importzeile geändert (`until as waitUntil`). Ohne Import geht es nicht, und die Datei hat schon ein lokales `until(check, rounds)`, deshalb der Alias.
- **Offen (Folgejob-Kandidat, nicht angefasst, weil laufende Imkerei-Jobs die Datei mitändern):** `web/imkerei/src/i18n.test.tsx` hat dasselbe Muster wie früher `admin-modules-manage`: viele Apps in einem Test, die bis `afterEach` gerendert bleiben. Ohne Worker-Begrenzung war die Datei in 3 von 6 Läufen rot, im Endstand in 0 von 6. Außerdem stehen in der Doku unter „Offen“: `admin-modules-manage` „has no "Add module" …“ (mehrere Apps in einem Test) und `web/app/src/i18n.test.tsx` (einmal rot ohne Worker-Begrenzung).
- Unter Linux tritt der Rename-Fehler nicht auf (POSIX-`rename` ist atomar). Belegt ist die Behebung deshalb durch den neuen Test mit eingesetzter Rename-Funktion. Ein Lauf unter Windows steht noch aus.
- Für die Messungen musste ich im WT `pnpm install --frozen-lockfile` ausführen, `web/node_modules` fehlte dort.

## Runde 2
Status: FERTIG
Commits: 934528e tests: keep flaky-repeat logs in .cache, simplify rename retry loop
Geändert:
- `scripts/flaky-repeat` – Protokolle roter Läufe jetzt unter `<repo>/.cache/flaky/run.XXXXXX` (`mkdir -p` + `mktemp -d`), durch die vorhandene `.gitignore`-Ausnahme für `/.cache/` abgedeckt; Kopfkommentar angepasst.
- `docs/tests-unter-last.md` – Ablageort der Protokolle beschrieben (`.cache/flaky/`, Aufräumen von Hand).
- `core/internal/inbox/files.go` – `moveIn` mit fester Schleife `for try := range tries` (Pause vor jedem Wiederholversuch), Warnung und Fehler nach der Schleife; Verhalten gleich (5 Versuche, 150 ms, Log nur `sha256` und `tries`=5, Fehler mit `%w`).
- `web/app/src/test/render.tsx` – Kommentar, warum `warmUp` `vi.unstubAllGlobals()` aufruft.
Prüfungen: ./scripts/check – grün. Zusätzlich `go test -count=3 -run 'TestCommitRenameRefused|TestConcurrent' ./core/internal/inbox/` grün; `scripts/flaky-repeat` von Hand mit einem grünen Lauf (Ordner wird entfernt) und einem absichtlich roten Wegwerftest (Protokoll unter `.cache/flaky/run.*`, Exit 1) geprüft, Wegwerftest und Protokoll danach gelöscht.
Review-Punkte:
- Security 1 (Protokolle unter `$TMPDIR`) – behoben.
- Code 1 (`moveIn`-Schleife lesbarer) – behoben, ohne Verhaltensänderung.
- Code 2 (Kommentar zu `vi.unstubAllGlobals()` in `warmUp`) – behoben.
Hinweise für Reviewer: In `moveIn` hält `err` nach der Schleife den Fehler des letzten Renames; `tries` im Log ist wie vorher 5.
