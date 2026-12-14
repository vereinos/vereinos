## Runde 1
Status: FERTIG
Commits:
- d47a5f8 Preload the lazy terminal page before its tests
- dc10edb Give every browser check test its own screenshot folder

Geändert:
- `web/app/src/pages/admin-terminal.test.tsx`: `beforeAll` lädt `@/pages/admin-terminal` vor und rendert die Seite einmal, bis `data-terminal-page="intro"` steht. Dafür gibt es einen Helfer `phaseOf(page)`, und `phase()` nutzt ihn. Alle `expect`s sind unverändert, und `until()` zählt weiter 50 Takte.
- `web/app/src/test/render.tsx`: `warmUp(path, rights, ready?)` hat einen optionalen dritten Parameter. Mit `ready` rendert es, bis die Bedingung gilt. Die Schranke liegt bei 10 000 `flush()` und hält nur eine Seite auf, die nie fertig wird. Ein langsamer Import braucht weit weniger, mit 200 ms Verzögerung etwa 100 bis 200 Takte. Ohne `ready` verhält sich `warmUp` wie bisher.
- `web/e2e/src/shots.ts` (neu, ohne Playwright): `slug()` ist unverändert hierher umgezogen. Dazu kommen `testFolders(titles)` (Slug je Titel, gleiche Slugs bekommen in Dateireihenfolge `-2`, `-3` …), `folderMap(files)` (Test-ID → Ordner) und die Klasse `Shots` (Pfade `screenshots/<ablauf>/<projekt>/<test>/NN-<schritt>.png`, Nummern je Test ab 01, `failure()` → `NN-fehler.png` im selben Ordner).
- `web/e2e/src/shots.test.ts` (neu): Es prüft alle Punkte aus Kriterium 5, außerdem gleiche Titel, Kollisionen mit Suffixen und `folderMap` über zwei Dateien.
- `web/e2e/src/check.ts`: Konstruktor, `check()` und der Fehler-Screenshot nutzen jetzt `Shots`. Der Ordner des Tests wird zu Beginn jedes Versuchs geleert (Retry). Den Ordnernamen liest der Test aus `shot-folders.json`. Fehlt die Datei, etwa bei einem anderen Reporter, gilt `slug(info.title)`.
- `web/e2e/src/report.ts`: Nur `onBegin` ist neu. Es schreibt `shot-folders.json` (Test-ID → Ordner, je Datei in Dateireihenfolge über `folderMap`). Die Pfade aus den Anhängen übernimmt der Reporter weiter unverändert.
- `web/e2e/src/report.test.ts`: Die Fixture-Pfade folgen dem neuen Schema (`shot`, `A_SHOT`, `B_SHOT`).
- `web/e2e/package.json`: `src/shots.test.ts` ist im `unit`-Skript eingetragen.
- `docs/browserpruefung.md`: Ergebniszeile, Abschnitt „Screenshot“ und Schritt 2 unter „Fehler verstehen“ beschreiben jetzt den Unterordner je Test, die `-2`-Regel, das Leeren beim Retry und `shot-folders.json`.

Prüfungen:
- `./scripts/check`: grün (Exit 0, „✓ all checks passed“, kein `# skipped` ungleich 0). `pnpm test` und `pnpm typecheck` laufen darin mit.
- `pnpm --filter @vereinos/e2e unit`: 50/50 grün, `report.test.ts` eingeschlossen. `typecheck` ist grün.

Messungen Teil 1 (24 Kerne, Linux, parallel liefen andere Fabrik-Jobs):
- **Vorher** (Stand f2e5da1, unverändert): `LOAD=4 scripts/flaky-repeat app src/pages/admin-terminal.test.tsx 30` ergab **30/30 grün**. Zusätzlich liefen 20 Läufe mit `LOAD=16` und ergaben ebenfalls 20/20 grün. Etwa ab Lauf 12 dieser Serie lag die Änderung schon im Worktree, aussagekräftig sind also nur die ersten rund 11 Läufe. **Durch Last ließ sich der Fehler auf diesem Rechner nicht reproduzieren.**
- **Ursache, aus dem Code und durch die Gegenprobe belegt:** `app.tsx` lädt die Seite mit `lazy(() => import('@/pages/admin-terminal'))`. Den kalten Import löst der erste Test der Datei aus. `openPage()` wartet mit `until()` nur 50 Takte (`flush()` = `setTimeout(0)` in `act`), nicht auf den Import. Unter Last braucht der Import mehr Takte, und der Test sieht dann noch den Suspense-Fallback („Wird geladen …“).
- **Gegenprobe** (nur lokal, nicht committet, danach zurückgesetzt, `git diff app.tsx` ist leer): Im Lazy-Import von `app.tsx` stand vor dem `import(…)` testweise `new Promise((r) => setTimeout(r, 200))`.
  - Mit `beforeAll`: **49/49 grün**.
  - Ohne `beforeAll`: **2 rot** mit `Error: no intro; page: … Wird geladen …`. Das sind der erste Test („runs intro → …“) und, weil die 200 ms über ihn hinaus reichten, auch der zweite („explains the end idle“). 47 waren grün.
- **Nachher:** `LOAD=4 …admin-terminal.test.tsx 30` ergab **30/30 grün** (Last 13). Mit `LOAD=4 SHUFFLE=1 …` waren es ebenfalls **30/30 grün** (Last 10).
- Weitere Laufzeitabhängigkeiten in der Datei: keine. Echte `setTimeout`s gibt es nur im Fake-Timer-Block „a request of the shell“, `findBy*` und `waitFor` kommen nicht vor. `flush()` (`setTimeout(0)`) ist an Takte gebunden, nicht an Wanduhrzeit.

Browsercheck (Docker), Teil 2:
- `./scripts/browsercheck --selftest`: **Exit 1**, das ist für den Selbsttest das richtige Ergebnis. Erkannt wurden csp, console, axe und overflow sowie der absichtlich gescheiterte Test. Es gibt getrennte Ordner `screenshots/selftest/selftest/selbsttest/01-prufseite.png` und `…/selbsttest-absichtlich-gescheitert/01-prufseite.png` + `02-fehler.png`. Jeder `screenshot` eines Befunds in `report.json` existiert als Datei, und kein Pfad gehört zu zwei Tests, weil der Ordner jedes Tests im Pfad steht.
- `./scripts/browsercheck --core --flow core/module-update`: **Exit 0**, 16 Tests bestanden. Je Projekt gibt es 4 Testordner, darunter `update-scheitert-mit-consent-required` und `update-scheitert-mit-not-newer` aus der Schleife. Jeder Ordner zählt ab `01`.
- Ausgaben liegen in `WT/.cache/browsercheck/{selftest2,core-module-update}`. Keine Datei gehört root.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung von der Spec, mit Begründung:** Die Eindeutigkeit der Slugs braucht alle Tests einer Datei in ihrer Reihenfolge. Das `TestInfo` im Worker kennt aber keine Geschwister-Tests. Mein erster Versuch war ein Proxy um `test()`, der die Titel beim Laden der Datei sammelt. Damit zeigte im Selbsttest jeder Test auf `src/check.ts` statt auf die Spec-Datei („Ablauf ../src/check“, Exit 2): Playwright bestimmt den Ort eines Tests aus dem Aufrufstapel, und der Proxy-Rahmen lag dazwischen. Deshalb verwerfe ich den Ansatz. Jetzt legt der Reporter in `onBegin` über die öffentliche API (`suite.suites → project → file.allTests()`) die Ordner fest. Er schreibt sie nach `<out>/shot-folders.json`, und das Fixture liest sie anhand von `info.testId`. Die Pfadbildung bleibt in der reinen Funktion in `shots.ts`. `report.ts` bekommt nur diese wenigen Zeilen in `onBegin`, die Pfade in Befunden übernimmt es unverändert. Ein Nebeneffekt: Gleiche Titel in verschiedenen `describe`-Blöcken bekommen nach Position ebenfalls `-2`.
- `slug()` ist unverändert umgezogen. Es entfernt diakritische Zeichen (`Ü` → `u`, `ß` → `ss`) und schreibt Umlaute nicht als `ue` aus. Die Tests prüfen genau das, und die Dateinamen der Schritte bleiben wie bisher.
- Der Ordner wird bei jedem Versuch geleert, nicht nur bei `info.retry > 0`. Das ist gleichwertig und einfacher. Der Pfad besteht nur aus `flowOf()`, dem Projektnamen und dem Slug (`[a-z0-9-]`), es gibt also keine Traversierung.
- Den Fall „kalter dynamischer Import“ in `docs/tests-unter-last.md` habe ich bewusst nicht ergänzt. Laut Spec steht er unter „Später“.

## Runde 2
Status: FERTIG
Commits: a989115 Accept only slug folders from shot-folders.json
Geändert:
- `web/e2e/src/shots.ts`: Neue reine Funktion `folderFor(folders, id, title)`. Sie übernimmt einen Eintrag aus `shot-folders.json` nur, wenn er ein String ist und `/^[a-z0-9-]+$/` erfüllt. Sonst gilt `slug(title)`, ebenso wenn die Datei kein Objekt enthält. Neu ist außerdem `isBelow(root, dir)`, das prüft, ob `dir` aufgelöst echt unter `root` liegt.
- `web/e2e/src/check.ts`: `folderOf` nutzt `folderFor`. Gespeichert wird nur eine Datei, die gelesen und geparst werden konnte. Nach einem Fehlschlag liest der nächste Test sie erneut. Vor `rmSync` prüft der Konstruktor mit `isBelow(<out>/screenshots, dir)` den Pfad und wirft andernfalls einen Fehler, statt zu löschen.
- `web/e2e/src/shots.test.ts`: Zwei tabellengetriebene Tests. Der erste prüft `folderFor` mit gültigem Slug, `../../..`, Großbuchstaben, leerem Wert, Zahl, `x/y`, fehlender ID und kaputtem Dateiinhalt. Der zweite prüft `isBelow` mit Unterordner, Wurzel selbst, `..`, Nachbarordner mit Präfix, Traversierung und absolutem Pfad.
- `web/app/src/pages/admin-terminal.test.tsx`: Der explizite `import()` im `beforeAll` ist entfernt. `warmUp` rendert, bis `phaseOf(page) === 'intro'` gilt, und lädt dabei den Lazy-Chunk ohnehin. Der Kommentar sagt das jetzt.
Prüfungen: `./scripts/check` grün (Exit 0, „✓ all checks passed“, `# skipped 0`, e2e-unit 52/52). Das Protokoll liegt in `WT/.cache/check-r2.log`.
Review-Punkte:
- Security 1 (Ordnernamen ungeprüft, `rmSync`): behoben, Regex-Prüfung und Prüfung „unter screenshots/“ vor dem Löschen.
- Code 1 (Fehlschlag dauerhaft als `{}` gecacht): behoben, gespeichert wird nur bei Erfolg.
- Code 2 (redundanter `import()` im `beforeAll`): behoben, entfernt.
Hinweise für Reviewer: `isBelow` vergleicht nur lexikalisch über `path.resolve`, Symlinks werden nicht aufgelöst. Laut Security-Review aus Runde 1 genügt das, weil `rmSync` Symlinks im Ordner nicht folgt. Ein Browsercheck in Docker lief in dieser Runde nicht, denn das Verhalten ändert sich nur für ungültige Einträge.
