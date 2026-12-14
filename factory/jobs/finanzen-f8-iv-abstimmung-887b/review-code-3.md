# Code-Review Runde 3
Prüfungen: ./scripts/check – grün (`✓ all checks passed`, `# fail 0`, `# skipped 0`; `TestFetchStorageNotified` nicht aufgefallen, nichts wiederholt)

Geprüft: `14f9c1cb`, Merge `818beb0b`. `git merge-tree --write-tree main HEAD` gegen main 3f613611: keine Konflikte (Baum 8eaf1cf0).

## Zu den Schwerpunkten
1. **Cache und Zeitpunkt:** `staleTime` und `gcTime` stehen auf 60 s je Jahr (`RECONCILE_KEEP_MS`). Zurückkommen ohne neue Abfrage und „Erneut abgleichen“ sind per vitest (2025, 2026, 2025) belegt. Der Kasten „Stand der Abstimmung“ zeigt immer `checked_at` des gezeigten Ergebnisses, auch beim Cache-Treffer. Ein bis zu 60 s altes Ergebnis gilt also nicht als frisch. Während einer neuen Abfrage wird das alte Ergebnis nicht gezeigt (`r` nur ohne `isFetching`). Das ist konsistent.
2. **429 mit Retry-After:** `retry` gilt nur für `failures === 0` und 429 mit `Retry-After` ≤ 30 s. Es gibt höchstens einen Wartevorgang, keine Schleife. Ohne Retry-After wird nicht gewartet (getestet). Der zweite 429 zeigt eine neutrale Meldung mit `role="status"` und Knopf. React Query hält den Wiederholungs-Timer im Query. Er läuft nach dem Verlassen der Seite höchstens einmal zu Ende (begrenzt, höchstens 30 s) und löst dann eine Abfrage im Hintergrund aus. Das ist nicht kritisch, weil die Abfrage bewusst nicht abgebrochen wird. Der Timer wird nicht gesondert aufgeräumt, es bleibt aber nichts hängen.
3. **Pause nur nach Erfolg:** `reconcileEnded` läuft nur bei `err == nil && ctx.Err() == nil`. `TestReconcileRestOnlySuccess` prüft drei Fälle ohne Pause (Store-Fehler, Aufrufer weg, Budget abgelaufen) und den Gegenfall mit Pause. Das ist richtig.
4. **`allowBusyReconciliation`:** Die Begründung ist stichhaltig. Die Sperre „eine Abstimmung zur Zeit“ gilt für alle Konten, bei parallelen E2E-Projekten bekommt ein Öffnen weiter einen 429. Chromium schreibt ihn in die Konsole, obwohl die Seite ihn abwartet. Die Ausnahme ist eng: nur Status 429 und nur der Pfad `/api/years/<jahr>/audit/reconciliation`. Der Befund 1 aus Runde 2 ist für echte Nutzer behoben:
   - F5 in den 5 s nach einem Lauf: Die Seite wartet die 5 s ab und zeigt Ladezustand statt Fehler.
   - Jahreswechsel und Sprung in den Eingangskorb und zurück: Das Ergebnis liegt 60 s im Cache, es gibt keine neue Abfrage.
   - Abbruch durch Neuladen: setzt keine Pause mehr.
   Ein Rest bleibt: Der Server sagt fest `Retry-After: 5`. Dauert ein fremder Lauf länger, kommt ein zweiter 429 mit neutraler Meldung und Knopf. Das ist bekannt und im Build als „später“ geführt.
5. **Merge mit F8-iii-b:** `/ids` für `spenden` liest `tc.spendenFeed()`. Der Test in `ledgerids_test.go` geht nach jedem der drei `advance`-Schritte (einer mit zweiter Revision) das Ergebnis mit `limit` 2000 und 3 durch und vergleicht mit `LedgerFeed(now, steps)`. Das ist ein echter Verhaltenstest. Beide Hilfeseiten stehen in `hilfe_test.go`, die Version ist 2026.11.64. Die E2E-Aussage zu Spenden ist nicht zu weich: „fehlt“ und „nicht mehr vorhanden“ bleiben fest 0, Ehrenamt fest 1, und der Befund ist an das Vorkommen von „offen“ oder „nicht abgeholt“ gebunden (`pending` genau dann, sonst `clean` mit Haken). Es wird also eine Wenn-dann-Aussage geprüft, kein Freibrief. Das Urteil „Abweichungen“ ist fest.
6. **i18n-Test:** Die Umschreibung auf `failures === 0` bedeutet dieselbe Logik (erster Fehlschlag). Sie vermeidet nur, dass der Test `>` und `<` im Ausdruck als JSX-Text liest.

Niedrige Punkte: neutrale Meldung mit `role="status"`, unterscheidbare Links zu „ignoriert“ und `md:columns-2` mit `break-inside-avoid` sind umgesetzt.

## Befunde
1. [niedrig] `modules/finanzen/internal/inbox/ids.go:230` – Läuft ein Lauf in sein Zeitbudget (eine Quelle `timeout`), setzt er keine Pause. Wer in einer Schleife abstimmt, hält dann die eine Abstimmungsstelle für 20 s je Lauf. Das bleibt auf ein Konto je Lauf begrenzt (eine Abstimmung zur Zeit), ist also nur eine kleine Schwächung des Missbrauchsschutzes. → Bewusst so lassen oder später mit der `Retry-After`-Berechnung aus der Rest-Pause angehen.
2. [niedrig] `web/finanzen/src/pages/audit-reconciliation.tsx:125` – Der Wiederholungs-Timer läuft nach dem Verlassen der Seite einmal weiter und fragt dann im Hintergrund. Das ist begrenzt und gewollt, nur ein Hinweis.

Urteil: OK
