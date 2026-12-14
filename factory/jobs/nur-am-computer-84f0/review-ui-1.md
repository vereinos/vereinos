# UI-Review Runde 1

## Geprüft
Diff `main...HEAD` betrifft die Oberfläche: neue Komponente `web/app/src/components/desktop-only.tsx`, neue Logik `web/app/src/lib/desktop-only.ts`, Anpassungen an `accounts.tsx`, `admin-modules.tsx`, `admin-transport.tsx`, `admin-terminal.tsx`, `admin-club.tsx`, `domain.tsx`, `role-edit.tsx`, `roles.tsx`, `member-erase-section.tsx`, neue i18n-Einträge `desktopOnly.*` in `de.json`/`en.json`.

## Befunde
Keine Befunde mit Schweregrad hoch oder mittel gefunden.

Positiv geprüft:
- Material 3: Nur Tokens verwendet (`bg-surface-container-low`, `text-on-surface-variant`, `text-error`, `border-outline-variant`, `text-primary`, `rounded-large` usw.), keine festen Farbwerte oder Inline-Styles. Button-Komponente aus `web/ui` wiederverwendet (`variant="outline"`), ebenso `Dialog`, `HelpLink`, `DialogButtons`, `PageHeading` – keine Neubauten.
- Bedienelemente ≥ 48 px: `size: default` der Button-Komponente liefert `min-h-12` (48 px); der Hinweis-Knopf nutzt diese Standardgröße (Spec verlangt „mindestens 48 px“, erfüllt).
- Responsiv: `medium:p-6`-Breakpoint-Nutzung konsistent mit dem übrigen Code; keine festen Breiten im Hinweis-Block, `flex flex-col`/`flex-wrap` verhindert horizontales Überlaufen.
- Hell/Dunkel: ausschließlich Tokens, die beide Themen mit AA-Kontrast abdecken (wie im übrigen Projekt); kein eigener Kontrast-Code nötig.
- Barrierefreiheit: `aria-labelledby` auf der Hinweis-`<section>`, `aria-live="assertive"`/`aria-atomic` für Fehlertext, `role="alertdialog"` mit `initialFocus` auf „Abbrechen“ für die Rückfrage, native `<dialog>` (Fokusfalle, inert-Rest), Fokus wandert nach Freischaltung gezielt auf die Seitenüberschrift (`h1[tabindex="-1"]`), `Monitor`-Icon mit `aria-hidden`. Keine Information nur über Farbe (Text + Icon + Struktur).
- PWA/keine CDNs: nur lokale Icons (`lucide-react`, bereits Abhängigkeit), keine externen Schriften oder CDN-Aufrufe ergänzt.
- Sprachen: `de.json`/`en.json` beide vollständig und parallel ergänzt (Build-Protokoll nennt i18n-Vollständigkeitsprüfung als grün); Hinweistexte sind in der Hinweisbox mit `flex flex-col` und Fließtext (`text-body-large`/`text-body-medium`) gesetzt, kein Fixbreiten-Container, der bei langen Übersetzungen (Deutsch/Finnisch) oder anderen Schriftsystemen umbrechen würde.
- Portal-Lösung für den verschachtelten Dialog in der Transport-Seite (Formular-in-Formular-Problem) ist sauber mit `e.stopPropagation()` und `createPortal(..., document.body)` gelöst – vermeidet ein Layout-/Fokusproblem, das sonst bei Verschachtelung aufträte.

Urteil: OK
