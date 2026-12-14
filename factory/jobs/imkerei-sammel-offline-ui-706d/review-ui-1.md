# UI-Review Runde 1

## Befunde
Keine Befunde. Geprüft: `batch-new.tsx`, `batch-inspect.tsx`, `batch-section.tsx`, `apiary-detail.tsx`, `queue.tsx`, `offline-reason.tsx`, `confirm-dialog.tsx` sowie alle Screenshots (mobile/desktop × hell/dunkel) in `.cache/browsercheck/20261102T163450Z/screenshots/imkerei/sammel-offline/`.

- Material 3: keine festen Farbwerte/Inline-Styles in den geänderten Dateien (`grep` auf `style={{`, Hex-Farben, `rgb(` ohne Treffer); durchgehend `Button`, `Alert`/`AlertDescription`, `ConfirmDialog`, `Badge` aus `web/ui`, Abstände/Typo über Tailwind-Tokens (`text-body-large`, `text-title-medium` usw.).
- Responsiv: Mobile-Screenshots (360 px äquivalent) zeigen keine horizontale Rolle; lange zusammengesetzte Volknamen („Volk Sammel offline mobile-hell 3“) brechen sauber um, auch im Confirm-Dialog „Auslassen“. Desktop nutzt die vorhandene Seitenleiste plus Inhaltsspalte wie der Rest des Moduls.
- Bedienelemente: Checkbox-Reihenfolge, Zeitfelder und Buttons liegen sichtbar ≥ 48 px (`min-h-12` u. a. beim Link im Konflikt-Hinweis, bei der „Geplante Durchsicht“-Checkbox-Zeile).
- Hell/Dunkel: Offline-Banner, Warteschlangen-Chip, Abschluss-Kachel und Buttons in beiden Themen mit erkennbar ausreichendem Kontrast (grüner Primärton auf hellem/dunklem Hintergrund, helle Schrift auf dunklen Flächen).
- Barrierefreiheit: Konflikt-Hinweis als `role="alert"`, Link zur Warteschlange mit Text (nicht nur Icon); „Auslassen“-Dialog markiert den Schritt sowohl farblich (destruktiv) als auch per Text, keine reine Farbinformation; `aria-describedby` für den Offline-Hinweis an den Buttons weiterhin vorhanden.
- PWA/Offline: Der ganze Job behandelt gezielt den Offline-Zustand (Warteschlange, lokale Projektion, Banner „Keine Verbindung …“); keine externen Schriften/CDNs in den Diffs.
- Sprachen: `de.json`/`en.json` enthalten für alle neuen Schlüssel beide Sprachen vollständig (Abgleich per Skript ohne fehlende Schlüssel in beide Richtungen); Layout verträgt die längeren deutschen Texte in den Screenshots ohne Umbruchprobleme.

Urteil: OK
