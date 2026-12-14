# UI-Review Runde 1

## Befunde

Keine Befunde. Die Oberflächen-Änderungen (`web/imkerei/src/pages/inventory/*`, `lib/inventory.ts`, `types/inventory.ts`, `api/hooks.ts`, `locales/*.json`) wurden geprüft:

- **Material 3:** Durchgängig Design-Tokens aus `web/ui` (`bg-surface-container-low`, `text-on-surface-variant`, `rounded-large`, `text-title-medium` usw.), keine festen Farbwerte oder Inline-Styles gefunden (`grep` auf Hex-Farben/`style={{` ergab nichts). Bestehende Komponenten (`Button`, `Badge`, `Field`, `Modal`, `ConfirmDialog`, `Alert`) wiederverwendet statt neu gebaut; die Filter-Chips sind eine kleine, begründete Ergänzung auf Basis vorhandener Klassen.
- **Responsiv:** Karten/Listen nutzen `flex-wrap`, `break-words`, `min-w-0`; Formulare mit `grid`/`medium:grid-cols-2` fallen auf eine Spalte zurück. Buttons/Radios/Checkboxen durchgängig mit `min-h-12`/`size-5`/`size-12` (Icon-Buttons) ≥ 48 px Ziel.
- **Hell/Dunkel & Kontrast:** Ausschließlich token-basierte Farbpaare (`text-error`, `text-on-secondary-container` etc.), die in beiden Themen definiert sind; keine neuen Rohfarben.
- **Barrierefreiheit:** Filter-Chips mit `role="group"`, `aria-pressed`, sichtbarem Fokusring (`focus-visible:outline-*`); Status nie nur über Farbe (abgelaufen/bald abgelaufen und „unter Mindestbestand“ jeweils mit Text/Icon plus Badge); Formularfehler über `Field`/`error`-Props mit zugehörigen Labels; Icon-only-Buttons mit `aria-label`/`title`.
- **PWA/Netz:** Seite bleibt bewusst online-only (`useOfflineReason`, keine Warteschlange, Buttons bei offline deaktiviert mit `aria-describedby`), passt zum bestehenden Verhalten der Seite; keine externen Schriften/CDNs ergänzt.
- **Sprachen:** `de.json`/`en.json` vollständig parallel ergänzt (Kategorien, Filter, Leer-Hinweise je Kategorie, Futtersorten-Texte); lange Texte stehen in Containern mit `break-words`/`flex-wrap`, keine festen Breiten, die bei Deutsch/Finnisch oder anderen Schriften umbrechen könnten.
- Laut `build.md` lief `./scripts/browsercheck` für `/inventory` (360 px/Desktop, hell/dunkel, axe) grün; das deckt sich mit dem Code-Befund.

Urteil: OK
