# UI-Review Runde 2
Geprüft: Commit f907c4d, `web/app/src/pages/admin-system.tsx` (aria-busy, Statuszeile, Fehlerlisten-Texte).

## Befunde
1. [niedrig] web/app/src/pages/admin-system.tsx (Statuszeile) – `role="status"` mit `empty:hidden` (display:none im leeren Zustand). Manche Screenreader kündigen Regionen, die erst beim Befüllen sichtbar werden, unzuverlässig an. → Optional `sr-only`-Muster statt `hidden` nutzen oder Region dauerhaft sichtbar lassen. Kein Blocker.
2. [niedrig] Statuszeile ohne Farbe/Symbol – das ist richtig (Information nur über Text, keine Farbe). Keine Aktion.

Positiv: Live-Region `role="status"` (höflich) für Fortschritt/Ergebnis, `assertive` nur für Fehler, beide `aria-atomic`; `aria-busy` plus `aria-disabled` hält den Fokus am Button; Texte über i18n (de/en vorhanden: system.refreshing/refreshed/refreshTooSoon, system.event.*), Fallback auf system.code.*; nur Token-Klassen (`text-body-medium`), keine festen Farben oder Inline-Styles; Statuszeile ist ein Block-`<p>` ohne feste Breite, bricht bei 360 px um, die Button-Klasse `wrapButtonClass` bleibt unverändert; keine neuen Bedienelemente.

Urteil: OK
