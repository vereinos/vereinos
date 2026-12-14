# UI-Review Runde 1
Grundlage: Diff web/, spec.md, build.md, Browserbericht 20261125T125041Z (24/24 grün, keine Funde; axe-Hinweise nur "ungeprüft" in sdk/nav). Screenshots nicht einzeln durchgesehen.

## Befunde
1. [niedrig] web/spenden/src/components/receipt-list.tsx:56 – Zeilenaktionen (Drucken, Widerrufen) stehen bei 360 px in einer flex-wrap-Reihe; bei langen Übersetzungen (fi) bricht es um, das ist ok, aber die aria-label ("Drucken Nr. …") überschreiben den sichtbaren Text, WCAG 2.5.3 (Label in Name) wäre nur erfüllt, wenn der sichtbare Text am Anfang des Namens steht → prüfen, dass die Übersetzungen mit dem sichtbaren Wort beginnen (de/en/fi).
2. [niedrig] web/spenden/src/components/issue-dialog.tsx:224,300 – Radio und Checkbox sind 20 px (size-5), die Zeile hat min-h-12, aber die Breite der Trefferfläche ist nur das Label; passt (Label klickbar). Kein Handlungsbedarf, nur Hinweis: bei mobiler Breite Fehlertext `ms-8` ist an die Checkbox-Breite gekoppelt; bei Änderung von size-5 mitziehen.
3. [niedrig] web/spenden/src/components/receipt-list.tsx:38 – Umschaltung Tabelle/Karten über useWide (840 px) statt CSS; kurzes Flackern beim ersten Rendern möglich, gleiche Lösung wie donation-list, daher konsistent.

Geprüft ohne Befund:
- Material 3: keine festen Farben, keine Inline-Styles; nur Token-Klassen (bg-surface-container-low, text-on-surface-variant, border-outline-variant, rounded-medium, Typo-Klassen) und Komponenten aus @vereinos/ui (Badge, Button, Alert, Field).
- Responsiv: Karten unter 840 px, Tabelle mit overflow-x-auto nur im Tabellencontainer; Auswahl-Checkbox und Links min-h-12/min-w-12.
- Hell/Dunkel: Browserprüfung in beiden Themen grün (axe Kontrast ohne Funde); Zustand wird als Text im Badge genannt, nicht nur über Farbe.
- Barrierefreiheit: Checkboxen mit aria-label inkl. Nummer, aria-invalid/aria-describedby bei fehlenden Häkchen, Sperrhinweis role=status, Druckfehler role=alert, Tabellenköpfe mit scope, sr-only-Spaltenüberschriften, Gruppe mit fieldset/legend.
- PWA/Sprachen: keine externen Ressourcen; Layout mit flex-wrap und logischen Eigenschaften (text-start, ms-8); de/en-Texte vollständig. Eingabefelder mit festen Maximalbreiten (max-w-24 Land, max-w-32) sind für Länderkürzel/PLZ ausreichend. Offline-Fehler laufen über errors.ts.

Urteil: OK
