# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

Zusätzlich geprüft:
- Neuer Test gegen `printout.ts` von `main` (Kopie im Scratchpad): rot mit `TypeError ... reading 'clearInterval'` in Zeile 53; auf dem Branch grün (AK 1).
- `pnpm test` in web/ zusätzlich zum Lauf in `check` zweimal grün, ohne „Unhandled“ oder „is not defined“ in der Ausgabe (AK 2).
- Ursache: In vitest/jsdom ist `window` gleich `globalThis`; das gehaltene `host` bleibt nach dem Abbau nutzbar, `clearInterval` ist dort weiter vorhanden. Im Browser ist es dasselbe Objekt, das Verhalten bleibt gleich.
- Alle Aufrufer von `openPrintout` (spenden, beitraege, finanzen) nutzen den gemeinsamen Helfer; keine Kopien.

## Befunde
1. [niedrig] modules/spenden/internal/session/oidc_test.go:88 – `onlySignInParams` prüft nur vorhandene Parameter; ein fehlender (z. B. `scope` oder `nonce`) fällt nicht auf. Für den Zweck (kein Ziel an den Kern) genügt das, der Kommentar und `build.md` lesen sich aber strenger. → Bei Gelegenheit zusätzlich `len(q) == len(fixed)+len(random)` prüfen.
2. [niedrig] modules/spenden/internal/session/oidc_test.go – Der zweite Commit (zufällig roter `TestLoginNext`) geht über den Umfang der Spec hinaus. Er ist klein, sauber getrennt und betrifft nur Tests. → Im Abschluss bzw. in der PR-Beschreibung nennen.

Urteil: OK
