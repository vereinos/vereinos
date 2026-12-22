# UI-Review Runde 1

Geprüft: Diff `web/`, Quelltext von `module-capabilities.tsx`, Screenshots des Ablaufs `core/modul-faehigkeiten` im Lauf `20261221T151122Z` (360 px und Desktop, hell und dunkel; Stichprobe: Fremdmodul-Dialog mobil dunkel und hell, Update-Dialog mobil hell, Modulansicht Desktop dunkel).

## Befunde
1. [niedrig] web/app/src/components/module-capabilities.tsx:~100 – Im Fremdmodul-Dialog (mobil, dunkel) liegt der Tooltip von `BlockedHint` über dem Hilfelink „Was ein Modul zusätzlich darf“ und verdeckt ihn. Dieselbe Begründung steht zusätzlich als Absatz (`data-capability-waiting`), die Information ist also nicht verloren → Tooltip nur bei Fokus/Hover zeigen oder den Absatz sichtbar vor die Schaltflächen setzen.
2. [niedrig] module-capabilities.tsx:~92 – Die gesperrte „Erlauben“-Schaltfläche (opacity-38, destruktiv auf rotem Grund) ist im Dunkelmodus blass. Als deaktiviertes Element von AA ausgenommen; die Begründung steht als Text daneben. Kein Handlungsbedarf, nur Hinweis.
3. [niedrig] module-capabilities.tsx:~67 – Die Warnung beim Fremdmodul ist durch Symbol, Titel („Achtung: …“) und Text getragen, nicht nur durch die rote Fläche. Gut.

## Zusammenfassung
- Material 3: Nur Tokens (`bg-error-container`, `text-on-error-container`, `rounded-medium`, `accent-primary`), keine festen Farben, keine Inline-Styles; `Dialog`, `Button`, `HelpLink`, `BlockedHint` wiederverwendet.
- Responsiv: Bei 360 px kein Überlauf, Texte brechen (`wrap-anywhere`), Schaltflächen umbrechen über `wrapButtonClass`; Häkchenzeile ≥ 48 px (`min-h-12`). Desktop ist unauffällig.
- Hell/Dunkel: Beide Themen lesbar, Kontrast von Text auf `error-container` ausreichend, Häkchen und Fokusring (`outline-ring`) sichtbar.
- Barrierefreiheit: `alertdialog`, Beschriftung des Häkchens über `label`, `aria-disabled` statt `disabled` mit `aria-describedby` auf die Begründung, Fehler per `aria-live`, Symbole `aria-hidden`; Escape bricht ab; Pflicht-Häkchen nur beim Fremdmodul.
- PWA: Der Offline-Betrieb wird erklärt; keine externen Schriften oder CDNs im Diff.
- Sprachen: Lange Texte (Deutsch) brechen sauber; Umbruch für Finnisch/CJK durch `wrap-anywhere` und umbrechende Schaltflächen abgedeckt.

Urteil: OK
