# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“)

Zusätzlich geprüft:
- `pnpm --filter imkerei exec vitest run` – alle 62 Dateien / 1570 Tests grün (keine Kollateralschäden an anderen Testdateien, die `until` weiter nutzen).
- `pnpm typecheck` – grün für alle Workspaces.
- `LOAD=4 scripts/flaky-repeat imkerei src/batch.test.tsx 10` – 10/10 grün.

## Befunde

Keine Befunde mit Schweregrad hoch/mittel.

1. [niedrig] `web/imkerei/src/test/helpers.tsx:122` – `eventually` und `until` sind nahezu identisch aufgebaut (Schleife mit `performance.now()`-Zeitlimit und `flush()`), unterscheiden sich nur darin, dass `eventually` einen werfenden Getter statt eines Boolean-Prädikats nimmt. Das ist beabsichtigt und im Kommentar begründet (Fehlermeldungen wie `no label "…"` sollen erhalten bleiben) – kein Änderungsbedarf, nur als Hinweis für künftige Wartung.
2. [niedrig] `web/imkerei/src/batch.test.tsx` – `heading` wird an einigen Stellen noch direkt neben `atHive`/`until` verwendet (z. B. Zeile 182, 258), während andernorts `atHive` die Prüfung übernimmt. Uneinheitlich, aber jeweils korrekt und nicht sicherheitsrelevant.

## Bewertung der Korrektheit und Abdeckung
- `until` misst jetzt mit `performance.now()`; da `batch.test.tsx` `Date` per Fake-Timer einfriert, lief das alte `Date.now()`-basierte `until` nie in sein Zeitlimit – zutreffende Ursachenanalyse, durch den Diff nachvollziehbar.
- Das dateilokale `until` (feste 60 Runden) ist entfallen; alle Aufrufer nutzen jetzt den gemeinsamen Helfer aus `test/helpers.tsx` oder die neuen Wrapper `atHive`/`apiaryLoaded`/`eventually`. Stichprobenweise mit `git diff` gegen alle Entfernungen von `expect(...)` abgeglichen: jede entfernte synchrone Prüfung hat eine gleichwertige oder strengere Prüfung erhalten (meist `await until(...)`/`atHive(...)` direkt davor, danach dieselbe Erwartung oder eine implizit durch den werfenden Getter abgedeckte). Keine Prüfung ist ersatzlos verschwunden; einige decken jetzt mehr ab (zweites DELETE bei „lists only open ones“, Warten auf Validierungs-/400-/Umzugs-/Start-Zustand im Übersetzungstest vor der `missing`-Prüfung), wie in `build.md` beschrieben.
- `eventually`/`field`/`button` werfen bei Nichtauffinden ohnehin (`no label "…"`, `no button or link "…"`), daher sind entfernte `toBeDefined()`-Prüfungen nach `eventually(...)`-Aufrufen nicht verlorene Abdeckung, sondern vorher redundante Zusicherungen.
- Andere Testdateien, die `until` aus `test/helpers.tsx` nutzen (z. B. `charts.test.tsx`, `round.test.tsx`, `offline.test.tsx` …), sind nur durch die geänderte Uhr betroffen; Signatur und Verhalten bei normalem `Date` bleiben gleich. Der Gesamtlauf aller imkerei-Tests ist grün, das deckt diese Pakete ab.
- Kein Produktcode geändert, kein Zeitlimit erhöht, wie in `build.md` behauptet – im Diff bestätigt (nur `web/imkerei/src/batch.test.tsx`, `web/imkerei/src/test/helpers.tsx`, `docs/tests-unter-last.md`).

Urteil: OK
