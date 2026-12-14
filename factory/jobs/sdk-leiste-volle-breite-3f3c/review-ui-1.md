# UI-Review Runde 1

## Befunde
Die Änderung betrifft nur eine `margin-left`-Regel im `:host` von `<vos-topbar>` (`web/topbar/src/styles.ts`), ergänzt um `!important`, plus die zugehörigen Tests und Doku (`sdk/nav.md`, `sdk/topbar.md`, `docs/browserpruefung.md`) sowie die Prüfseite (`core/cmd/vos-testcore/selftest.go`). Kein neues Markup, keine neue Komponente, keine Farb-, Typo- oder Abstandswerte abseits des bereits bestehenden Tokens `--vos-nav-inset-left`.

- Material 3 / Tokens: unverändert, es wird weiterhin die bestehende CSS-Variable verwendet, keine festen Werte.
- Screenshots (`imkerei-desktop-hell.png` vs. `gegenprobe-imkerei-desktop-hell.png`) zeigen den behobenen Zustand: Raster-Knopf und App-Name „Imkerei“ stehen ganz links, keine leere Ecke, Rail beginnt sauber unter der Leiste. Die Gegenprobe ohne `!important` zeigt den bisherigen Fehler (80 px Lücke).
- Responsiv, Hell/Dunkel, Barrierefreiheit, PWA, Sprachen: durch diese Änderung nicht berührt (reiner Kaskade-Fix gegen Seiten-Resets wie Tailwind Preflight), bestehende Prüfungen (`sdk/nav`, `imkerei/grundablauf`) laufen laut Build-Bericht in allen vier Projekten (Desktop/Mobil, hell/dunkel) grün.

Keine Befunde.

Urteil: OK
