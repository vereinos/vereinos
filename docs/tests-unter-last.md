# Tests unter Last

Manche Tests waren einzeln grün, im Gesamtlauf (`./scripts/check`, `cd web && pnpm test`) oder auf langsamen Rechnern aber immer wieder rot. Diese Seite beschreibt, wie man so einen Test reproduziert, und hält je Test fest, was vor der Änderung gemessen wurde und woran es lag. Die Regel dahinter: erst reproduzieren, Ursache benennen, dann beheben. Ein höheres Zeitlimit ist keine Behebung.

## Reproduzieren

### Oberfläche (vitest)

```sh
scripts/flaky-repeat <paket> <testdatei> [läufe]      # Standard: 20 Läufe
scripts/flaky-repeat app src/pages/admin-inbox.test.tsx
LOAD=4 scripts/flaky-repeat imkerei src/batch.test.tsx 20             # je Lauf 4 weitere Läufe derselben Datei als Last
LOAD=4 SHUFFLE=1 scripts/flaky-repeat app src/pages/admin-inbox.test.tsx 20   # zusätzlich jedes Mal eine neue Reihenfolge
```

Das Skript ruft im Paket (`web/<paket>` für den Kern, `modules/<paket>/web` für ein Modul) N-mal `pnpm exec vitest run <datei>` auf. `LOAD=n` startet zu jedem Lauf n weitere Läufe derselben Datei, die nur Last erzeugen und nicht mitzählen. `SHUFFLE=1` hängt `--sequence.shuffle` an. Am Ende steht `x/N grün`. Exit 1 heißt: mindestens ein Lauf war rot. Die Ausgaben der roten Läufe bleiben unter `.cache/flaky/` in der Repo-Wurzel (nicht in Git), die letzte Zeile nennt den Ordner. Aufräumen von Hand, wenn sie nicht mehr gebraucht werden. Läuft auch in Git Bash.

Eine einzelne Datei erzeugt auf einem großen Rechner oft zu wenig Last. Am zuverlässigsten zeigt sich das Problem, wenn zwei Gesamtläufe gleichzeitig laufen: `cd web && pnpm test` in zwei Terminals.

### Kern (Go)

```sh
go test -race -count=50 -cpu 1,4,16 -run TestConcurrentDeliverSameKey ./core/internal/inbox
```

`-race` braucht cgo. Ohne lokales Go geht das nicht mit `scripts/go-run`, weil dessen Alpine-Image keinen C-Compiler hat. Es geht aber mit dem Debian-Image `golang:1` und `CGO_ENABLED=1`.

## Muster

Was sich bei den Fällen unten bewährt hat, in der Reihenfolge, in der man danach suchen sollte:

- **Deterministische Test-Logger.** Wer im Log nach kurzen Ziffern sucht („4711“, „913“), darf dort keine Uhr haben: Der Test-Logger lässt `time` weg und setzt `duration_ms` auf einen festen Wert (`ReplaceAttr` in den `slog.HandlerOptions`). Zufällige IDs (UUIDs) werden vor der Suche durch einen Platzhalter ersetzt, wenn der Test sie vorher selbst geprüft hat. Die Marker-Suchen bleiben.
- **`warmUp` in `beforeAll`.** Der erste Test einer Datei trägt sonst den Kaltstart (JIT, i18n, erste Komponenten). `warmUp(path, …)` rendert die Seite einmal und baut sie ab (`web/app/src/test/render.tsx`, `modules/spenden/web/src/test/helpers.tsx`).
- **`until`/`eventually` statt fester `flush()`-Zahl.** Vor dem ersten Zugriff auf einen Knopf, Dialog oder eine gesendete Anfrage wartet der Test auf genau diesen Zustand. Abwesenheit wird erst auf einer fertig geladenen Seite geprüft. Gemessen wird mit `performance.now()`.
- **Fixtur statt vieler Klicks.** Ein Zustand, der nur Voraussetzung ist (19 Regelzeilen), kommt aus den Testdaten; der Test klickt nur den Schritt, um den es geht. Viele gleichartige Klicks, deren Zwischenstände niemand prüft, laufen in einem `act()`.
- **Fokus per Effekt statt Timer.** Ein `setTimeout(0)` im Produktcode, der auf einen Commit von React wartet, ist ein Wettlauf: Der Scheduler rendert in einer eigenen Makrotask. Ein Effekt läuft dagegen garantiert nach dem Commit. Aber: Ist die Komponente schon abgebaut, wenn der Wunsch kommt (nach einem `await`), läuft kein Effekt mehr; dann gilt der Wunsch sofort. Tests dafür brauchen einen Server, der verzögert antwortet (`FakeServer.delay`); in Mikrotasks antwortend verdeckt er den Fall.
- **`Retry-After` aus der Antwort.** Ein Ablauf, der nach einem 429 wartet, liest `Retry-After` der Antwort und zählt ab ihrem Eintreffen (`web/e2e/src/retry-after.ts`), nicht feste Sekunden ab dem Moment, in dem er die Meldung bemerkt.
- **Aufräumen im `finally`.** Ein Ablauf, der geteilte Daten (alle Projekte nutzen eine Datenbank) vorübergehend ändert, stellt sie auch bei einem Fehler wieder her; sonst scheitern die übrigen Projekte als Folgefehler an einer Stelle, die mit der Ursache nichts zu tun hat.

## Gemessen

Rechner der Messung: 24 Kerne, Linux. Auf demselben Rechner bauten gleichzeitig weitere Fabrik-Jobs, die Last (`uptime`, 1-Minuten-Mittel) steht deshalb bei jeder Messung dabei. Vor der Änderung: Stand `6680836`.

### Gesamtlauf: zu viele vitest-Worker

**Vorher:** `cd web && pnpm test`, dreimal hintereinander, während jedes Mal ein zweiter `pnpm test` parallel lief (Last 28 bis 111): **0/3 grün**, die parallelen Läufe ebenfalls 0/3. Rot waren `admin-modules-manage` (5 von 6 Läufen), `admin-mail` (einmal, 19 von 20 Tests), in `modules/imkerei/web` `src/i18n.test.tsx` und viele weitere Folgefehler. Schon ein einzelner `pnpm test` bei Last 12 war rot. Laufzeit 43 bis 49 s, aber nur bis zum Abbruch nach dem ersten roten Paket (`modules/imkerei/web` lief dann gar nicht mehr).

**Ursache:** `pnpm -r test` startet bis zu vier Pakete gleichzeitig. vitest startet in jedem Paket so viele Worker, wie der Rechner Kerne hat (weniger einen), auf 24 Kernen also bis zu 92 jsdom-Prozesse für einen Lauf und 184 für zwei. Die Maschine ist damit vielfach überbucht, und jeder Test braucht ein Vielfaches seiner normalen Zeit.

**Vergleich** (mit den Test-Änderungen unten, je drei Paare aus Lauf und Parallellauf):

| Variante | allein | mit zweitem `pnpm test` | rot |
| --- | --- | --- | --- |
| ohne Änderung (nur die Test-Änderungen) | – | 53 bis 79 s | 3/3 Läufe, 3/3 Parallelläufe |
| A: `pnpm -r --workspace-concurrency=1 test` | 44 s, 45 s | 77, 58, 104 s (Last 62 bis 122) | 0/3 Läufe, 1/3 Parallelläufe |
| B: `test.maxWorkers: '50%'` in jeder vitest-Konfiguration | 36 s, 36 s | 84, 67, 56 s (Last 58 bis 87) | 0/3 Läufe, 1/3 Parallelläufe |

Übernommen ist **B**. Bei gleicher Fehlerquote ist B allein um ein Fünftel schneller. Die Pakete laufen weiter gleichzeitig, und die kurzen Pakete warten nicht auf `web/app`. Beide verbleibenden roten Parallelläufe waren `modules/imkerei/web` `src/i18n.test.tsx` (siehe [unten](#webimkereisrci18ntesttsx-und-mehrere-apps-je-test-in-webapp)).

**Nachher** (Stand dieser Änderung): `cd web && pnpm test` dreimal hintereinander mit parallelem zweiten Lauf: **3/3 grün** in 78, 87 und 71 s, die Parallelläufe ebenfalls 3/3 grün (Last 15 bis 74).

### `web/app/src/pages/admin-modules-manage.test.tsx`, „module management translations“

**Vorher:** In `pnpm test` mit zweitem Parallellauf rot in 5 von 6 Läufen (Last 28 bis 111), auch allein bei Last 12. Der Test für `de` lief in die 5000 ms, der für `en` scheiterte danach nach 200 bis 600 ms mit `expected null not to be null`. `LOAD=4 scripts/flaky-repeat app src/pages/admin-modules-manage.test.tsx 20` war bei Last 0,5 bis 5 dagegen 20/20 grün.

**Ursache:** Ein einziger Test renderte in einer Schleife die ganze `App` für jeden `JOB_CODES`-Eintrag und drei Endzustände, und erst `afterEach` baute die 15 Wurzeln ab. Alle früheren Apps liefen samt Job-Abfrage und DOM weiter, darum dauerte der Test schon im Leerlauf 0,5 s und unter Last über 5 s. Der `en`-Test war ein Folgefehler, weil der abgebrochene `de`-Test im Hintergrund weiterlief.

**Behebung:** je ein Test pro Code und Endzustand (`it.each`) und einer für die Dialoge, in beiden Sprachen. Jeder Test prüft weiterhin `missing` auf leer, also sind alle `JOB_CODES` in de und en abgedeckt. Aus 2 Tests wurden 32, jeder dauert 30 bis 100 ms.

**Nachher:** `LOAD=4 scripts/flaky-repeat app src/pages/admin-modules-manage.test.tsx 20`: 20/20 grün (Last 36).

### `web/app/src/pages/admin-inbox.test.tsx` (und `admin-mail.test.tsx`)

**Vorher:** `LOAD=4 SHUFFLE=1 scripts/flaky-repeat app src/pages/admin-inbox.test.tsx 20`: 20/20 grün (Last 5), mit `LOAD=12` ebenfalls 20/20 (Last 14 bis 30). Hier war der Fehler nicht zu reproduzieren. Genau das beschriebene Bild zeigte aber `admin-mail.test.tsx` in einem Parallellauf: Der erste Test lief in die 5000 ms (5396 ms), danach scheiterten alle 19 übrigen Tests innerhalb von 20 bis 120 ms.

**Ursache:** ein Kaltstart. Der erste Test einer Datei trägt das erste Rendern: JIT, erster Durchlauf von i18n und den Komponenten. Gemessen (`--reporter=json`, Dateireihenfolge, je 5 bzw. 3 Läufe, Last 20 bis 40):

| Datei | erster Test | Median der übrigen |
| --- | --- | --- |
| `admin-inbox`, ohne Aufwärmen | 164 bis 268 ms | 31 bis 45 ms |
| `admin-inbox`, mit Aufwärmen | 62 bis 96 ms | 31 bis 46 ms |
| `admin-mail`, ohne Aufwärmen | 194 bis 263 ms | 36 bis 52 ms |
| `admin-mail`, mit Aufwärmen | 88 bis 97 ms | 31 bis 37 ms |

Mit `--sequence.shuffle` ist immer der Test langsam, der gerade zuerst läuft, egal welcher. Zustand, der zwischen Tests überlebt, gibt es im normalen Ablauf nicht: `setup.ts` leert `localStorage` und nimmt Mocks und Stubs zurück, jede App bekommt eine eigene i18n-Instanz, und `afterEach` baut die Wurzeln ab, also enden auch ihre Intervalle. Die Folgefehler entstehen erst durch den Abbruch: vitest bricht den zu langen Test nicht ab, er läuft weiter und überlappt mit dem nächsten („overlapping act() calls“).

**Behebung:** `warmUp(path)` aus `web/app/src/test/render.tsx` in `beforeAll` rendert die Seite einmal und baut sie wieder ab. Der Kaltstart zählt dann nicht mehr zum Zeitlimit des ersten Tests. Kein `testTimeout` wurde geändert.

**Nachher:** `LOAD=4 SHUFFLE=1 scripts/flaky-repeat app src/pages/admin-inbox.test.tsx 20`: 20/20 grün (Last 23).

### `modules/imkerei/web/src/batch.test.tsx`, „a hive that moved away …“

**Vorher:** `LOAD=4 scripts/flaky-repeat imkerei src/batch.test.tsx 20`: **19/20 grün** (Last 6 bis 35), der rote Lauf mit `expected 'Umgezogenes Volk' to be 'Volk 2'`.

**Ursache:** Nach „Auslassen“ (DELETE) lädt die Seite das aktuelle Volk neu (`current.refetch()`). Der Test prüfte direkt nach dem `flush()` von `click`, also nach genau sechs Makrotasks, und unter Last ist das Neuladen dann noch nicht fertig.

**Behebung:** `until(cond, { timeout })` in `modules/imkerei/web/src/test/helpers.tsx` wiederholt `flush()`, bis die Bedingung gilt (Standard 5000 ms). Der Test wartet damit auf die neue Überschrift. `flush()` bleibt unverändert.

**Nachher:** `LOAD=4 scripts/flaky-repeat imkerei src/batch.test.tsx 20`: 20/20 grün (Last 23).

### `modules/imkerei/web/src/batch.test.tsx`, ganze Datei („no label …“)

**Vorher:** Im Gesamtlauf von `./scripts/check` sporadisch rot mit `no label "…"` (Label nicht gefunden), einzeln grün. `LOAD=8 scripts/flaky-repeat imkerei src/batch.test.tsx 20` (Last 14) und `LOAD=24 … 10` (Last bis 43) waren auf diesem Rechner 20/20 und 10/10 grün, der Fehler zeigte sich also nicht direkt. Sichtbar wurde er, als `flush()` vorübergehend weniger Runden drehte: Mit 6 Runden je `flush()`, aber nur einem `flush()` in `renderApp` statt drei waren 4 von 24 Tests rot (`no label "Notizen"`, `no submit button …`), mit je einer Runde 20 von 24.

**Ursache:** Fast jeder Test der Datei griff direkt nach `renderApp`, `click` oder `submit` mit `field()`/`button()` zu oder prüfte Text, ohne auf die Seite zu warten. Damit hing er davon ab, dass eine feste Zahl von Makrotasks (3 × 6 nach dem Rendern, 6 nach einem Klick) reicht, bis `/api/me`, IndexedDB und die Abfragen der Seite fertig sind. Wie viele Runden das braucht, hängt von der Reihenfolge von `setTimeout(0)` und den Rückrufen von fake-indexeddb ab, und die verschiebt sich unter Last. Dazu kommt: Bei der Durchsicht steht die Überschrift des Volks schon da, bevor das Formular geladen ist; ein Test, der auf die Überschrift wartete, fand danach „Notizen“ trotzdem nicht. Außerdem lief das `until` aus `test/helpers.tsx` in dieser Datei nie in sein Zeitlimit: Es maß mit `Date.now()`, und die Datei friert `Date` mit Fake-Timern ein. Das lokale `until` der Datei zählte stattdessen 60 Runden, also wieder eine feste Zahl.

**Behebung (nur Testcode):** `until` misst mit `performance.now()`, das die Fake-Timer für `Date` nicht anhalten. Neu ist `eventually(get)`: ruft `get` (etwa `() => field(root, 'Name')`) so lange, bis es nicht mehr wirft, und wirft nach dem Zeitlimit den letzten Fehler, also weiter `no label "Name"`. In `batch.test.tsx` wartet jeder Test vor dem ersten Zugriff auf den Zustand, den er prüft: `atHive(app, name)` auf Überschrift und Formular des Volks, `apiaryLoaded(app)` auf die Völker des Stands und das Ende der Ladezeile der Sammel-Durchsichten, sonst `until` auf den erwarteten Text, Pfad oder die gesendeten Anfragen. Das lokale `until` mit 60 Runden ist entfallen. Prüfungen auf Abwesenheit (`not.toContain`) stehen erst nach einem Warten auf einen geladenen Zustand, sonst wären sie auf einer halb geladenen Seite wertlos. Kein Test und keine Prüfung ist weggefallen, kein Zeitlimit wurde erhöht.

**Nachher:** Mit vorübergehend verkürzten Runden (1 Runde je `flush()`, 0 bis 3 `flush()` in `renderApp`) wie auch verlängerten (30 Runden je `flush()`, 10 `flush()` in `renderApp`) 24/24 grün, auch mit `--sequence.shuffle`. `LOAD=4 scripts/flaky-repeat imkerei src/batch.test.tsx 20`: 20/20 grün (Last 5 bis 6). `LOAD=8 SHUFFLE=1 scripts/flaky-repeat imkerei src/batch.test.tsx 20` mit gleichzeitig wiederholtem `cd web && pnpm test`: 20/20 grün (Last 24).

### `core/internal/inbox`, `TestConcurrentDeliverSameKey`

**Vorher:** Unter Linux nicht reproduzierbar, denn POSIX-`rename` ersetzt das Ziel atomar. Beobachtet wurde der Fehler unter Windows.

**Ursache:** Liefern zwei Aufrufe denselben Inhalt gleichzeitig, schlägt unter Windows `os.Rename` auf `<sha256>.pdf` fehl, solange der andere Aufruf die Datei gerade anlegt oder geöffnet hält. Der Rückfall `openChecked` griff nur, wenn die Datei in genau diesem Moment schon vollständig da war. Sonst meldete die Zustellung einen Fehler. Das ist ein Fehler im Produktcode, nicht im Test.

**Behebung:** Nach einem abgelehnten Rename prüft `moveIn` in `files.go` erneut, ob die Datei vollständig da ist, und versucht es sonst noch einmal. Das sind bis zu 5 Versuche mit 10, 20, 40 und 80 ms Pause, zusammen 150 ms. Erst dann meldet `moveIn` den eingepackten Fehler und loggt nur den Hash. Der Store hat dafür eine einsetzbare Rename-Funktion. `TestCommitRenameRefused` prüft vier Fälle: sofortiger Erfolg, zwei Ablehnungen und dann eine vorhandene Datei, zwei Ablehnungen und dann ein gelungenes Rename, dauerhafte Ablehnung (Fehler mit `%w`).

**Nachher:** `go test -race -count=50 -cpu 1,4,16 -run 'TestConcurrent' ./core/internal/inbox` grün (Last bis 34).

### `modules/imkerei/web/src/i18n.test.tsx` und mehrere Apps je Test in `web/app`

Betrifft die Übersetzungstests in `modules/imkerei/web/src/i18n.test.tsx`, den Test „has no "Add module" …“ in `web/app/src/pages/admin-modules-manage.test.tsx` und die Tests „renders in X“ in `web/app/src/i18n.test.tsx`.

**Vorher** (Stand `e401fa5`, Last 0,5 bis 8):

| Befehl | Ergebnis |
| --- | --- |
| `LOAD=4 scripts/flaky-repeat imkerei src/i18n.test.tsx 20` | 20/20 grün |
| `LOAD=4 scripts/flaky-repeat app src/pages/admin-modules-manage.test.tsx 20` | 20/20 grün |
| `LOAD=4 scripts/flaky-repeat app src/i18n.test.tsx 20` | 20/20 grün |
| `LOAD=12 scripts/flaky-repeat imkerei src/i18n.test.tsx 10` | 10/10 grün (Last bis 14) |

Mit einer einzelnen Datei war der Fehler auf diesem Rechner auch mit `LOAD=12` nicht zu reproduzieren. Gesehen wurde er bisher nur in Gesamtläufen mit einem zweiten Parallellauf (siehe oben). Einzeln gemessen dauerte „render in de without missing keys“ 1,3 s und „render boxes and actions in de“ 1,3 bis 1,5 s, weil bis zu 17 Apps gleichzeitig gerendert blieben.

**Ursache:** dasselbe Muster wie bei `admin-modules-manage`. Ein Test rendert nacheinander mehrere ganze Apps, und erst `afterEach` baut sie ab. Alle früheren Apps laufen samt Abfragen und DOM weiter, und jede weitere wird langsamer.

**Behebung:** `unmountAll()` in `modules/imkerei/web/src/test/helpers.tsx` und `web/app/src/test/render.tsx` baut alle bis dahin gerenderten Apps ab und entfernt ihre Container. `afterEach` nutzt denselben Helfer, `warmUp` auch. In `modules/imkerei/web/src/i18n.test.tsx` baut `visit()` nach jedem Pfad ab, ebenso jede weitere Folge von `renderApp` in den Tests. „render in X“ ist geteilt: je Pfad × Sprache ein Test (`it.each`, 20 Tests) und je Fehlerzustand × Sprache einer (leer, 500, 403, 0, ohne Netz, 401, je mit den Zuständen davor wie früher in einem Test). In `web/app` prüfen die Tests jede App gleich nach ihrem Rendern und bauen sie dann ab. Jeder Test prüft weiterhin `missing` auf leer. Kein `testTimeout` wurde geändert. Die geteilten Imkerei-Tests dauern einzeln 22 bis 85 ms, „render boxes and actions“ noch 1,25 bis 1,3 s, jetzt aber mit nur einer App zur Zeit.

**Nachher** (Last 0,4 bis 15):

| Befehl | Ergebnis |
| --- | --- |
| `LOAD=4 scripts/flaky-repeat imkerei src/i18n.test.tsx 20` | 20/20 grün |
| `LOAD=4 scripts/flaky-repeat app src/pages/admin-modules-manage.test.tsx 20` | 20/20 grün |
| `LOAD=4 scripts/flaky-repeat app src/i18n.test.tsx 20` | 20/20 grün |
| `LOAD=12 scripts/flaky-repeat imkerei src/i18n.test.tsx 10` | 10/10 grün (Last bis 15) |

### Rollen über Gruppen: `HasRight`

Keine flackernde Prüfung, sondern die Messung aus [Konzept Vereinsstruktur](konzept-vereinsstruktur.md), Risiko 8: Jede Rechteprüfung berechnet die [Rollen über Gruppen](rollen.md#rollen-über-gruppen) neu (Mitglied → Gruppen → Regeln), ohne Cache. Gemessen wird `roles.Service.HasRight` für ein Konto, dessen Mitglied in einigen Gruppen mit gebundener Rolle ist.

```sh
./scripts/go-run go test ./core/internal/roles/ -run '^$' -bench HasRight -benchtime 1000x -count 5
```

**Daten** (`benchClub` in `core/internal/roles/groups_bench_test.go`): 5 000 Mitglieder mit je einem Konto, 200 Abteilungen (20 oben mit je 9 darunter, je eine Beitragsart oben), jedes Mitglied in einer Abteilung, jedes dritte zusätzlich mit Beitragsart in einer zweiten, 50 Regelgruppen (je eine Zeile „mit Unterabteilungen“, jede zweite eine Zeile mit Beitragsart dazu), an jede eine eigene Rolle gebunden. Rechner: 24 Kerne, Linux, Last 0,3; Stand `588f299` plus dieser Änderung.

| Benchmark | Ergebnis (5 Läufe) |
| --- | --- |
| `BenchmarkHasRightThroughGroups` (Recht über eine Gruppe vorhanden) | 167–207 µs je Prüfung |
| `BenchmarkHasRightMissingThroughGroups` (Recht fehlt, alle Gruppen werden ausgewertet) | 163–170 µs je Prüfung |
| `BenchmarkHasRightWithoutBindings` (keine Bindung, nur direkte Rollen) | 8–9 µs je Prüfung |

**Ergebnis:** Unter 0,25 ms je Prüfung, auch wenn das Recht fehlt. Ohne Bindung bleibt es bei einer Abfrage mehr als vorher. Ein Cache ist nicht nötig; ein Seitenaufruf mit einer Handvoll Prüfungen bleibt im einstelligen Millisekundenbereich.

### Last durch Fuzzing (gleichzeitige Fabrik-Jobs)

Die drei folgenden Tests wurden ab und zu rot, wenn mehrere Fabrik-Jobs zugleich `./scripts/check` liefen. Für die Go-Nachweise läuft als reproduzierbare Last daneben `go test -run '^$' -fuzz '^FuzzFrameDecoder$' -fuzztime 300s ./core/internal/termframe` (24 Worker, endet ein Lauf vor dem Test, startet er neu). Die Last (`uptime`, 1-Minuten-Mittel) enthält auch die anderen Jobs auf dem Rechner. Stand vorher: `2cd82d56`. `./scripts/check` blieb unverändert: Darin laufen Tests und Fuzzing nacheinander, die Last kommt von anderen Jobs.

#### `core/cmd/vos-core`, `TestGuestAccountReport`

**Vorher:** `go test -count=50 -run '^TestGuestAccountReport$' ./core/cmd/vos-core` (über `scripts/go-run`, also nicht als root) unter Fuzz-Last: 50/50 grün (Last 12 bis 17), mit `-count=500` 500/500 grün (Last 20 bis 35). Rot war es dabei nie, aber der Fehler zeigte sich im Log: Derselbe Test als root im Container (wie im Docker-Image, wo `/var/lib/vereinos` beschreibbar ist), mit `-count=500` unter Fuzz-Last (Last 28 bis 42): grün, aber 499 Meldungen „recording a finished job failed“, 463 „building a report failed“, 1064 „sql: database is closed“ und 136 „disk I/O error (1802)“. Fast jeder Export-Job lief also nach dem Testende weiter, während der Store schloss und `t.TempDir` verschwand.

**Ursache:** `POST /api/v1/dataexport/accounts/<id>` startet mit 202 einen Job als Goroutine (`dataexport.Manager.run`). `newTestCore` rief nie `Run` auf, also stoppte niemand den Manager. Der Job las und schrieb weiter über den Store, während `storetest` ihn schloss und `t.TempDir` aufräumte; schreibt SQLite dabei Dateien neben `core.db`, meldet das Aufräumen „directory not empty“. Dazu kam: `newTestCore` nahm `config.Defaults()`, also `/var/lib/vereinos` als Datenverzeichnis. Ein Export-Job im Test hätte dort `exports/<id>.tmp` angelegt (als root erfolgreich), ebenso Posteingang und Kern-Update. Der Produktcode ist in Ordnung: `main.go` wartet auf `exports.Run` und schließt den Store erst danach.

**Behebung (nur Testcode):** `newTestCore` registriert ein Cleanup, das `c.exports.Run` mit einem schon abgebrochenen Kontext aufruft (stoppt die Jobs und wartet auf sie). Cleanups laufen rückwärts, also enden die Jobs vor dem Schließen des Stores. Es liest `c.exports` erst beim Aufräumen, so stoppt auch ein ersetzter Manager (`TestDataExportWiring`). Neu ist `testConfig(t)`: die Standardkonfiguration mit `data_dir` in `t.TempDir()`, genutzt von `newTestCore` und allen anderen Tests, die `newCore` aufrufen. `TestTestCoreStaysInTempDir` hält fest, dass das Datenverzeichnis eines Testkerns unter dem Temp-Verzeichnis liegt.

**Nachher:** `-count=50` über `scripts/go-run` unter Fuzz-Last: 50/50 grün (Last 39 bis 44). Als root im Container: `-count=50` 50/50 grün, keine Fehlermeldung (Last 49); `-count=500` 500/500 grün mit 0 Meldungen der vier Arten oben (Last 19 bis 36, 88 s).

#### `core/internal/supervisor`, `TestAgentEnds/second_init`

Die Fehlermeldung des ursprünglichen roten Laufs ist nicht erhalten. Zuerst nennen darum alle Abbrüche von `startAgent`, `until` und `end` (und das Cleanup „agent did not stop“) das Agent-Log und die bisherige Ausgabe (`a.diag()`), `until` dazu die verstrichene Zeit.

**Vorher:** `go test -count=200 -run '^TestAgentEnds$' ./core/internal/supervisor` unter Fuzz-Last:

| Stand | Ergebnis | Last | Dauer |
| --- | --- | --- | --- |
| `2cd82d56`, unverändert | 199/200 grün, 1 rot | 62 bis 110 | 386 s |
| nur mit den neuen Fehlermeldungen | 200/200 grün | 44 bis 87 | 383 s |

Rot war nicht `second_init`, sondern `shell_ignores_SIGHUP`, mit `pty.sock: &{pty.sock 0 16777727 …}`: Der Socket hatte die Rechte `0777` statt `0666`. `second_init` dauerte in allen 400 Läufen höchstens 0,04 s, keine der festen Fristen (5 s, 10 s, 15 s) kam in die Nähe.

**Ursache:** `listenPTY` legt den Socket mit Umask 0 an (also `0777`) und setzt danach `0666`. Ein Socket nimmt Verbindungen an, sobald er lauscht. `startAgent` verband sich darum unter Last schon im Augenblick zwischen Lauschen und `Chmod` und las die Rechte genau einmal. Das trifft jeden Fall von `TestAgentEnds` (alle starten über `startAgent`) und führt über `t.Errorf` erst am Ende zum roten Test, ohne Abbruch. Dass der ursprünglich gemeldete Fehler in `second_init` dieselbe Ursache hatte, ist wahrscheinlich, aber ohne dessen Meldung nicht belegt. Gegenprobe: Mit vorübergehend 100 ms Pause zwischen Lauschen und `Chmod` in `listenPTY` (nicht committet) scheitert der alte Test in jedem Fall an `pty.sock`, der neue ist grün.

**Behebung (nur Testcode):** `startAgent` wartet bis zur schon vorhandenen Frist von 5 s darauf, dass der Socket `0666` hat, statt die Rechte einmal zu lesen; danach meldet es den Fehler wie bisher, mit Log und Ausgabe. Keine Frist wurde erhöht, `idle`, `maxLife` und `grace` der Fälle sind unverändert. Der Produktcode bleibt: `0777` und `0666` geben für einen Socket denselben Zugriff, das Ausführrecht zählt bei Sockets nicht.

**Nachher:** `go test -count=200 -run '^TestAgentEnds$' ./core/internal/supervisor` unter Fuzz-Last: 200/200 grün (Last 66 bis 100, 383 s). Eine Rote-Quote von 1 zu 200 lässt sich mit 200 Läufen nicht sicher ausschließen; die Gegenprobe oben zeigt aber, dass der neue Test genau dieses Zeitfenster verträgt.

#### `modules/finanzen/web/src/budget.test.tsx`, Knopf „Haushaltsplan aufstellen“

**Vorher:** `LOAD=8 scripts/flaky-repeat finanzen src/budget.test.tsx 20` (Kopie des alten Tests): 20/20 grün, bei Last 75 bis 98 mit gleichzeitigem Fuzzing. Unter Last also nicht direkt reproduziert.

**Ursache:** Die Seite zeigt den Leerzustand („Für 2026 gibt es noch keinen Haushaltsplan“) schon, während das Vorjahr noch lädt. Bis dahin steht statt des Knopfs ein Platzhalter (`OfferPlaceholder`). Der Test wartete auf den Titel und suchte den Knopf danach sofort. Dieselbe Lücke hatten drei Tests: „shows the empty state … (AK 1)“, „finanzen.abschliessen shows the buttons“ und „when chosen shows the note …“ (2027).

**Gegenprobe:** Im Fake-Server vorübergehend die Abfrage des Vorjahres um 500 ms verzögert (nicht committet): Der alte Test scheiterte an genau diesen drei Stellen mit `no button or link "Haushaltsplan aufstellen"` (3 von 49 rot), der neue war 49/49 grün.

**Behebung:** An allen drei Stellen wartet der Test mit `eventually(() => button(…))` bzw. `until(() => controls(…).includes(…))` auf den Knopf. Im ersten Test steht die Prüfung, dass „Nachtrag“ fehlt, jetzt nach diesem Warten, also auf der fertig geladenen Seite. Kein Zeitlimit wurde geändert.

**Nachher:** `LOAD=8 scripts/flaky-repeat finanzen src/budget.test.tsx 20`: 20/20 grün (Last 79 bis 88, mit gleichzeitigem Fuzzing).

### Sammeljob 2 (2026-12-02)

Fünf Prüfungen, die in parallelen Fabrik-Builds vereinzelt rot und beim Wiederholen grün waren. Stand vorher: `b2c30e87`. Auf dem Rechner liefen während aller Messungen zwei weitere Fabrik-Builds mit Browserprüfung; die Last steht dabei.

#### Ziffern-Marker im Log (Go)

**Vorher:** `TestFetchStorageNotified` (`modules/finanzen/internal/inbox`) einmal rot mit `log holds "4711"`. Der Test-Logger schrieb JSON mit `time` in Nanosekunden und `duration_ms`; `noSecrets` sucht „4711“ im ganzen Log.

**Ursache (belegt):** Die Uhr steht im Log. Gegenprobe (nicht committet): Ein Handler, der jedem Eintrag die Zeit `…05.947110000` gibt, macht den alten `TestFetchStorageNotified` rot (`fetch_test.go:454: log holds "4711"`), den neuen nicht. Dasselbe mit `duration_ms` = 4711 in `modules/finanzen/internal/api`: alt `TestLogs` und `TestSubCashLogs` rot (`log holds "4711"`), neu grün. Bei der Durchsicht aller Fundstellen kamen zwei weitere Quellen dazu: zufällige UUIDs, die der Test selbst kennt. Im Export von `TestAccountExportErase` steht die ID des Kontos, im Prüfprotokoll von `TestOptionalFieldsNotLogged` (`core/internal/members`) die ID des Mitglieds; in 32 Hex-Zeichen steht „4711“ mit etwa 0,04 % Wahrscheinlichkeit.

**Behebung (nur Testcode):** Die Test-Logger in `modules/finanzen/internal/inbox`, `…/api`, `…/daily` (sucht „98765“), `modules/imkerei/internal/api` und `core/internal/members` lassen `time` weg und setzen `duration_ms` (wo es geloggt wird) auf 0. In `modules/imkerei` ersetzt das die nachträgliche Regex über `duration_ms=`. Vor der Suche ersetzen `TestAccountExportErase` und `TestOptionalFieldsNotLogged` die vorher geprüfte ID durch einen Platzhalter. Kein Marker ist entfallen. Geprüft und unverändert: die Suche im Prüfprotokoll von `core/internal/mcp` (`tools_test.go:427`, nur Werkzeugname, Modul und Ergebnis), die Logs von `inbox` (nach dem Umbau nur feste Felder: Quelle, Zähler, Fehlercode, `duration_ms: 0`).

**Nachher:** siehe [Messwerte Go](#messwerte-go).

#### `modules/spenden/web/src/receipts.test.tsx`

**Vorher:** Neun Zeitüberschreitungen auf einmal in einem Gesamtlauf. Laufzeiten je Test im Leerlauf (`--reporter=json`, je 3 Läufe, Last 8 bis 10; die Datei hat 23 Tests): der erste Test 159 bis 170 ms, die übrigen meist 55 bis 170 ms, „takes at most 50“ 1117 bis 1165 ms.

**Ursache (belegt für die Laufzeit, für den Abbruch vermutet):** Kein `warmUp`, der erste Test trug den Kaltstart. „takes at most 50“ klickte 50 Kästchen einzeln, jeder Klick mit sechs `flush()`-Runden und einem Neuzeichnen der 52 Zeilen. Unter Last reicht das für die 5000 ms, und ein abgebrochener Test läuft weiter und zieht die folgenden mit (Muster `admin-mail`).

**Behebung:** `warmUp(path, prepare, ready)` in `modules/spenden/web/src/test/helpers.tsx`, in `beforeAll` mit `/receipts`, bis „2026-0002“ dasteht. In „takes at most 50“ laufen die ersten 49 Klicks in einem `act()`, geprüft wird danach, dass alle 49 gewählt sind; der 50. Klick und alle Prüfungen zur Grenze bleiben.

**Nachher** (Leerlauf, Last 6 bis 8): erster Test 100 bis 113 ms, „takes at most 50“ 724 bis 820 ms, alle übrigen unverändert. Ein Klick zeichnet die 52 Zeilen neu (etwa 12 ms in jsdom); das ist kein auffälliger Wert. `LOAD=8 scripts/flaky-repeat spenden src/receipts.test.tsx 20`: 20/20 grün (Last 17 bis 43). Zwei `cd web && pnpm test` gleichzeitig: beide grün, darin `receipts.test.tsx` (Last 35 bis 88).

#### `web/app/src/pages/admin-modules-update.test.tsx`

**Vorher:** `open()`, `openUpdate()` und `tick()` verließen sich auf zwei bis drei feste `flush()` und prüften sofort; kein `warmUp`.

**Ursache (belegt):** Gegenprobe mit einem langsamen Server (nicht committet: jede Antwort 15 ms verzögert): die alte Fassung 0/34 grün, die neue 34/34. Mit `flush()` ohne Makrotask (nur `Promise.resolve()`) bleiben beide grün, weil die Stubs sofort antworten; erst ein langsamer Server zeigt die Lücke.

**Behebung:** `until`, `eventually` und `need` in `web/app/src/test/render.tsx` (mit `performance.now()`). `open()` wartet auf die Karte und, mit dem Recht, auf den gelesenen Katalog (Herausgeber auf der Karte); `openUpdate()` wartet auf den Knopf und den Dialog; nach jedem Senden wartet der Test auf die Anfrage, den Fortschritt, das Ergebnis oder die Fehlermeldung. Abwesenheitsprüfungen stehen nach dem geladenen Katalog; ein gesperrter Knopf wird direkt nach seinem Klick geprüft, weil der Dialog sonst in demselben Klick aufginge. `warmUp(PATH)` in `beforeAll`. Kein Test und keine Prüfung entfallen.

**Nachher:** `LOAD=8 SHUFFLE=1 scripts/flaky-repeat app src/pages/admin-modules-update.test.tsx 20`: 20/20 grün (Last 22 bis 70).

#### `web/app/src/pages/admin-group.test.tsx`, „stops at 20 lines“

**Vorher:** 5-s-Zeitüberschreitung unter Last. Im Leerlauf 240 bis 317 ms (3 Läufe, Last 4).

**Ursache (belegt für die Laufzeit):** 19 Klicks auf „Zeile hinzufügen“; jeder zeichnet den Regel-Editor mit allen Zeilen neu (quadratisch) und stößt die entprellte Vorschau an.

**Behebung:** Die Gruppe kommt mit `MAX_RULE_LINES - 1` Zeilen aus der Fixtur (`ruleGroup`), ein Klick führt auf 20; danach wie bisher: Knopf aus, Grund über `aria-describedby`, Entfernen von Zeile 4 gibt ihn frei. Die Renderzeit je Zeile (etwa 7 ms je Klick samt `flush()`) ist unauffällig, keine Backlog-Zeile.

**Nachher:** im Leerlauf 113 bis 121 ms. `LOAD=8 scripts/flaky-repeat app src/pages/admin-group.test.tsx 20`: 20/20 grün (Last 21 bis 22).

#### Fokus nach dem Dialog „Anfangsbestand“ (finanzen, Produktcode)

**Vorher:** Browserprüfung `finanzen/einrichtung`, desktop-dunkel: Nach „Speichern“ im Dialog „Anfangsbestand“ lag der Fokus einmal nicht auf „Anfangsbestand von E3 für 2026 setzen“ (drei parallele Builds).

**Ursache (Wettlauf belegt, das Ereignis im Browser nicht nachgestellt):** `useReturnFocus.restore` (`modules/finanzen/web/src/lib/return-focus.ts`) fokussierte per `setTimeout(0)`. `setOpen(null)` kommt aus dem Rückruf einer Mutation, nicht aus einem Ereignis; React rendert dann über seinen Scheduler in einer eigenen Makrotask. Läuft der Timer vorher, steht der modale `<dialog>` noch, der Knopf ist inert, `focus()` scheitert still, danach verschwindet der Dialog und der Fokus liegt auf `body`. Der neue vitest in `accounts.test.tsx` hält die Uhr an (`vi.useFakeTimers()`, kein Vorrücken) und zeichnet jeden `focus()`-Aufruf mit auf: die alte Fassung scheitert (`expected <body>… to be <button …>`), die neue besteht, und kein `focus()` fällt in eine Zeit mit `dialog[open]`.

**Behebung:** `restore` merkt sich den Wunsch und zeichnet die Komponente neu; ein Effekt des Hooks erfüllt ihn nach dem Commit, also nach dem Schließen des Dialogs (Effekte der Kinder, etwa `ConfirmDialog.close()`, laufen vorher). Kein Timer, keine Wiederholung. Ist die Komponente schon abgebaut, wenn `restore` kommt (Haushaltsplan „Verwerfen“ und „Wiederöffnen“ bestätigen rufen es erst nach `await refresh()`, und das Neuladen hat den Teil entfernt), gibt es keinen Commit mehr, auf den zu warten wäre: Der Hook merkt sich in einem Ref, ob er eingehängt ist, und gibt einen verlorenen Fokus sofort an den Rückfall bzw. die Überschrift der Seite (`#main h1`); hat ein anderes Element den Fokus, bleibt er dort. Verschwindet der Knopf erst mit einem späteren Neuzeichnen (die Liste lädt neu) oder die ganze Komponente, bevor die Person woanders hin geklickt oder den Fokus bewegt hat, bekommt ihn der Rückfall; ohne Rückfall die Überschrift der Seite, sodass der Fokus nicht auf `body` fällt. Ein `focusin` auf einem anderen Element oder ein `pointerdown` außerhalb des Knopfs beendet diese Beobachtung (Listener am Dokument, beim Abbau entfernt); `blur` am Knopf zählt nicht, weil Browser es auch beim Entfernen des Knopfs auslösen. finanzen 2026.11.75.

**Runde 2 (Review):** Die erste Fassung hielt beides nicht: Ein `restore` nach dem Abbau tat nichts (Fokus auf `body`, die alte Timer-Fassung gab ihn noch an die Überschrift), und die Beobachtung endete nicht, wenn die Person ins Leere klickte; ein späteres Neuladen zog den Fokus dann an die Überschrift. Die Aussage, alle 14 Aufrufer (Hook-Instanzen) seien unbedenklich, stimmte damit nicht: Nach `await refresh()` rufen `restore` `budget.tsx` (`send`), `closing.tsx` (`Reopen.run`), `approvals.tsx` und `reserves.tsx`; `four-eyes-card.tsx` und `year-card.tsx` im Erfolgsrückruf einer Mutation, also ebenfalls nach dem Warten auf den Server. Die übrigen (`accounts`, `categories`, `setup`, `carry-correction`, `audit`, `closing` `OpenYear`) rufen es vor einem Neuladen. Seit Runde 2 ist jeder dieser Wege gleich sicher, weil der Hook den Fall „schon abgebaut“ selbst abdeckt. Belegt mit verzögertem Neuladen (`FakeServer.delay`): `budget.test.tsx` „after a discard over a slow network …“ (Planliste 30 ms) und `closing.test.tsx` „confirming over a slow network …“ (`/api/accounts` 60 ms) scheitern mit der Fassung aus Runde 1 (`condition not met within 5000 ms`, Fokus auf `body`) und bestehen mit der neuen; in `return-focus.test.tsx` scheitern 5 der 15 Tests mit der Fassung aus Runde 1 (Restore nach dem Abbau, Klick auf Text, Fokus auf anderem Element, Listener beim Abbau entfernt). Nebenbei: `focused()` im Hook-Test las `textContent` des fokussierten Elements; liegt der Fokus auf `body`, ist das der ganze Seitentext, der „Seite“ enthalten kann. Er nennt `body` jetzt ausdrücklich.

**Nachher:** `modules/finanzen/web` 45 Dateien mit 1389 Tests grün; `src/lib/return-focus.test.tsx` prüft Knopf, Rückfall, Seitenüberschrift, späteres Verschwinden und das Ende der Beobachtung, alle mit angehaltener Uhr. `./scripts/browsercheck --module finanzen` (Stand `aa6d9e7e`): Exit 0, 100/100 Abläufe grün, 227 Tests (Last 41 bis 13); danach `--flow finanzen/einrichtung` dreimal hintereinander: je 4/4 grün (Last 16 bis 49). Endstand nach Runde 2 (`904f85e9`): `modules/finanzen/web` 48 Dateien mit 1551 Tests grün; `./scripts/browsercheck --module finanzen`: Exit 0, 104/104 Abläufe grün, 235 Tests (Last 35 bis 4).

#### `web/e2e/flows/finanzen-vorjahr/pruefung.spec.ts` und `web/e2e/flows/finanzen/pruefung.spec.ts`: Abstimmung „läuft gerade“

**Vorher:** `reconciledOnPage` (Vorjahr) wartete nach der Meldung „läuft gerade“ fest 5 s und fragte höchstens viermal erneut; `Retry-After` las es nicht. `reconcileNow` (Abläufe) las `Retry-After`, wartete aber ab dem Moment, in dem es die Meldung sah, ebenfalls höchstens vier Runden; eine weitere Schleife im Vorjahr (`pageFetch` vor dem Festhalten) nahm ohne Kopf 5 s an.

**Ursache (am Code):** Der Server antwortet `429 reconciliation_busy` mit `Retry-After: 5` (`modules/finanzen/internal/api/auditreconcile.go`), wenn eine andere Abstimmung läuft (eine zur Zeit, über alle Konten) oder dasselbe Konto vor weniger als 5 s eine beendet hat (`inbox.Fetcher.Reconcile`). Die vier Projekte des Vorjahrs melden sich alle als Ina an: Sie teilen die Ruhezeit des Kontos, und unter Last dauert jede Abstimmung länger, sodass vier Runden nicht reichen müssen. Die Rundenzahl war eine Vermutung, keine Eigenschaft des Servers.

**Behebung:** `restOf` in `web/e2e/src/retry-after.ts` rechnet die Wartezeit aus `Retry-After` der 429-Antwort, gezählt ab ihrem Eintreffen (ein 429 ohne `Retry-After` in Sekunden ist ein Fehler, keine Schätzung); Unit-Test `src/retry-after.test.ts`. `reconciledOnPage` merkt sich die letzte Antwort der Abstimmung (`page.on('response')`, vor dem ersten Aufruf angemeldet), wartet deren Rest ab und wartet nach „Erneut abgleichen“ auf die neue Antwort, bevor es das Ergebnis liest. Eine andere Fehlermeldung als 429 bricht mit dem Status ab, statt erneut zu fragen. Der erste Lauf mit dieser Fassung (`.cache/browsercheck/20261204T100330Z`, desktop-hell) zeigte, was die alte Schleife verdeckt hatte: Direkt nach „Erneut abgleichen“ (Aufrufer mit der festen Ruhepause von 5 s) las sie noch den Stand vor dem Klick und brach mit `the reconciliation failed: 200` ab; die alte Fassung hatte in diesem Fall einfach 5 s gewartet und noch einmal gefragt. Jetzt klickt `reconcileAgain`, wartet auf die Antwort und darauf, dass der Abschnitt nicht mehr `aria-busy` ist, und `reconciledOnPage` liest das Ergebnis erst dann. Beide Schleifen fragen ohne feste Rundenzahl, solange der Test Zeit hat; kein Zeitlimit ist angehoben.

**Nachher:** `./scripts/browsercheck --module finanzen` auf `904f85e9`: Exit 0, 104/104 Abläufe grün, darin `finanzen/pruefung` und `finanzen-vorjahr/pruefung` in allen vier Projekten (Vorjahr 413 s, Last 35 bis 4). Unit-Test `web/e2e/src/retry-after.test.ts` grün in `./scripts/check`.

#### `web/e2e/flows/finanzen/eingangskorb.spec.ts`, „Stichtag ändern später“

**Vorher:** Lauf `20261202T103534Z` des Jobs F3a-v (zwei parallele Builds): In drei von vier Projekten lief `waitForResponse` auf `POST /api/inbox/sources/ehrenamt/cutoff` nach „Weiter“ in das `actionTimeout` von 10 s; danach stand der Stichtag von Ehrenamt auf dem 31.12., und `eingangskorb-verknuepfen` scheiterte in allen vier Projekten. Der Bericht dieses Laufs liegt nicht mehr vor.

**Ursache (für die drei Zeitüberschreitungen belegt, für den ersten Abbruch nicht):** Das Ändern des Stichtags holt nichts ab: `Store.ChangeCutoff` (`modules/finanzen/internal/store/inboxcutoff.go`) ordnet in einer Transaktion nur die Zeilen der Quelle neu ein, ohne Netz. Gewartet wurde auf eine Anfrage, die nie ging: Der Dialog (`modules/finanzen/web/src/components/inbox-cutoff.tsx`) schickt nichts, wenn der neue Tag dem gespeicherten gleicht, und zeigt „gleicher Tag“. Der Stichtag stand also schon auf dem 31.12., weil ein Projekt vorher zwischen „später“ und „früher“ abgebrochen war und ihn so hinterließ. Warum dieses erste Projekt abbrach, lässt sich ohne den Bericht nicht belegen.

**Behebung:** Die beiden Stichtagsänderungen laufen in `restoringCutoff`: Bricht ein Schritt ab, setzt `finally` (noch unter der Sperre `finanzen-inbox`) den Stichtag über die API auf den Wert vor dem Schritt zurück; ein Fehler dabei wird neben dem ursprünglichen gemeldet, nie statt seiner. Damit scheitern die übrigen Projekte und `eingangskorb-verknuepfen` nicht mehr als Folgefehler. Zugesagt ist nur das Aufräumen: Der erste Abbruch selbst bleibt möglich, und läuft der ganze Test in sein Zeitlimit, ist die Seite weg, bevor `finally` läuft. Kein Zeitlimit angehoben, kein `retry`.

**Nachher:** `./scripts/browsercheck --module finanzen` auf `904f85e9`: Exit 0, 104/104 Abläufe grün, darin `finanzen/eingangskorb` und `finanzen/eingangskorb-verknuepfen` in allen vier Projekten (Last 35 bis 4). Der Aufräumpfad im `finally` ist nur am Code geprüft, ohne Gegenprobe.

#### Messwerte Go

Über `scripts/go-run`, Stand der Änderung. Der Befehl der Spezifikation (`go test -count=50 ./modules/finanzen/internal/inbox ./core/internal/members ./modules/finanzen/internal/api ./modules/imkerei/internal/api`) läuft auf diesem Rechner unter Fremdlast länger als die 10 Minuten, die `go test` einem Paket-Binary standardmäßig gibt (50 Durchläufe von `finanzen/internal/api` dauern über 35 Minuten); er brach deshalb mit `panic: test timed out after 10m0s` ab, ohne dass ein Test rot war. Gemessen wurde darum mit `-timeout` für das ganze Paket; kein Zeitlimit eines Tests ist geändert.

| Befehl | Ergebnis |
| --- | --- |
| `go test -count=50 -timeout 90m ./modules/finanzen/internal/inbox ./core/internal/members ./modules/finanzen/internal/api` | alle drei `ok` (744 s, 1167 s, 2183 s; Last 4 bis 54) |
| `go test -count=50 -timeout 60m ./modules/imkerei/internal/api` | `ok` (1808 s; Last 13 bis 58) |
| `go test -count=50 ./modules/finanzen/internal/daily` | `ok` (Last 14 bis 56) |
| `go test -count=50 -run 'TestLogs$\|TestSubCashLogs\|TestAccountExportErase\|TestRoles$' ./modules/finanzen/internal/api` | `ok` (Last 40 bis 56) |
| `go test -count=50 -run TestLogsHoldNoPersonalData ./modules/imkerei/internal/api` | `ok` |

Beim ersten Lauf fiel in `core/internal/members` eine Prüfung auf, die die Felder der Zeile „members purge“ zählte und dabei `time` mitzählte; sie zählt jetzt drei Felder (`level`, `msg`, `erased`).

### Nur geprüft

| Datei | Befehl | Ergebnis |
| --- | --- | --- |
| `modules/chat/web/src/i18n.test.tsx` | `LOAD=4 scripts/flaky-repeat chat src/i18n.test.tsx 20` | 20/20 grün (Last 25) |
| `web/topbar/src/topbar.test.ts` | `LOAD=4 scripts/flaky-repeat topbar src/topbar.test.ts 20` | 20/20 grün (Last 44) |

In keinem der Gesamtläufe dieser Messung war ein Test aus `modules/chat/web` oder `web/topbar` rot.

## Offen

Zurzeit nichts. Neue Fälle kommen hierher, mit dem Befehl, der sie zeigt.
