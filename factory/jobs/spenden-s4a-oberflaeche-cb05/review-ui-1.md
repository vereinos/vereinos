# UI-Review Runde 1
Geprüft: Diff `web/` (web/spenden, E2E-Abläufe), spec.md, build.md, Browsercheck-Bericht s4a-3 (20/20 grün, 360 px/Desktop, hell/dunkel, CSP, Konsole, Überlauf, Zielgröße; axe-Hinweise „ungeprüft“ betreffen nur die SDK-Seite /nav/, nicht spenden).

Positiv: Keine Inline-Styles, keine festen Farbwerte (nur Token-Klassen und @vereinos/ui-Komponenten; no-fixed-colors-Test). Bedienelemente `min-h-12`, Karten unter 840 px, Tabellen darüber. Radiogruppen als fieldset/legend ohne Vorbelegung, Fehler per aria-describedby, Fokus auf ersten Fehler. Status in `role="status"`, Fehler in `role="alert"`. Offline-Banner und gesperrte Speichern-Knöpfe. Service Worker cacht nur die Shell, keine externen Schriften/CDNs. Zustände tragen Text (Badge mit Wort), nicht nur Farbe. Logische Eigenschaften (start/end, me) für andere Schriftrichtungen, `break-words` bei Zweck.

## Befunde
1. [niedrig] web/spenden/src/pages/import.tsx:155 – Tabelle der erwarteten Spalten liegt bei 360 px in `overflow-x-auto`; das ist eine Rolle innerhalb des Containers (keine Seitenrolle), aber schwer lesbar. → Unter 840 px als Liste/Karten (wie bei der Vorschau) darstellen.
2. [niedrig] web/spenden/src/pages/import.tsx:267 – Vorschautabelle ab 840 px ohne `overflow-x-auto`; bei langen Übersetzungen (Finnisch) und schmalem Desktop-Fenster könnte sie die Seite weiten. → Mit `<div className="overflow-x-auto">` umgeben wie in donation-list.tsx.
3. [niedrig] web/spenden/src/pages/donors.tsx:90 – Spendertabelle ebenfalls ohne `overflow-x-auto`-Hülle, lange Namen/Orte (Griechisch, Bulgarisch) ohne `break-words`. → Hülle ergänzen, Namensspalte mit `break-words`.
4. [niedrig] web/spenden/src/components/yes-no.tsx:34 – Radioknopf selbst 20 px (`size-5`); die Zielfläche ist durch das Label ≥ 48 px hoch, aber nur `min-w-24` breit. → Ausreichend; optional Label ganzflächig klickbar belassen, keine Änderung nötig.
5. [niedrig] web/spenden/src/pages/import.tsx:185 – Nativer Dateiknopf mit Token-Klassen, Fokusring nicht eigens gestaltet (Browser-Standard). → Prüfen, dass `focus-visible` im Dunkelmodus sichtbar ist; sonst `focus-visible:outline-ring` ergänzen.

Keine Befunde der Stufe hoch oder mittel.

Urteil: OK
