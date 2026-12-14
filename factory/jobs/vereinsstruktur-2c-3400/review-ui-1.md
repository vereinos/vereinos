# UI-Review Runde 1

## Befunde
– keine

Geprüft: `admin-group-print.tsx` (neue Druckansicht), Print-Stylesheet in `index.css`, Menüeintrag „Drucken“ auf `admin-group.tsx` (jetzt auch für Lesende sichtbar, Schreibaktionen bleiben bedingt), Router-State-Bereinigung in `admin-groups.tsx`/`admin-group.tsx`/`groups-wizard.tsx`, Live-Ansage beim Entfernen einer Regelzeile in `group-rule-editor.tsx`, sowie die zugehörigen Locale-Einträge (de/en) und Tests.

- Material 3: Druckansicht verwendet nur vorhandene Komponenten (`Button`, `PageHeading`, `ActionMenu`, `wrapButtonClass`) und Tailwind-Utility-/Token-Klassen (`border-outline-variant`, `text-on-surface-variant`, `text-body-large` usw.), keine Inline-Styles oder feste Farbwerte. Die Druck-Sonderregel in `index.css` nutzt System-Farbschlüsselwörter (`Canvas`/`CanvasText`), passend zum bereits bestehenden Muster für Listen/Prüfprotokoll – kein Bruch mit dem Token-Konzept.
- Responsiv: Tabelle ist `table-fixed`/`w-full` mit `wrap-anywhere` in den Zellen, Knöpfe nutzen `wrapButtonClass`; der Knopfbereich ist `flex-wrap`. Keine festen Breiten, die bei 360 px überlaufen würden. `./scripts/browsercheck --core` lief laut `build.md` für `core/gruppen`, `core/mitglieder`, `core/export` grün (360 px/Desktop, hell/dunkel, CSP, axe).
- Hell/Dunkel: Bildschirmdarstellung läuft über Theme-Tokens; der Druckmodus erzwingt bewusst `color-scheme: light` mit `Canvas`/`CanvasText`, damit helle Schrift des Dunkelmodus auf Papier nicht verschwindet – konsistent mit der bestehenden Begründung im Kommentar.
- Barrierefreiheit: `aria-live="polite"`/`aria-atomic` für die Ansage „Zeile N entfernt“ (nicht nur visuell, Fokus wandert ohnehin zur Nachbarzeile); Druck-Knöpfe sind reguläre `Button`-Elemente mit sichtbarem Fokus; Tabelle hat `scope="col"`; `role="status"`/`role="alert"` für Lade-/Fehlerzustände; Tab-Titel trägt nie den Gruppennamen (`PageHeading documentTitle`), der Name steht aber sichtbar in der H1 – entspricht dem bestehenden Muster und der Datenschutzvorgabe.
- PWA/Keine CDNs: Keine externen Schriften/Icons hinzugefügt (lucide-react wie überall im Projekt); Druckansicht lädt nur über die bestehende API.
- Sprachen: de/en-Strings mit Pluralformen (`asOf_one`/`asOf_other`); Name/Vorname-Spalten sind schmal, aber `wrap-anywhere` verhindert Überlauf bei langen Namen/anderen Schriftsystemen.

Urteil: OK
