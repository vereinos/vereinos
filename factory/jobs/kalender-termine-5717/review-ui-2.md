# UI-Review Runde 2
Geprüft: Commit b121b1b, `web/app/src/components/club-event-dialog.tsx` (Zielgruppen-Optionen), Locales de/en.

## Befunde
1. [niedrig] web/app/src/components/department-dialogs.tsx (ChoiceList) – Der Hinweis hängt über das umschließende `<label>` am Radio (Teil des zugänglichen Namens), nicht über `aria-describedby`. Das ist verständlich, aber der Name wird länger → optional später als Beschreibung auslagern; kein Blocker.
2. [niedrig] web/app/src/locales/de.json:1372, en.json:1372 – `rolesNeeded` nur in de und en; die anderen Sprachen fallen zurück, was der Konvention (Quelle de + en) entspricht → nichts zu tun.

Bewertung:
- Material 3: nur Tokens (`text-body-small`, `text-on-surface-variant`, `opacity-38` für Deaktiviert, `accent-primary`); keine festen Farben, kein Inline-Style; wiederverwendete Komponente `ChoiceList`.
- Barrierefreiheit: gesperrte Optionen sind `disabled` und werden vorgelesen; der Grund steht im Label, also nicht nur über Farbe oder Deckkraft erkennbar. Der Hinweistext (on-surface-variant, ohne Deckkraft) erreicht 4,5:1. Fokusring über `has-focus-visible`. Gesperrte Radios sind nicht fokussierbar (üblich für disabled), der Grund bleibt im Lesemodus erreichbar. Test deckt disabled-Zustand und Hinweistexte ab.
- 360 px: Zeile `min-h-12` (≥ 48 px), `min-w-0` und `wrap-anywhere` verhindern Überlauf bei langen Wörtern (Finnisch) und anderen Schriften; der Hinweis bricht in eigener Zeile um.
- Bearbeiten eines Termins mit gesperrter, aber gesetzter Zielgruppe: Radio bleibt `checked`, ist disabled, Wert bleibt erhalten; ohne Fehler.

Urteil: OK
