# Sammeljob 4: Terminal-Test ohne Ladezeit-Rennen, Screenshots je Test getrennt

## Ziel
`admin-terminal.test.tsx` scheitert unter Last immer noch gelegentlich im ersten Test („no intro“, Seite zeigt „Wird geladen …“). Damit wird `./scripts/check` unzuverlässig. Im Browsercheck überschreiben sich die Screenshots mehrerer Tests derselben Spec-Datei, und ein Befund kann dann auf das Bild eines anderen Tests zeigen. Nach dem Job läuft der Test unabhängig von der Last gleich, und jeder Screenshot-Pfad gehört genau einem Test.

## Umfang
**Teil 1 – `web/app/src/pages/admin-terminal.test.tsx`**
- Vermutete Ursache (vor der Änderung mit `scripts/flaky-repeat` und `LOAD=n` reproduzieren und im Commit nennen): Die Seite ist in `web/app/src/app.tsx` per `React.lazy` + `import('@/pages/admin-terminal')` geladen (eigener Chunk mit xterm). Der erste Test der Datei löst diesen kalten Import aus. `until()` wartet aber nur eine feste Zahl Takte (50× `flush()`) und nicht auf den Import. Unter Last dauert der Import länger, deshalb sieht der Test noch den Suspense-Fallback `admin.loading`. Sammeljob 3 hat nur die Haltezeit im Block `a request of the shell` behoben, nicht das hier.
- Lösung (Annahme): In einem `beforeAll` der Datei wird die Seite vor dem ersten Test geladen. Dazu `await import('@/pages/admin-terminal')` und danach einmal die Terminal-Seite rendern, bis sie die Intro-Phase zeigt; danach `unmountAll()` und `vi.unstubAllGlobals()`, wie bei `warmUp` in `web/app/src/test/render.tsx`. Wenn nötig, bekommt `warmUp` dafür eine Variante mit Wartebedingung. Danach hängt kein Test mehr von der Dauer eines dynamischen Imports ab. Der Lazy-Promise in `app.tsx` ist pro Testdatei nur einmal da und bleibt aufgelöst.
- `until()` bleibt an Takte gebunden, nicht an Wanduhrzeit. Ein längeres Zeitlimit ist keine Lösung. Prüfungen werden weder entfernt noch gelockert.
- Gibt es weitere Laufzeitabhängigkeiten (echte `setTimeout`s außerhalb des Fake-Timer-Blocks, `findBy*`-Timeouts), werden sie im selben Schritt beseitigt und im Bericht genannt.

**Teil 2 – Browsercheck, `web/e2e`**
- Neuer Pfad: `screenshots/<ablauf>/<projekt>/<test-slug>/NN-<schritt>.png`, ebenso `NN-fehler.png`. Den `<test-slug>` erzeugt das vorhandene `slug()` aus dem Testtitel (`info.title`). Das gilt immer, auch bei nur einem Test in der Datei. So bleibt die Regel einfach, und die Doku braucht keinen Sonderfall.
- Haben zwei Tests derselben Datei denselben Slug (z. B. gleiche Titel bis auf Sonderzeichen), wird an die weiteren `-2`, `-3` … angehängt. Grundlage ist die Reihenfolge in der Datei, die Ableitung ist deterministisch.
- Bei einer Wiederholung (Retry) wird der Ordner des Tests am Anfang des Versuchs geleert. Es gilt nur der letzte Versuch, wie schon im Reporter.
- Pfadbildung und Slug-Eindeutigkeit kommen in eine reine Funktion in einem neuen Modul `web/e2e/src/shots.ts`, ohne Playwright-Import. `check.ts` (Konstruktor, `check()`, Fehler-Screenshot) nutzt diese Funktion. `slug()` zieht dorthin um. Unit-Test `web/e2e/src/shots.test.ts` wird im `unit`-Skript von `web/e2e/package.json` eingetragen.
- Bericht: `report.ts` übernimmt die Pfade unverändert. Fixtures in `report.test.ts` werden auf das neue Pfadschema angepasst, wo sie einen echten Pfad nachbilden.
- Doku `docs/browserpruefung.md`: Zeile mit `screenshots/<ablauf>/<projekt>/NN-<schritt>.png` (Ausgabe), Abschnitt „Screenshot `NN-<name>.png`“ und die Schritte unter „Fehler verstehen“ auf den Unterordner je Test umstellen.

## Nicht im Umfang
- Andere flackernde Tests der Oberfläche; Änderungen an `admin-terminal.tsx`, `app.tsx` oder dem Lazy-Laden selbst.
- Änderungen an Prüfungen, Befundarten, Exit-Codes, Aufbau von `report.md`/`report.json` (außer den Pfadwerten).
- Kern, Go-Code, Migrationen.

## Akzeptanzkriterien
1. Reproduktion vorher: `LOAD=4 scripts/flaky-repeat app src/pages/admin-terminal.test.tsx 30` auf dem Stand vor der Änderung, Ergebnis („x/30 grün“) steht im Bericht. Gelingt keine Reproduktion, steht die Ursache mit Begründung aus dem Code im Bericht.
2. Nach der Änderung zeigt derselbe Befehl `30/30 grün`, zusätzlich einmal mit `SHUFFLE=1`. Beide Ergebnisse stehen im Bericht.
3. Gegenprobe (nur im Bericht, nicht committen): Bekommt der Import in `app.tsx` testweise eine künstliche Verzögerung, z. B. `await new Promise(r => setTimeout(r, 200))` vor dem `import`, bleibt der Test grün. Nimmt man das `beforeAll` heraus, scheitert er mit „no intro“.
4. Alle bisherigen `expect`s in `admin-terminal.test.tsx` bleiben erhalten. `pnpm test` und `pnpm typecheck` in `web/` sind grün.
5. `shots.test.ts` prüft: zwei Tests derselben Datei ergeben verschiedene Ordner; gleiche Slugs bekommen `-2`; Schrittnummern zählen je Test ab `01`; der Fehler-Screenshot liegt im Ordner des Tests; Umlaute und `ß` werden zu ASCII.
6. `pnpm --filter @vereinos/e2e unit` ist grün, `report.test.ts` eingeschlossen.
7. Mit Docker: Ein Lauf von `./scripts/browsercheck --selftest` erzeugt für `Selbsttest` und `Selbsttest: absichtlich gescheitert` getrennte Unterordner. Kein Pfad in `report.json` kommt in zwei Tests vor, und jeder `screenshot` eines Befunds existiert als Datei. Ist kein Docker verfügbar, bleibt das ein Schritt für den Approver und wird im Bericht so vermerkt.
8. `docs/browserpruefung.md` nennt nur noch das neue Pfadschema. `grep -n "<projekt>/NN-" docs/browserpruefung.md` liefert keinen Treffer.
9. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Rechte, Endpunkte und Daten bleiben unverändert. Testtitel landen in Pfaden. Sie sind fest im Code und enthalten keine Personendaten oder Geheimnisse. `slug()` lässt nur `[a-z0-9-]` durch, Pfad-Traversal ist also nicht möglich. Die Schwärzung in `report.json`/`report.md` und die Regel „keine Screenshots bei Einrichtung/Anmeldung“ bleiben bestehen. Screenshots enthalten weiterhin nur Testdaten in `.cache/`.

## Später
- Weitere Testdateien mit lazy geladenen Seiten nach demselben Muster prüfen (`docs/tests-unter-last.md` um den Fall „kalter dynamischer Import“ ergänzen).
- Im Bericht Befunde nach Test gruppieren statt nur nach Ablauf.
