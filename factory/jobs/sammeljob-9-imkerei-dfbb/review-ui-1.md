# UI-Review Runde 1

## Geprüfte Oberflächen-Änderungen
- `web/imkerei/src/components/apiary-sharing.tsx`: Leertext `sharing.nobodyToAdd` ersetzt `sharing.emptyDirectory`; neuer Gast-Hinweis `sharing.guestHint` unter der Liste, wenn ein angezeigter Helfer das Kennzeichen „Gast“ trägt.
- `web/imkerei/src/components/hive-actions.tsx`, `action-list.tsx`: `ActionButtons.onEdit` ist jetzt optional; eine HARVEST-Aktion ohne Ernte zeigt nur den Löschen-Knopf.
- `web/imkerei/src/pages/inventory/stock-movement-dialog.tsx`: Feld „Charge“ nur noch bei Arzneimitteln sichtbar.
- `web/imkerei/src/pages/inventory/stock-item-dialog.tsx`: Namensvorschlag aus der Futtersorte per `useRef`, überschreibt keinen von Hand geänderten Namen.
- `web/imkerei/src/locales/de.json`, `en.json`: neue Schlüssel `nobodyToAdd`, `guestHint` in beiden Sprachen, `emptyDirectory` entfernt.

## Befunde
Keine Befunde. Im Einzelnen:
- **Material 3 / Tokens:** Neue Texte nutzen ausschließlich vorhandene Typo-Klassen (`text-body-large`, `text-body-medium`, `text-on-surface-variant`) und die bestehende `Badge`-Komponente für das Gast-Kennzeichen; keine Inline-Styles oder feste Farbwerte. Kein neu gebautes UI-Element, alles über bestehende Komponenten (`Button`, `Field`, `Input`, `Badge`, `ActionButtons`).
- **Responsiv:** Der Gast-Hinweis ist ein einfacher `<p>` innerhalb einer `flex-col`-Liste ohne feste Breite oder `nowrap`, bricht also auch bei 360 px um. Keine neuen festen Breiten, Tabellen oder horizontalen Layouts eingeführt. Der jetzt bedingt gerenderte Bearbeiten-Knopf (`ActionButtons`) ändert nur das Vorhandensein, nicht die Größe der verbleibenden Knöpfe.
- **Hell/Dunkel & Kontrast:** Es werden nur Theme-Tokens verwendet, die in beiden Modi definiert sind; keine neuen Farbentscheidungen.
- **Barrierefreiheit:** Das Gast-Kennzeichen ist weiterhin zusätzlich zum Hinweistext über die vorhandene Badge sichtbar (Text „Gast“), keine Information nur über Farbe. Der Hinweis ist reiner Text ohne Tooltip, wie in der Spec gefordert, und damit per Tastatur/Screenreader ohne Zusatzinteraktion lesbar. `ActionButtons` behält `aria-label` und bedingte Buttons korrekt (kein leerer Button, wenn `onEdit` fehlt).
- **PWA:** Keine externen Schriften/CDNs hinzugefügt; reine i18n- und Komponentenänderungen.
- **Sprachen:** Neue deutsche und englische Texte sind vorhanden und von vergleichbarer Länge wie bestehende Hinweistexte (`noHelpers`, `directoryUnavailable`); sie stehen in derselben umbruchfähigen Liste wie andere Hinweise, keine Hinweise auf Finnisch/Chinesisch/Griechisch/Bulgarisch nötig, da nur de/en als Quelle gefordert sind (laut Projektkonvention).

Urteil: OK
