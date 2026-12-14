# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Auftrag); Build-Bericht nennt es grün, Diff und Stichproben wie unten geprüft.

## Befunde
1. [niedrig] `web/app/src/pages/admin-terminal.test.tsx:362` – `passHold()` nutzt jetzt `vi.advanceTimersByTimeAsync`, ist aber nur innerhalb des `describe('a request of the shell')`-Blocks mit Fake-Timern gültig; außerhalb dieses Blocks würde ein Aufruf mit echten Timern scheitern (vitest wirft bei `advanceTimersByTimeAsync` ohne Fake-Timer). Kein echtes Problem, da `passHold` nur dort verwendet wird, aber ohne Kommentar/Guard leicht falsch wiederzuverwenden, falls der Helfer später aus dem Block gezogen wird → optional: kurzer Hinweis im Doc-Kommentar, dass der Aufrufer Fake-Timer voraussetzt.
2. [niedrig] `web/app/src/test/render.tsx:88` – `flush()` verzweigt jetzt über `vi.isFakeTimers()`, ist aber eine Modul-globale Funktion, die von jeder Testdatei verwendet wird. Das ist laut Build-Bericht beabsichtigt und sauber: ohne Fake-Timer bleibt der alte Zweig wortgleich (per Diff geprüft), die beiden Codepfade sind durch den Guard eindeutig getrennt, kein Leck in andere Tests zu erwarten, da `vi.useFakeTimers`/`useRealTimers` korrekt in `beforeEach`/`afterEach` desselben `describe`-Blocks gepaart sind.

## Prüfung der Fake-Timer / Aufräumen
- `beforeEach`/`afterEach` sind exakt um den betroffenen `describe`-Block gelegt (`toFake: ['setTimeout', 'clearTimeout']`), andere Blocks in derselben Datei bleiben bei echten Timern; da Vitest Tests sequenziell pro Datei ausführt, ist kein Leck in andere Tests ersichtlich.
- `CONFIRM_HOLD_MS` und der Haltetimer in `terminal-confirm-dialog.tsx` sind laut Diff unverändert (`grep` bestätigt `setTimeout(() => setReleased(key), CONFIRM_HOLD_MS)` unverändert).
- Die Schärfung des Tests „holds Bestätigen…“ deckt jetzt `CONFIRM_HOLD_MS - 1` (noch gehalten, Klick ohne Wirkung) und den vollen Zeitpunkt (freigegeben) ab, inklusive Neustart des Timers nach Request-Tausch – entspricht Akzeptanzkriterium 4, alle bisherigen Assertions sind erhalten (laut Diff nur Ergänzungen, keine Löschungen).
- `grep -n "CONFIRM_HOLD_MS + 20"` im Worktree leer – Kriterium 2 formal erfüllt.

## Teil 1 (Architektur)
- `docs/architektur.md` Zeile 139: genau eine Zeile geändert (`git diff --stat`), kein `apt install vereinos`/Projekt-Repository mehr, Links auf `installation.md` und `installation.md#update` vorhanden. Formulierung „signiertes `.deb`“ aus der Spec wurde bewusst zu „Signatur von `SHA256SUMS` und Prüfsummen prüfen“ präzisiert (laut Build-Bericht, weil tatsächlich `SHA256SUMS.sig` signiert ist, nicht das `.deb` selbst) – sachlich nachvollziehbar und transparent dokumentiert, keine Abweichung in der Sache.

## Teil 3 (SDK-Doku)
- `sdk/calendar.md` und `sdk/inbox.md` folgen jetzt demselben `## Antworten`-Tabellenformat wie `counters.md` (Status in Backticks, vollständiger JSON-Body, Erfolgszeile zuerst). Stichprobe gegen `core/internal/calendar` (`writeJSON(w, http.StatusOK, …)`, `MaxPerSource = 5000`, `ErrTooMany`) bestätigt die im Build-Bericht genannten Fakten; `grep` auf alte Anker `#fehler` ist leer.
- Der optionale Unterabschnitt „Codes in `fields` …“ wurde bewusst weggelassen, weil er laut Build-Bericht neue, nicht aus dem Code ableitbare Handlungsempfehlungen enthalten hätte – das entspricht der Spec-Vorgabe „nur, wenn er ohne neue Fakten entsteht“.

## Einfachheit und Konventionen
- Keine neuen Abhängigkeiten, keine unnötige Abstraktion; `passHold(ms = CONFIRM_HOLD_MS)` ist eine minimale, rückwärtskompatible Erweiterung der bisherigen Signatur.
- Kommentare erklären das Warum (Testzeitlimit unter Last, Grund für die Verzweigung in `flush()`), passend zur Konvention „Kommentare nur wenn das Warum nicht offensichtlich ist“.

Urteil: OK
