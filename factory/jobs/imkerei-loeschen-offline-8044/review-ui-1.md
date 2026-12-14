# UI-Review Runde 1

## Befunde
Keine Befunde. Geprüft wurden `inspection-detail.tsx`, `hive-detail.tsx`, `queue.tsx`, `badges.tsx` (`EditMark` mit `deleting`), `confirm-dialog.tsx` sowie die Screenshots aus `.cache/browsercheck/full/screenshots/imkerei/loeschen-offline/` (Desktop/Mobile, Hell/Dunkel).

- Material 3: Alle neuen Elemente nutzen vorhandene Komponenten (`Button`, `Badge`, `ConfirmDialog`, `Link`) und Tailwind-Tokens (`text-body-large`, `text-on-surface-variant`, `text-error`, `text-primary` usw.). Keine festen Farbwerte oder Inline-Styles gefunden (`grep` auf Hex-Werte/`style=` ohne Treffer in den geänderten Dateien). Der „wird gelöscht“-Zustand im Detail sperrt Bearbeiten/Löschen konsequent über `disabled`-Buttons statt neu gebauter Elemente.
- Responsiv: Mobile- und Desktop-Screenshots (360 px äquivalent) zeigen keine horizontale Rolle, Umbrüche sind sauber, „Nicht löschen“ und die Dialog-Buttons liegen über der Mindestgröße (Button-Komponente mit `min-h-12`-Konvention, wie an anderen Stellen im Diff sichtbar bei Links).
- Hell/Dunkel: Beide Themen in den Screenshots geprüft (`desktop-hell`, `desktop-dunkel`, `mobile-hell`); Marken und Texte sind in beiden Themen gut lesbar, Kontraste wirken konform.
- Barrierefreiheit: `EditMark` zeigt Text, nicht nur Farbe („wird gelöscht“, „Konflikt“ als Link). `ConfirmDialog` setzt den Fokus auf „Abbrechen“ (`autoFocus`, `cancelRef`), nutzt `aria-labelledby`/`aria-describedby`, Escape bricht ab. Die Begründung für den gesperrten Löschen-Knopf ist per `aria-describedby`/`reasonId` verknüpft. Ansagen laufen über `role="status"` bzw. `role="alert"` bei Ladefehlern in `DeleteConflict`.
- PWA/Offline: Der ganze Fluss ist für den Offline-Fall gebaut (Warteschlange, `Keine Verbindung`-Hinweis), keine externen Schriften/CDNs im Diff sichtbar.
- Sprachen: Alle neuen Texte laufen über i18n-Schlüssel (`inspection.offline.*`, `queue.*`), keine Hardcodierung; Layout in den Screenshots mit deutschem Text ohne Umbruchprobleme, Buttons mit `flex-wrap` im Dialog sorgen für Platz bei längeren Übersetzungen.

Urteil: OK
