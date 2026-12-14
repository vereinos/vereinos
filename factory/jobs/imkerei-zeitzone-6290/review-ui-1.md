# UI-Review Runde 1

## Befunde

Der Oberflächenanteil dieser Änderung ist rein rechnerisch (Zeitzone statt UTC für Jahr/Datum) und fügt keine neuen Komponenten, Klassen, Farben oder Strings ein:

- `web/imkerei/src/pages/medicine-records.tsx`: `recordYears()` nutzt jetzt `getFullYear()` statt `getUTCFullYear()`. Das Jahres-`<select>` selbst (Markup, Tokens, Labels) ist unverändert, es ändert sich nur, welche Jahreszahlen als Optionen erscheinen.
- `modules/imkerei/internal/ui/medicinerecord.go`: Druckansicht/CSV zeigen Datum/„Erstellt am“ jetzt in der Vereinszone statt UTC; Ablaufdatum bleibt bewusst UTC. Reines Server-Template, keine neuen HTML-Elemente oder Stile.
- `web/imkerei/src/types/index.ts`: nur Kommentaränderung.

Geprüfte Kriterien in Bezug auf diese Anteile:

1. [niedrig] `web/imkerei/src/pages/medicine-records.tsx` – Keine M3/Token-Verstöße, da keine Komponente/Stil geändert wurde; reine Logikänderung.
2. [niedrig] `modules/imkerei/internal/ui/medicinerecord.go` – Druck-/CSV-Ausgabe bleibt Text/Tabelle, keine neuen Layoutelemente; mehrsprachige Lauflängen (de/fi/zh/el/bg) sind von dieser Änderung nicht betroffen, da sich nur Datumswerte, nicht Textlängen oder Spaltenstruktur ändern.
3. [niedrig] Browserbericht `WT/.cache/browsercheck/zeitzone/report.md` – 80/80 grün über alle Abläufe (inkl. `imkerei/bestandsbuch`, `imkerei/planung`) in Desktop/Mobil × Hell/Dunkel; CSP ohne externe Quellen; Hinweise ohne Fehlerstatus (axe ungeprüft 68, Ziele < 48 px mobil 52) sind laut Bericht bestehende Hinweise, nicht durch diesen Job neu eingeführt – diese Änderung fügt keine neuen Bedienelemente ein, die davon betroffen wären.

Keine Befunde der Schwere „hoch“ oder „mittel“: Die Änderung ist auf Datumsberechnung beschränkt, berührt keine Design-Tokens, keine Layouts, keine Übersetzungstexte und keine Bedienelemente.

Urteil: OK
