# UI-Review Runde 1

## Befunde
1. [niedrig] `web/app/src/components/role-editor.tsx:579-598` – Fremde Rechte nutzen natives `disabled` auf der Checkbox; Tastaturnutzer können das Element dann nicht fokussieren, der sichtbare Begründungstext bleibt aber als normaler DOM-Text vorhanden und ist für Screenreader im Lesefluss erreichbar. Entspricht der Spec-Vorgabe ("natives disabled") und dem Muster der Kontenseite – kein Blocker, nur zur Kenntnis.
2. [niedrig] Laut `build.md` meldet `browsercheck --core` im Lösch-Dialog „axe color-contrast ungeprüft“ (kein Befund, nur ein Hinweis). Da der Dialog `bg-error-container`/`text-on-error-container`-Tokens nutzt, ist das voraussichtlich unkritisch; bei Gelegenheit mit axe erneut gegenprüfen.

## Prüfung im Detail
- **Material 3 / Tokens:** Keine festen Farbwerte, kein `style={{...}}` in den geänderten Dateien (geprüft per Grep auf Hex/`rgb(`/Inline-Styles – kein Treffer). Durchgängig Tokens wie `bg-surface-container-low`, `text-on-surface-variant`, `bg-error-container`, `outline-ring`, `opacity-38` (M3-Disabled-Token). Bestehende Komponenten wiederverwendet: `Dialog`, `DialogButtons`, `DialogError`, `TextField`, `Button`, `HelpLink` – kein Neubau von Basiskomponenten.
- **Responsiv:** Dialoge sind einspaltig (`flex flex-col`), Speichern-Leiste `sticky` am unteren Rand des scrollenden Dialogs, Klickflächen über `min-h-12` (48 px) für Checkboxen und Gruppenköpfe. Karten-Buttons mit `flex-wrap`. Laut `build.md` von `./scripts/browsercheck --core` bei 360 px und Desktop grün geprüft.
- **Hell/Dunkel:** Beide Modi laut Build-Protokoll geprüft (Exit 0, 4/4). Keine fixen Farben, die ein Theme ausschließen würden.
- **Barrierefreiheit:** `role="alertdialog"` beim Löschen, Fokus auf „Abbrechen“, `aria-live` für Zähler/Status/Fehler, `aria-describedby` für Begründungstexte, sichtbare Begründung neben der Checkbox (nicht nur für Screenreader), `focus-visible`-Ringe konsistent zum Bestandsmuster, `fieldset`/`legend` (mit `sr-only`-Legend und sichtbarer Summary) pro Rechte-Gruppe, Icons mit `aria-hidden`. Schreibende Buttons nutzen `aria-disabled` + `aria-describedby` statt natives `disabled` (Muster Kontenseite), damit der Grund erreichbar bleibt.
- **PWA:** Keine externen Schriften/CDNs; Icons aus bereits eingebundenem `lucide-react`.
- **Sprachen:** Lange Übersetzungen über `wrap-anywhere` abgefangen (Modulnamen, Rechte-Labels, Code-Kennungen); de/en-Locales vollständig und symmetrisch ergänzt, inkl. Plural-Keys (`chosen_one/other`, `holders_one/other`).

Urteil: OK
