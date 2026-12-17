# Code-Review Runde 3
Prüfungen: ./scripts/check – grün laut builder, in dieser Runde auf Wunsch nicht wiederholt. Selbst ausgeführt: `TestServiceWorkers`, vitest `admin-modules-browser-origins` und `admin-modules-update` (41/41), `tsc --noEmit` in `web/app` – alle grün. Kein Browsercheck.

Geprüft: nur Commit 161d4adb0.

- Code-Review Runde 2, Befund 1: behoben. `TestServiceWorkers` deckt jetzt alle vier Ausnahmen aus `workerModules` ab (`beitraege`, `finanzen`, `imkerei`, `spenden`).
- UI-Review Runde 2, Befund 1: behoben. `OriginList` verknüpft Überschrift und Liste über `useId()` und `aria-labelledby`; die IDs bleiben auch bei zwei Listen im Update-Dialog eindeutig, die bestehenden Tests (`previousElementSibling`) passen weiter.

## Befunde
Keine.

Urteil: OK
