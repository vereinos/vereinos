# UI-Review Runde 2

## Vorgehen
`pnpm -C web install --frozen-lockfile`, `pnpm -C app test` (53 Tests) und `pnpm -C app build` liefen grün (JS gzip 133,04 kB, CSS gzip 4,62 kB). Danach lief der gebaute Build per `vite preview` auf `127.0.0.1:4313` und wurde mit Playwright/Chromium (aus dem Stockkarte-Repo, Version 1.63.0, `chromium_headless_shell`) per echter `Tab`/`Escape`/Klick-Bedienung geprüft – bei 360 px und 1024 px, hell und dunkel – über `getComputedStyle(document.activeElement)`. Zusätzlich wurde `web/app/src/focus-ring.test.ts` in einer isolierten Kopie (Dateien aus Commit `b0a87e0`, dem Stand von Runde 1, eingesetzt; nichts im eigentlichen Arbeitsbaum verändert) gegen den alten Code aus Runde 1 laufen lassen, um die Selbstabsicherung zu überprüfen. Der Preview-Prozess wurde danach beendet (Port 4313 verifiziert geschlossen), Scratch-Dateien entfernt.

## Befunde zum Vorbehalt aus Runde 1 (UI 1, Fokus unsichtbar)

**Behoben, im echten Browser mit echter Tastatur nachgewiesen.** Reale `Tab`-Navigation über Chromium gegen den Produktions-Build zeigt bei jedem geprüften Ziel `outline-style: solid`, `outline-width: 3px` mit sichtbarer Randfarbe (`--md-sys-color-outline`/analog), sowohl hell (`rgb(26, 107, 81)`) als auch dunkel (`rgb(138, 214, 182)`), bei 360 px und 1024 px:
- Sprunglink „Zum Inhalt springen“, Navigationsziel „Start“, Einstellungen-Auslöser und Button „Erneut versuchen“: alle `solid 3px`.
- Nach `Escape` im Einstellungsmenü kehrt der Fokus sichtbar (`solid 3px`) zum Auslöser-Button zurück.
- Nach einem Mausklick erscheint korrekt **kein** Ring (`outline-style: none`), wie von `:focus-visible` gewollt – kein optischer Lärm für Maus-Nutzer.
- Keine horizontale Scrollleiste bei 360 px/1024 px, hell/dunkel.

Die Ursache (`outline-none` setzt `--tw-outline-style: none` dauerhaft, `focus-visible:outline-3` liest die Variable weiter) ist in `web/ui/src/components/button.tsx`, `web/app/src/components/nav-styles.ts` und `web/app/src/components/settings-menu.tsx` durch ergänztes `outline-solid` behoben; der Sprunglink setzt es ebenfalls explizit, `<main>` nutzt `focus:outline-hidden` statt `outline-none` (damit im Forced-Colors-Modus ein Ring bleibt). Alles durch `git diff 36b1d8d~1..36b1d8d` nachvollzogen und durch den Browsertest bestätigt.

**Neue Absicherung `web/app/src/focus-ring.test.ts` trägt.** Der Test kompiliert jede String-Literal-Klassenliste mit Fokus-Outline-Breite mit dem echten Tailwind-Compiler gegen `tokens.css` und löst `var(--tw-outline-style)` inklusive `@property`-Startwert auf. Gegenprobe (isolierte Kopie, Dateien aus Runde 1 eingesetzt, Original-Arbeitsbaum unverändert): **3 von 7 Tests schlagen fehl** – exakt wie in `build.md` behauptet (`nav-styles.ts`, `button.tsx` und der globale `outline-none`-Verbotstest). Mit dem aktuellen Stand (Runde 2) sind alle 7 Tests grün. Die Methode (echter Tailwind-Compiler statt Klassennamen-Liste) prüft tatsächlich das Verhalten und nicht nur Syntax, und deckt neue Vorkommen von `outline-none` zusätzlich generisch ab.

## Weitere Beobachtungen (nicht Teil des Vorbehalts, keine neuen Befunde)
- Das Einstellungsmenü ist bewusst nicht modal (kein Fokus-Trap); nach dem letzten Radio verlässt `Tab` den Dialog in Richtung Hauptinhalt. Das entspricht der in `build.md` dokumentierten Absicht und wurde in Runde 1 bereits akzeptiert.
- Die Radio-Eingaben selbst tragen weiterhin den nativen Browser-Fokusring (`outline-style: auto`), die umschließende `label` zusätzlich `has-focus-visible:outline-3`/`outline-solid` – beides sichtbar, wie in Runde 1 festgestellt; durch die Änderungen dieser Runde nicht berührt.
- Keine neuen `outline-none`-Vorkommen, keine festen Farbwerte im Diff dieser Runde (nur `outline-solid`/`outline-hidden` ergänzt).

## Befunde
– keine neuen Befunde in dieser Runde –

Urteil: OK
