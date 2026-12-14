# UI-Review Runde 1
Geprüft: Schnellverkauf, Assistent, Verkaufsliste, Beleg, Kunden, Preise, Einstellungen, Auswertung (Quelltext, Diff main...HEAD; Browser nicht gestartet).

## Befunde
1. [niedrig] web/imkerei/src/pages/sales/report.tsx:35 – Die Auswertungstabelle liegt in einem `overflow-x-auto`-Container. Bei 360 px und langen Übersetzungen (Finnisch) kann sie seitlich scrollen. Der Container ist per Tastatur nicht erreichbar und hat keinen Namen. → `tabIndex={0}`, `role="region"` und `aria-labelledby` ergänzen oder die Spalten umbrechen lassen.
2. [niedrig] web/imkerei/src/pages/sales/quick-sale.tsx:79 – Eine kachel ohne Preis ist nur mit `opacity-60` deaktiviert. Der Grund steht als Text „kein Preis“ in der Kachel, das ist in Ordnung. → Kein Handlungsbedarf, nur beim Browsercheck im Dunkelmodus ansehen.
3. [niedrig] web/imkerei/src/pages/sales/quick-sale.tsx:302 – Die untere Leiste (Summe und „Verkaufen“) ist `sticky` und wächst mit Hinweisen (Überbestand, Händlerhinweis, Summenhinweis). Bei 360 px und Finnisch kann sie viel Höhe belegen. → Im Browsercheck bei 360 px prüfen, ob die Kacheln noch sichtbar bleiben.

Positiv:
- Es gibt keine festen Farben und keine Inline-Styles, nur Token-Klassen (`bg-surface-container`, `text-error`, `rounded-large`) und die wiederverwendeten Komponenten `Button`, `Alert`, `Field`.
- Die Bedienelemente haben mindestens 48 px (`min-h-12`, `size-12`, Kacheln `min-h-24`).
- Der Fokus ist sichtbar (`outline-3`, `has-[:focus-visible]`).
- Barrierefreiheit: Die Zahlart ist eine Radiogruppe in einem `fieldset` mit `legend`. Zähler und „−“ haben `aria-label` und eine Ansage für Screenreader. Der Überbestand erscheint als Text mit `role="status"`, nicht nur über Farbe. Der Beleg erhält den Fokus auf der Überschrift.
- Offline: Der Schnappschuss-Hinweis ist sichtbar, die Kundenauswahl ist ohne Netz deaktiviert und erklärt, der wartende Beleg nennt „Nummer folgt“.
- Das 2-Spalten-Raster wird ab `medium` zu 3 Spalten. Texte brechen mit `break-words` um, `min-w-0` ist gesetzt.
- Es gibt keine externen Schriften oder CDNs. Die Menüzeile scrollt absichtlich nur in sich selbst.
- Der Assistent hat „Später“ und „Jetzt nicht“. Die Texte laufen über i18n, de und en liegen vor.

Urteil: OK
