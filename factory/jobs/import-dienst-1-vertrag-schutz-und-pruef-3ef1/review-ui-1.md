# UI-Review Runde 1

Geprüft: die einzige Oberflächenänderung, `web/app/src/pages/calendar.tsx` mit Test (Commit f7641c886).

- Die Korrektur ist richtig: `addDays(new Date(), 0)` liefert die lokale Mitternacht, wie `parseDay` beim Datum aus der Adresse. `onDay` erwartet den Tagesbeginn, damit bleiben beendete Termine von heute in der Tagesliste der Monatsansicht.
- Kein Eingriff in Markup, Stile oder Texte. Design-Tokens, Responsivität, Hell/Dunkel, Barrierefreiheit, PWA und Sprachen sind nicht berührt.
- Der neue Test in `calendar.test.tsx` deckt den Fall ab (Uhrzeit 23:30, Termin am Mittag).
- Der Browsercheck `--core` ist laut `build.md` grün (232/232). Ich habe weder ihn noch die Tests selbst ausgeführt.

## Befunde
Keine.

Urteil: OK
