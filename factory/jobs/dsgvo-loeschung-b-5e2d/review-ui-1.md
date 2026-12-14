# UI-Review Runde 1

Geprüfte Dateien: `web/app/src/components/member-erase-section.tsx`, `web/app/src/pages/admin-erasures.tsx`, `web/app/src/lib/erasures.ts`, `web/app/src/components/destinations.ts`, `web/app/src/pages/member-edit.tsx`, `web/app/src/pages/members.tsx`, `web/app/src/app.tsx`, `web/app/src/locales/{de,en}.json`, zugehörige Tests.

## Befunde

Keine Befunde der Stufe „hoch“ oder „mittel“.

Anmerkungen (niedrig, ohne Änderungsbedarf):

1. [niedrig] `admin-erasures.tsx` – Teilzustände (`due|failing|waiting`) werden nur über Text und `data-state`/`data-part`-Attribute unterschieden, nicht per Farbe – das ist korrekt für „keine Information nur über Farbe“. Es gibt kein Farb-Styling der Zustände überhaupt (z. B. kein Rot für „failing“), was zulässig ist, aber ein optisches Signal (z. B. ein Status-Icon) könnte die Lesbarkeit auf einen Blick noch verbessern. Kein Pflichtbefund, da Text ausreichend und barrierefrei ist.
2. [niedrig] `member-erase-section.tsx:88` – Reihenfolge der Dialog-Buttons „Abbrechen“/„Endgültig löschen“ mit `justify-end gap-2` und `flex-wrap`: bei 360 px passt das (Button min-h-12/48 px, Text bricht nötigenfalls um). Geprüft anhand der Token-Klassen (`rounded-full`, `min-h-12`) aus `web/ui/components/button.tsx`; keine feste Breite, die bei langen Übersetzungen (z. B. finnisch) umbrechen könnte.

## Prüfung der Vorgaben

- **Material 3 / Tokens:** Ausschließlich Design-Tokens (`text-title-large`, `text-body-medium`, `bg-surface-container(-low/-high)`, `rounded-large/medium/extra-large`, `text-error`, `text-primary`, `bg-scrim/40` usw.). Keine Hex-Farben, kein `rgb()`, keine Inline-Styles im gesamten Diff (`grep` auf `style=`/Hex/`rgb(` ergab nichts). Komponenten wiederverwendet: `Button`, `Dialog`, `PageHeading`, `Forbidden`, `LoadError`/`useLoad` (aus `admin-inbox`), `wrapButtonClass`, `useReauth`/`ReauthCancelled`. Keine Neubauten von Basis-UI.
- **Responsiv (360 px, ≥48 px, Desktop):** `Button` nutzt `min-h-12`/`size-12` (48 px) für alle Varianten inkl. Icon-Button. Lange Inhalte (Modul-Listen, IDs) nutzen `wrap-anywhere`, Listen/Artikel sind vertikale `flex flex-col`-Layouts ohne feste Breiten; `admin-erasures.tsx` begrenzt die Lesebreite mit `max-w-3xl` (Desktop sinnvoll genutzt, keine erzwungene Vollbreite). Der Dialog nutzt `w-[calc(100vw-2rem)] max-w-lg` und `max-h-[calc(100dvh-2rem)]` – passt ab 360 px ohne horizontales Scrollen. Keine horizontalen Tabellen mit fester Breite verwendet (Protokoll ist Listen/Artikel-basiert, nicht `<table>`), das vermeidet horizontales Scrollen bei schmalen Viewports.
- **Hell/Dunkel & Kontrast:** Nutzung ausschließlich semantischer Tokens (`on-surface`, `on-surface-variant`, `text-error`, `text-primary`) garantiert Kontrast in beiden Themen, da diese zentral in `web/ui` mit AA-Kontrast gepflegt werden; keine themenspezifischen Festwerte im Diff.
- **Barrierefreiheit:** `member-erase-section.tsx` – Abschnitt mit `aria-labelledby`, Fehler in `aria-live="assertive"`; Dialog nutzt natives `<dialog>` mit `showModal()` (Fokusfalle, Seite inert), Fokus auf Überschrift beim Öffnen, Rückgabe des Fokus beim Schließen, Escape über `onCancel` abgefangen. „Abbrechen“ erhält den Fokus per `useEffect` nach dem Öffnen (Test deckt das ab: `document.activeElement?.textContent === 'Abbrechen'`). Icons (`Trash2`, `RotateCw`, `Eraser`) sind mit `aria-hidden="true"` dekorativ, Text liefert die Bedeutung. `admin-erasures.tsx` nutzt sinnvolle Überschriftenhierarchie (`h1` über `PageHeading`, `h2` je Abschnitt, `h3` je Karte), `aria-live="polite"`/`"assertive"` für Status/Fehler, `<time dateTime=…>` für Zeitstempel. Tastaturbedienung ergibt sich aus nativen `button`/`a`-Elementen ohne Custom-Handling.
- **PWA / keine CDNs:** Nur lokale Icons (`lucide-react`, bereits Projektabhängigkeit), keine externen Schriften/CDN-Links im Diff.
- **Sprachen / Layout-Robustheit:** `de.json`/`en.json` nur ergänzt, keine bestehenden Schlüssel verändert; i18n-Tests (`admin-erasures.test.tsx`, `member-erase-section.test.tsx`) iterieren über `LANGUAGES` und prüfen auf fehlende Schlüssel. Lange Texte/IDs (Modulnamen, `retained`-IDs) sitzen in `wrap-anywhere`-Containern, verhindert Layout-Bruch bei langen deutschen/finnischen Begriffen oder nicht-lateinischen Schriften (Längenwachstum über Zeilenumbruch abgefangen, nicht über feste Breite/Overflow-Hidden).
- **Keine Browserprüfung nötig** (Kern-Oberfläche, laut Spec/Umfang „Browserprüfung … genügt vitest“) – Beurteilung erfolgte anhand Code-Review und der vorliegenden vitest-Suiten (`member-erase-section.test.tsx`, `admin-erasures.test.tsx`, `admin-area.test.tsx`), die Fokusverhalten, Rechte-Sichtbarkeit, Live-Regionen und i18n-Vollständigkeit abdecken.

Urteil: OK
