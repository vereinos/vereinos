# UI-Review Runde 1

## Befunde
Geprüft: `web/imkerei/src/pages/{inspection-detail,inspection-form,queue,hive-detail}.tsx`, `locales/{de,en}.json`, Screenshots aus `.cache/browsercheck/20261103T102039Z/screenshots/imkerei/bearbeiten-offline/` (mobile/desktop, hell/dunkel).

- Keine festen Farbwerte oder Inline-Styles im Diff (`style={{`, `#hex`, `rgb(` – keine Treffer); es werden bestehende Klassen (`text-on-surface-variant`, `bg-surface-container-low` usw.) und Material-3-Tokens weiterverwendet.
- Komponenten wiederverwendet statt neu gebaut: `EditMark`, `SnapshotHint`, `Alert`/`AlertDescription`, `Button`, `InspectionForm` mit neuem `prefill`-Zweig statt eigenem Formular.
- Marken „wartet“/„Konflikt“ sind Text (`EditMark`, Chip „wartet“ im Screenshot), nicht nur Farbe.
- Hell/Dunkel: Screenshots (mobile-hell, mobile-dunkel, desktop-hell) zeigen ausreichenden Kontrast, Chips und Texte lesbar in beiden Themen.
- 48-px-Ziele: „Bearbeiten“, „Speichern“, Link „Zur Warteschlange“ (`min-h-12`) sind in den Screenshots groß genug.
- i18n: neue Schlüssel (`inspection.offline.unsent/lockedNew/gone`, `inspection.prefilled`) vollständig in `de.json` und `en.json`, auch in den deutschen (längeren) Varianten ohne erkennbaren Zeilenumbruchsfehler im Screenshot.
- Responsiv: mobile Screenshots (360-px-Klasse) zeigen keine horizontale Rolle; Desktop-Screenshot zeigt die bekannte Formularbreite, konsistent mit dem bestehenden Muster der Seite (keine neue Abweichung durch diesen Job).
- `role="status"` für die Ansage im `'gone'`-Fall vorhanden, wie in der Spec gefordert.
- PWA/Offline: keine neuen externen Schriften/CDNs im Diff, Offline-Hinweistexte wiederverwendet.

Keine Befunde der Stufe „hoch“ oder „mittel“ gefunden.

Urteil: OK
