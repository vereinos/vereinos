# UI-Review Runde 1

## Befunde

Geprüft: `web/imkerei/src/pages/helper-home.tsx` (neue Startseite „Heute“), `web/imkerei/src/app.tsx`, `web/imkerei/src/lib/nav.ts`, Locales `de.json`/`en.json`, `web/e2e/flows/imkerei/gast-handy.spec.ts`.

- **Material 3 / Tokens:** Nur Tailwind-Token-Klassen (`bg-surface-container-low`, `text-on-surface-variant`, `rounded-large`, `border-outline-variant`, `text-title-large` usw.), keine Hex-Werte, keine Inline-Styles (`grep` auf `style=`/`#[0-9a-f]{3,6}` ohne Treffer). Komponenten werden wiederverwendet: `Button`, `Badge`, `Alert`/`AlertDescription`, `RoleBadge`, `SnapshotHint`, `PageHeader` aus `web/ui` bzw. bestehenden Modul-Komponenten – keine Neubauten von Grundbausteinen.
- **Responsiv/Handy zuerst:** Karten sind `flex flex-col`, eine Spalte, Aktionen mit `flex-wrap gap-2`. `Button`-Komponente erzwingt `min-h-12` (48 px) für alle Varianten; zusätzliche Links (z. B. „Zur Warteschlange“, Stand-Titel-Link) tragen explizit `min-h-12 items-center`. Lange Namen/Texte brechen über `break-words`/`flex-wrap`, keine festen Breiten oder `overflow` die eine horizontale Rolle erzeugen könnten.
- **Barrierefreiheit:** Karten als `<section aria-labelledby>`, Überschriften `h2`/`h3`, Listen mit `aria-label`/`aria-labelledby`, Icons mit `aria-hidden="true"`, Schaltflächen mit sprechenden `aria-label`s inkl. Standname (`today.roundNamed`, `today.inspectNamed` usw.) – wichtig, da mehrere gleich benannte Aktionen auf der Seite stehen. Der VIEWER-Zustand ist nicht nur farblich markiert, sondern über Text „Hier kannst du nur ansehen.“ gekennzeichnet. Laut `build.md` lief `./scripts/browsercheck --flow imkerei/gast-handy` (Exit 0, axe ohne Befunde, 360 px + Desktop, hell/dunkel, keine CSP-/Konsolenfehler).
- **Texte/i18n:** Alle neuen Strings (`nav.today`, `today.*`) liegen vollständig in `de.json` und `en.json`, inkl. Pluralformen (`unsent_one`/`unsent_other`); keine Hardcodes im Code gefunden.
- **PWA/Offline:** Startseite nutzt bei fehlendem Netz `useStoredApiaries`/`useDeviceDue` und zeigt `SnapshotHint`; der Name der Halterin wird offline bewusst weggelassen (nie auf dem Gerät gespeichert, entspricht Spec/Datenschutz). Keine externen Schriften/CDNs im Diff sichtbar.
- Keine hoch- oder mittelschweren UI-Befunde gefunden. Als Hinweis ohne Einstufung: Die Icon-Bibliothek (`lucide-react`) wird wie im Rest des Moduls schon verwendet, kein neues Abhängigkeitsrisiko für die Oberfläche.

Urteil: OK
