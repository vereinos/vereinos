# UI-Review Runde 1

## Befunde

Geprüft: Diff (`app-nav.tsx`, `layout.tsx`, `index.css`, `hive-list.tsx`, `nav.ts`, `topbar.ts`, `locales/*.json`) sowie die Screenshots aus `.cache/browsercheck/nav-full/screenshots/imkerei/grundablauf/` (desktop/mobile × hell/dunkel): 02 Menü nach Anmeldung, 06 Volk (Brotkrumen), 11 Löschdialog, 13 Völker über das Menü, 14 Futtersorten über das Menü.

1. [niedrig] `web/imkerei/src/pages/hive-list.tsx:1-103` – Keine eigenen Befunde: Seite nutzt ausschließlich vorhandene Komponenten (`PageHeader`, `Button`, `Badge`, `HiveStatusBadge`) und Tailwind-/M3-Tokens (`text-title-large`, `bg-surface-container-low`, `rounded-large`, `text-on-surface-variant`), keine festen Farben oder Inline-Styles. Gruppennamen und Volknamen sind mit `break-words` abgesichert, das hält auch lange Übersetzungen (de/fi) und andere Schriften (zh/el/bg) ohne Umbruch des Layouts.
2. [niedrig] `web/imkerei/src/components/app-nav.tsx:60-72` – Aktiver Eintrag wird über `aria-current="page"` gesetzt, nicht nur über Farbe; das Element wird komplett ausgeblendet, wenn keine Einträge zutreffen (`navItems` leer ⇒ keine Kinder), wie gefordert.
3. [niedrig] Screenshots 02/13/14 (mobil + Desktop, hell + dunkel) – Abstand zwischen Inhalt und Navigationsleiste/-rail ist in allen vier Kombinationen sauber: Die `body`-Padding-Regel aus `index.css` verhindert Überdeckung; am Desktop beginnt der Inhalt sichtbar rechts der 80-px-Rail (`h1` bei x ≈ 80 in den Screenshots), am Handy liegt der Inhalt klar über der unteren Bar. Keine horizontale Rolle erkennbar.
4. [niedrig] `web/imkerei/src/pages/hive-list.tsx` / Screenshot 13 – Brotkrumen-Tiefe (Stand › Volk › Durchsicht) bleibt unverändert (siehe Screenshot 06), das neue Menü ersetzt sie nicht, wie in der Spec gefordert.

Keine Befunde mit Schwere mittel/hoch/kritisch. Das Vorgehen aus `build.md` (browsercheck grün, 0 Befunde, axe/CSP/Overflow-Selbsttest bestätigt wirksam, 48×48-px-Prüfung der Menüziele per `boundingBox`) deckt die Pflichtpunkte bereits ab; die hier gesichteten Screenshots bestätigen das visuell für beide Themen und beide Breakpoints.

Urteil: OK
