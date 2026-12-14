# UI-Review Runde 2
Statische Prüfung von who-may-what.tsx und index.css. Die Seite wurde nicht im Browser geprüft.

Behoben aus Runde 1:
1. Tabellencontainer: `role="region"`, `aria-label`, `tabIndex={0}` und sichtbarer Fokus (`focus-visible:outline-3 … outline-ring`) stehen am Container (who-may-what.tsx:301-305). Behoben.
2. Panels: Sie stehen jetzt über der Tabelle (`RolePanels`, Zeile 229-237). Das neu geöffnete Panel bekommt den Fokus auf seine Überschrift (`tabIndex={-1}`, Zeile 132-135), die also vorgelesen wird. Behoben.
3. Schließen: Jedes Panel hat einen Button "Schließen". Er gibt den Fokus an den Auslöser zurück (`close`, Zeile 152-155). Das gilt auch nach dem Verkleinern auf dem Handy. Behoben.
4. Druck: `@page wide { size: landscape }` mit `body:has([data-print-overview]) { page: wide }` setzt Querformat. Das Druck-CSS (helles Schema, Rahmen in CanvasText, `break-inside: avoid`) gilt jetzt auch für die Übersicht. Zusätzlich gilt `print:wrap-break-word`. Behoben.
5. Spaltenkopf-Button: `min-h-12 min-w-12` (Zeile 55). Behoben.
6. Zebra-Zeilen: `even:bg-surface-container-low`, im Druck `print:bg-transparent`. Das sind Tokens ohne feste Farben. Der Unterschied ist nur Dekoration, keine Information hängt daran. In Ordnung.

Keine neuen Probleme gefunden: keine festen Farben, keine Inline-Styles, Panels und Liste im Druck ausgeblendet, kein Fokusverlust beim Schließen.

## Befunde
1. [niedrig] web/app/src/index.css:57-62 – Die benannte Seite (`page: wide`) wird von Firefox und Safari teils nicht unterstützt. Dort bleibt es beim Hochformat, und die Inhalte bleiben durch das Umbrechen lesbar. Das ist ein Rückfall ohne Schaden. → Kein Handlungsbedarf, optional in der Hilfe auf Querformat hinweisen.

Urteil: OK
