# UI-Review Runde 1

## Befunde
1. [niedrig] `web/imkerei/public/icon.svg:1` – Feste Hex-Farben (`#8a5a00`, `#ffd166`) im Icon, außerhalb der M3-Tokens. Entspricht aber dem Muster von `web/chat/public/icon.svg` (ebenfalls feste Farben) und ist laut Spec ein eigenes, markenspezifisches Icon; vom `no-fixed-colors`-Test bewusst nicht erfasst (nur `src/**`). Kein Handlungsbedarf in dieser Runde, nur zur Kenntnis.

## Anmerkungen (ohne Einstufung als Befund)
- Tokens: Alle Komponenten (`layout.tsx`, `top-bar.tsx`, `home.tsx`, `session-page.tsx`, `not-found.tsx`) nutzen ausschließlich Tailwind-Klassen aus `@vereinos/ui/tokens.css` (`bg-background`, `text-on-surface`, `text-headline-small` usw.), keine Inline-Styles oder feste Farben im Quellcode. Die `Button`-Komponente wird wiederverwendet statt neu gebaut.
- Responsiv: Layouts nutzen `mx-auto max-w-xl px-4 py-12` mit `flex-col`/`flex-wrap`, keine festen Breiten, kein Risiko für horizontales Scrollen ab 360 px. Der `Button` aus `web/ui` garantiert per Kommentar ein 48 px Touch-Ziel (`min-h-12`/`size-12`).
- Hell/Dunkel: `main.tsx` setzt das Theme über `applyTheme(DEFAULT_SEED, …)` passend zu `prefers-color-scheme` und reagiert auf Änderungen via `matchMedia`-Listener; Farben kommen nur aus Tokens, die für beide Schemata AA-Kontrast definieren (geerbt von `web/ui`, hier nicht neu geprüft, da unverändert).
- Barrierefreiheit: `SessionPage` fokussiert die Überschrift bei Zustandswechsel (`heading.current?.focus()`), `role="status"`/`role="alert"` je nach Dringlichkeit, Buttons mit Text statt reiner Farbe, Links/Buttons über `asChild`/`<a>`/`<Link>` statt `onClick`-Divs. Kein `innerHTML`, kein Verlassen der App über `location` außer dem erlaubten `navigate.ts` (durch Test abgesichert).
- PWA: `manifest.webmanifest` mit `start_url`/`scope` `/`, eigenes SVG-Icon, kein CDN, keine externen Schriftarten (`index.css` importiert nur `tailwindcss` und `@vereinos/ui/tokens.css`). Offline-Zustand (Service Worker) ist laut Spec erst 2p, hier bewusst nicht im Umfang.
- Sprachen: `de`/`en` haben identische Schlüsselstruktur (durch `i18n.test.tsx` geprüft), Texte sind kurz genug, dass auch längere Übersetzungen im `flex-col`/`flex-wrap`-Layout ohne feste Breiten nicht umbrechen; weitere Sprachen (fi, zh, el, bg) sind für dieses Gerüst nicht im Umfang (Spec fordert nur de/en).

Nicht betroffen von M3/Responsiv/Kontrast-Risiken: Go-seitige Dateien (`webui.go`, `server.go`, `session.go`, Dockerfile) – keine Oberfläche.

Urteil: OK
