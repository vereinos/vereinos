# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `web/imkerei/src/components/planning.tsx` (neue Bausteine `OfflineDue`, `OfflinePlanned`, `Mark`, `Row`, `Groups`), `pages/apiary-detail.tsx`, `pages/hive-detail.tsx`, `pages/queue.tsx`, Locales `de.json`/`en.json`, sowie die Screenshots aus `WT/.cache/browsercheck/20261103T090612Z/screenshots/imkerei/planung-offline/` (desktop/mobile, hell/dunkel) und `.../volk-offline/`.

- Material 3: Durchgängig Tokens aus `web/ui` (`text-primary`, `text-error`, `bg-surface-container-low`, `divide-outline-variant`, `text-title-large/medium`, `text-body-large/medium`), keine Inline-Styles oder feste Farbwerte gefunden. Bestehende Bausteine (`Section`, `Badge`, `Button`, `Modal`) wiederverwendet statt neu gebaut. `./scripts/check` inkl. `no-fixed-colors` laut `build.md` grün.
- Responsiv: Screenshots zeigen saubere Darstellung bei Desktop- und 360-px-Mobilbreite ohne horizontales Scrollen; Knöpfe („Verschieben“, „Absagen“, „Runde starten“ …) nutzen `min-h-12` (≥ 48 px).
- Hell/Dunkel: Beide Themen in den Screenshots geprüft (`desktop-hell`, `desktop-dunkel`, `mobile-hell`, `mobile-dunkel`), Kontrast wirkt ausreichend, Marke „wartet“ (Badge, Rahmen+Text) und „Konflikt“ (Link, `text-error`, unterstrichen) sind in beiden Themen gut lesbar.
- Barrierefreiheit: Marken „wartet“/„Konflikt“ sind Text, nicht nur Farbe (`Mark`-Komponente). Ansagen laufen über `role="status"` (`Announcement`, Zeile mit `announcement`-State in `DueInspections`/`OfflinePlanned`/`PlannedInspections`). Aria-Labels mit Volk-/Datumskontext bei „Verschieben“/„Absagen“ (`aria-label={t('planning.rescheduleNamed', named)}` usw.), `aria-describedby` verweist auf den Offline-Hinweistext bei gesperrten Knöpfen. Überschriften-Hierarchie (`h2`/`h3`) mit `aria-labelledby` für Listen vorhanden.
- PWA: Keine externen Schriften/CDNs im Diff erkennbar; Offline-Verhalten ist der Kern des Jobs (Schnappschuss `plan:`, Warteschlange), Banner „Keine Verbindung“ konsistent mit bestehendem Muster.
- Sprachen: Neue i18n-Schlüssel in `de.json`/`en.json` ergänzt; laut `build.md` sind die i18n-Tests (de, en) grün. Die geprüften Texte sind kurz genug, um in den Zeilen/Badges nicht umzubrechen; `flex-wrap` auf den Zeilen- und Aktionscontainern fängt lange Übersetzungen ab.

Keine Rückfragen an Station 4 (Backend/Logik außerhalb des UI-Scopes wie `ifOpen`-Semantik wurde hier nicht erneut geprüft).

Urteil: OK
