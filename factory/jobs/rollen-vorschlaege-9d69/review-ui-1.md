# UI-Review Runde 1
## Befunde
Keine.

Geprüft: `web/app/src/components/module-role-hints.tsx` (neu), `module-dialogs.tsx`, `module-update-dialog.tsx`, `pages/admin-modules.tsx`, `lib/modules.ts`, `locales/de.json`/`en.json`.

- **Material 3:** Ausschließlich Tailwind-Tokens aus `web/ui` (`bg-tertiary-container`, `text-on-tertiary-container`, `bg-surface-container`, `bg-secondary-container`/`bg-error-container`, `rounded-small`/`rounded-medium`, `text-label-large`/`text-body-*`). Keine Hex-Farben, keine `style={{...}}`, keine Inline-Styles im Diff gefunden. `extend` wird über Token-Hintergrund **und** Text („bekommt zusätzlich … Rechte – wirkt für N Personen“) hervorgehoben, nicht nur über Farbe. Bestehende Komponenten (`Dialog`, `Button`, `Checking`, `HelpLink`, `wrapButtonClass`) wiederverwendet statt neu gebaut.
- **Responsiv:** Checkbox-Zeilen mit `min-h-12` (≥48 px Ziel), `wrap-anywhere` für lange Rollennamen/Rechte-IDs, `flex-wrap` bei den Dialog-Buttons; keine festen Breiten, die bei 360 px überlaufen könnten.
- **Hell/Dunkel:** Nur Token-Paare (`bg-*-container`/`text-on-*-container`), die laut Vorbild-Komponenten (gleiches Muster wie `JobOutcome`) in beiden Themes AA-Kontrast einhalten; keine neuen Rohfarben.
- **Barrierefreiheit:** `fieldset`/`legend` für den Abschnitt, `aria-describedby` auf Intro und Detailtext, `has-focus-visible:outline-*` auf dem Label, sichtbarer Fokusring auf dem „Zu den Rollen“-Link, Nicht-erlaubt-Zustand mit Icon **und** Text (`TriangleAlert` + Begründung), Ergebnis-Abschnitt in `aria-live="polite"`-Container wie der bestehende `JobOutcome`. Rollen-/Rechtenamen sind reiner Text (nie HTML), Kennung immer als `<code>` darunter sichtbar.
- **PWA:** Keine externen Schriften/CDNs im Diff; nur `lucide-react`-Icons und lokale i18n.
- **Sprachen:** Lange deutsche Strings (z. B. „Die Rolle „{{name}}“ gibt es schon. Sie bekommt zusätzlich …“) vorhanden und über `wrap-anywhere`/`flex-col`-Layout abgefangen; de/en vollständig und mit Plural-Formen (`_one`/`_other`).

Laut `build.md` lief `./scripts/browsercheck --core` für den Hinzufügen-Dialog der Imkerei grün (360 px/Desktop, hell/dunkel, axe ohne Fehler) – deckt sich mit dem Code-Review.

Urteil: OK
