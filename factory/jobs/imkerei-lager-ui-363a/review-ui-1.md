# UI-Review Runde 1

Geprüft: Diff `main...HEAD` (Seite `/inventory`, Dialoge Anlegen/Ändern/Buchen/Verlauf/Löschen, Menüeintrag „Lager“), Screenshots aus `.cache/browsercheck/full1/screenshots/imkerei/lager/` (desktop/mobile × hell/dunkel, 13 Zustände je Kombination) sowie Quelltext der neuen Komponenten.

## Befunde
Keine Befunde.

Beobachtungen ohne Handlungsbedarf:
- Alle neuen Dateien verwenden ausschließlich gemeinsame Komponenten (`Button`, `Badge`, `Alert`, `Modal`, `ConfirmDialog`) und Tailwind-Token-Klassen (`bg-surface-container-low`, `text-on-surface-variant`, `rounded-large`, `accent-primary` …). Keine Treffer für feste Hex-/rgb-Farben oder `style={{…}}` in den geprüften Dateien.
- Bedienelemente (Checkbox-Label, Radio-Labels im Bewegungsdialog, Buttons) sind mit `min-h-12` bzw. den Button-Varianten ≥ 48 px hoch; auf 360 px (mobile-Screenshots) kein horizontales Scrollen, Karten brechen Text sauber um (`break-words`).
- Hell/Dunkel: Screenshots zeigen durchgängig ausreichenden Kontrast (Text, Badges „Mindestbestand unterschritten“/„läuft bald ab“/„abgelaufen“ sind zusätzlich mit Text und Icon markiert, nicht nur über Farbe).
- Barrierefreiheit: Icon-Buttons (Bearbeiten/Archivieren/Löschen) haben `aria-label` und `title`, Fokusringe in den Screenshots sichtbar (z. B. Mindestbestand-Feld, Ablaufdatum-Feld), Lösch-Bestätigung als eigener Dialog mit „Abbrechen“/„Löschen“, Offline-Hinweis über `aria-describedby` (`useOfflineReason`) wie spezifiziert.
- PWA/Netz: „Lager nur mit Netz“-Hinweis und deaktivierte Schreib-Knöpfe im Screenshot `10-lager-ohne-netz.png` sichtbar; keine externen Schriften/CDNs im Diff.
- Nav: Menüeintrag „Lager“/„Stock“ laut Diff und `nav.test.ts` (Längentest ≤ 12 Zeichen de/en) angepasst.

Urteil: OK
