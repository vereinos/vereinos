# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `pages/hive-detail.tsx` (Abschnitt „Letzte Durchsichten“), `pages/inspection-detail.tsx` (Offline-Ansicht, Marken „wartet“/„Konflikt“), `pages/inspection-form.tsx` (Sperre bei Konflikt mit Link auf `/queue`), `pages/queue.tsx` (Konflikt-Dialog „Meine Änderung anwenden“ / „Server-Stand übernehmen“), `components/badges.tsx` (`EditMark`) sowie die Screenshots in `full2/screenshots/imkerei/bearbeiten-offline/{desktop,mobile}-{hell,dunkel}`.

- **Material 3 / Tokens:** Alle neuen Stellen nutzen Tokens (`text-primary`, `text-error`, `surface-container-low`, `divide-outline-variant`, `text-title-large`, `text-body-medium` usw.) und vorhandene Komponenten (`Badge`, `Alert`/`AlertDescription`, `ConfirmDialog`, `Button`, `Link`). Keine Inline-Styles, keine Hex-/RGB-Werte im Diff gefunden.
- **Responsiv:** Mobile-Screenshots (360er-Breite) zeigen keine horizontale Rolle; die Durchsichten-Liste, Breadcrumbs und das lange Offline-Banner brechen sauber um. Der Konflikt-Link in `EditMark` und der Link zur Warteschlange nutzen `min-h-12` (≥ 48 px). Desktop nutzt den Platz über die bestehende zweispaltige Seitenstruktur.
- **Hell/Dunkel:** Beide Themen in den Screenshots geprüft (Banner, Marken „Abgeschlossen“/„wartet“, roter Fehlerblock „Keine Verbindung“ bei Aktionen) – ausreichender Kontrast, Marken sind über Text zu unterscheiden, nicht nur Farbe.
- **Barrierefreiheit:** `EditMark` zeigt bei Konflikt einen Text-Link (`underline`), bei „wartet“ ein `Badge` mit Text. Die Sperre der Bearbeiten-Seite nutzt `Alert`/`AlertDescription` mit Linktext „Zur Warteschlange“. Der Fehlertext im Dialog „Meine Änderung anwenden“ hat `role="alert"`. Laut `build.md` gehen Ansagen über `role="status"`.
- **i18n:** de/en-Texte für alle neuen Strings vorhanden (`inspection.offline.*`, `queue.takeServer/applyMine/applyTitle/applyText/applyNone/apply/loadFailed/field.*`), inklusive Pluralformen bei bestehenden Texten; keine langen, unübersetzten Einzelwörter, die das Layout sprengen könnten (Flex/Wrap-Layouts wie in den Screenshots sichtbar).
- **PWA/Offline:** Die Offline-Zustände (gesperrtes Formular, „1 wartet auf Übertragung“, Schnappschuss-Hinweis) sind durchgängig berücksichtigt; keine externen Schriften/CDNs im Diff.

Keine Befunde der Stufe hoch oder mittel.

Urteil: OK
