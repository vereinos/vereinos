# UI-Review Runde 1

## Geprüft
- Diff `git -C WT diff main...HEAD` (u. a. `components/queue-status.tsx`, `pages/queue.tsx`, `components/offline-apiaries.tsx`, `components/offline-reason.tsx`, `components/layout.tsx`, `components/app-nav.tsx`, `components/quick-check.tsx`, `pages/round/round-page.tsx`, `pages/apiary-list.tsx`, `pages/apiary-detail.tsx`, Locales de/en).
- Screenshots `bc-all/screenshots/imkerei/offline/{desktop,mobile}-{hell,dunkel}/01–15` (Stand-Liste, Runde ohne Netz, Schnellkontrolle, Chip „2 warten“, Seite `/queue`, Übertragung, Neuladen ohne Netz).

## Befunde
Keine Befunde der Stufe hoch oder mittel.

Beobachtungen ohne Einstufung (zur Information, kein Änderungsbedarf):
- Alle neuen Flächen (Chip, `/queue`-Liste, Stand-Liste aus Schnappschuss) nutzen ausschließlich Tokens aus `web/ui` (`bg-secondary-container`/`bg-error-container`, `text-on-*`, `rounded-large`/`rounded-small`, `text-title-*`/`text-body-*`) und vorhandene Komponenten (`Button`, `Alert`, `ConfirmDialog`, `PageHeader`); `no-fixed-colors.test.ts` erlaubt `queue.ts` als einzige neue Speicher-Stelle, passend zur Spec.
- Buttons/Links der neuen Flächen (Chip-Link, „Jetzt senden“, „Verwerfen“, „Neu erfassen“, „Runde starten“) liegen über der Standardgröße `min-h-12` (48 px) aus `web/ui/button.tsx`.
- Hell/Dunkel in allen 15 Screenshots geprüft (Chip, Warteschlangen-Seite, Offline-Hinweis, Stand-Liste aus Schnappschuss) – durchweg Tokens, kein fester Farbwert sichtbar, Status „Wartet“ nicht nur über Farbe (Text „Wartet“/„Konflikte“ zusätzlich zur Chip-Farbe).
- `de.json`/`en.json` sind für alle neuen Schlüssel (`queue.*`, `offline.*`, `round.savedOffline`, `round.quickCheckOffline`, `quickCheck.offline`) deckungsgleich (Skript-Abgleich: keine fehlenden Schlüssel in eine Richtung).
- Mobil (360 px) wirken die Karten der Warteschlange und die Offline-Stand-Liste umbruchsicher (`break-words`, `flex-wrap`); in den gestitchten Vollseiten-Screenshots überlappt die fixierte untere Navigationsleiste zeitweise den Inhalt darunter – das ist ein bekannter Effekt von Ganzseiten-Screenshots mit `position: fixed` und nicht Teil dieser Änderung (an `app-nav.tsx`/Bottom-Nav selbst nichts geändert außer der Online/Offline-Sichtbarkeit).
- `aria-live="polite"` beim Chip sowie `role="status"` für die Rundenansage inkl. „Ohne Netz gespeichert …“ vorhanden; Ansage ist textlich redundant zur Chip-Änderung, aber beide über Live-Regionen korrekt angekündigt.
- Vorbestehender Hinweis aus dem Build-Bericht (axe-ungeprüfter Kontrast im Schnellkontroll-Dialog, Ziele < 48 px bei „Zum Inhalt springen“/Brotkrume) betrifft unveränderte Dateien (`modal.tsx`, `confirm-dialog.tsx` nicht im Diff) – außerhalb des Umfangs dieser Runde.

Urteil: OK
