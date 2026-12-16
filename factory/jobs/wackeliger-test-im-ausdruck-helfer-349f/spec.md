# Wackeliger Test im Ausdruck-Helfer

## Ziel
Die CI auf `main` war am 2026-12-16 rot, obwohl alle Tests bestanden: `ReferenceError: window is not defined` in `web/ui/src/lib/printout.ts:53` (Intervall läuft weiter, nachdem die Testumgebung abgebaut ist; aufgetreten bei `web/spenden`, `src/inkind.test.tsx`).

## Umfang
Ursache beheben (im Helfer oder in den Tests, die ihn nutzen), ohne das Verhalten im Browser zu ändern. Alle Nutzer des Helfers prüfen.

## Akzeptanzkriterien
1. Ein Test, der den Fehler vor der Änderung sicher zeigt und danach nicht mehr.
2. `pnpm test` in web/ mehrfach grün, `./scripts/check` grün.
