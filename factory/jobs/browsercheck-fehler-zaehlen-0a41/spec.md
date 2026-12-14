# Browserprüfung: gescheiterte, abgebrochene und übersprungene Tests richtig zählen

## Ziel
`./scripts/browsercheck` meldet „grün (Exit 0)“, obwohl Playwright-Tests scheitern. Ursache: der Reporter (`web/e2e/src/report.ts`, `onTestEnd`) führt je Ablauf und Projekt nur **einen** `Run` und ersetzt ihn bei jedem weiteren Test derselben Datei. Damit überdeckt ein später fertiger grüner Test einen gescheiterten (beobachtet in `core/module-update`, drei und mehr Tests je Datei). Nach dem Job zählt jeder Test. Exit-Code, `report.md` und `report.json` stimmen mit dem Ergebnis von Playwright überein, und ein Selbsttest hält das fest.

## Umfang
- `web/e2e/src/report.ts`:
  - Der Reporter sammelt Ergebnisse **je Test** (Schlüssel `test.id` + Projekt; bei Wiederholung zählt der letzte Versuch) und fasst sie erst in `onEnd` zu Ablauf × Projekt zusammen, als reine, getestete Funktion (z. B. `mergeRuns`). Ein Ablauf ist in einem Projekt nur grün, wenn **alle** seine Tests `passed` sind und es keine Befunde gibt. Befunde, Hinweise, `allowed`, Screenshots werden zusammengeführt. Für `trace` gilt der erste rote Test.
  - `Run.status` wird `'passed' | 'failed' | 'interrupted' | 'skipped'`. Zuordnung der Playwright-Status: `failed`/`timedOut` → `failed`, `interrupted` → `interrupted`, `skipped` → `skipped`. Zusammengefasst gilt die schlechteste Stufe: failed > interrupted > skipped > passed.
  - Neu in `Run`: `tests: { title, status, error? }[]` (Fehlertext mit `plain()` gekürzt, über `redact` geschwärzt wie alles andere).
  - Hat ein gescheiterter Test keinen `step`-Befund (etwa ein Fehler nach dem Anhängen der Daten), ergänzt der Reporter einen aus `result.error`. Eine rote Zelle zeigt also nie `rot (0)`.
  - `summarize` entscheidet so:
    - Ein Test `failed` → Exit 1.
    - Ein Test `skipped` → Exit 1. Kein Ablauf überspringt planmäßig, also wurde etwas nicht geprüft. Ausnahme wie bisher: mit `--core` nach gescheiterter Einrichtung bleibt Exit 2.
    - Ein Test `interrupted`, ein Gesamtstatus `interrupted` oder `timedout` → Exit 2 („Prüfung abgebrochen, nicht alle Abläufe liefen“).
    - Tests, die `onBegin` (`suite.allTests()`) gemeldet hat, die aber nie in `onTestEnd` ankamen → Exit 2, mit Anzahl.
    - Fehler außerhalb von Tests (`onError`, etwa eine Spec-Datei, die nicht lädt) → Exit 2, gekürzte Meldung in `error`.
  - `flowTable`: Zellen `grün`, `rot (n)`, `abgebrochen`, `übersprungen`, `–`. Die Summenzeile bleibt Ablauf × Projekt. In `tail` steht zusätzlich immer eine Zeile `Tests: X bestanden, Y gescheitert, Z abgebrochen, W übersprungen` (Nullen dürfen fehlen, „bestanden“ nicht). `report.md` bleibt höchstens 40 Zeilen lang.
- Selbsttest im Browser: `web/e2e/flows/selftest.spec.ts` bekommt in derselben Datei zwei weitere Tests. `Selbsttest: absichtlich gescheitert` nutzt `vos`, macht ein `vos.check` und scheitert danach an einem `expect`. `Selbsttest: danach grün` ist kurz und besteht. Der Reporter wertet den Selbsttest nur dann als „ok“, wenn die zusammengefasste Sicht dieser Datei `failed` ist und der absichtliche Test genau einmal als gescheitert zählt. Sonst gilt Exit 2 mit „Selbsttest: gescheiterter Test nicht erkannt“. Die bisherigen vier Befundarten bleiben die Bedingung. `report.selftest` erhält `failed_test_detected: boolean`.
- Unit-Tests in `web/e2e/src/report.test.ts` (node:test, laufen schon in `./scripts/check`), siehe Akzeptanzkriterien.
- `scripts/browsercheck`: Hilfetext (Exit-Zeile, `--selftest`), sonst keine Änderung nötig (der Exit-Code kommt aus `exit-code`).
- `docs/browserpruefung.md`: Exit-Tabelle (übersprungen → 1, abgebrochen/nicht gelaufen/Fehler außerhalb von Tests → 2), Ergebnis-Abschnitt (neue Zellen, Zeile `Tests:`, `tests[]` und `status`-Werte in `report.json`), Selbsttest-Absatz (gescheiterter Test), Zeile in „Fehler verstehen“ für die neuen Exit-2-Meldungen.
- Nachlauf, nur berichten, nichts reparieren: einmal `./scripts/browsercheck --core`, `./scripts/browsercheck` (Imkerei) und `./scripts/browsercheck --module chat`. Das Ergebnis (Exit, rote Abläufe mit Test und Projekt) kommt in `build.md`. Neu rote Abläufe werden als Folgejobs für `factory/backlog.md` vorgeschlagen und nicht in diesem Job behoben.

## Nicht im Umfang
- Reparatur von Abläufen, die durch die strengere Zählung rot werden (Folgejobs).
- Retries einschalten, Parallelität oder Zeitlimits ändern.
- Neue Prüfarten, Änderungen an `allow.ts`, Kern- oder Modulcode, Kern-Migration, neue Abhängigkeiten.

## Akzeptanzkriterien
1. Unit-Test: zwei Tests desselben Ablaufs im selben Projekt, erst `failed`, dann `passed` (und umgekehrt) → Zelle `rot (1)`, `result: findings`, Exit 1, Summe `0/1`.
2. Unit-Test: ein Test `timedOut` zählt wie `failed` (Exit 1). Ein `failed` ohne Anhang und ohne `step`-Befund bekommt einen `step`-Befund mit der Fehlermeldung.
3. Unit-Test: ein Test `skipped` (Modus `flows` und `core` mit grüner Einrichtung) → Exit 1, Zelle `übersprungen`. Mit `--core` und gescheiterter Einrichtung bleibt es bei Exit 2 und der Meldung zur Einrichtung.
4. Unit-Test: ein Test `interrupted`, der Gesamtstatus `interrupted`, ein gemeldeter, aber nie beendeter Test und ein `onError` geben jeweils Exit 2 mit eigener, deutscher Meldung in `report.md`.
5. Unit-Test: `report.md` enthält die Zeile `Tests: … bestanden, … gescheitert …` mit den richtigen Zahlen und bleibt bei 100 Abläufen × 4 Projekten mit gemischten Status höchstens 40 Zeilen lang. Die bestehenden Tests bleiben grün (wo nötig an das neue `Run` angepasst).
6. Unit-Test: Selbsttest ohne erkannten gescheiterten Test (absichtlicher Test fehlt oder ist `passed`) → Exit 2 mit „Selbsttest: gescheiterter Test nicht erkannt“. Mit erkanntem Test → wie bisher.
7. `./scripts/browsercheck --selftest` endet mit Exit 1 und meldet csp, console, axe, overflow sowie den absichtlich gescheiterten Test. `./scripts/browsercheck --flow planung` bleibt Exit 0, sofern der Ablauf grün ist (der absichtliche Fehlschlag färbt Modulläufe nicht rot).
8. Gegenprobe (lokal, nicht committen, Ablauf in `build.md`): in `web/e2e/flows/core/module-update.spec.ts` im **ersten** Test ein `expect(1).toBe(2)` → `./scripts/browsercheck --core --flow core/module-update` endet mit Exit 1, die Zeile `module-update` ist in allen vier Projekten rot. Ohne die Änderung ist sie grün.
9. `./scripts/check` ist grün (inkl. `pnpm --filter @vereinos/e2e unit` und `typecheck`).
10. `docs/browserpruefung.md` beschreibt die neue Zählung, die Status und den erweiterten Selbsttest. Der Hilfetext von `scripts/browsercheck` passt dazu.
11. Der Nachlauf (drei Befehle) steht mit Exit-Code und roten Abläufen in `build.md`.

## Sicherheit & Datenschutz
Keine neuen Daten. Fehlermeldungen in `tests[].error` laufen wie Befunde durch `redact` (Einmal-Code, Passkey-Schlüssel) und `plain` (gekürzt). Berichte enthalten nur Testdaten unter `.cache/` (nicht in Git). Modulgrenzen unberührt.

## Vorbild
Playwright selbst (`FullResult`, `TestResult.status`, `suite.allTests()`): Wir übernehmen dessen Status statt eigener Ableitung und zählen wie dessen `list`-Reporter je Test.

## Später
- Gezielte Reparatur der Abläufe, die der Nachlauf als rot zeigt (je ein Folgejob).
- `report.md` je rotem Ablauf auch den Titel des gescheiterten Tests in der Befundzeile nennen, falls die Zeile `Tests:` nicht reicht.
