# UI-Review Runde 1
## Befunde
1. [niedrig] web/imkerei/src/pages/honey/jar-types.tsx:~140 – Einheiten-Auswahl neben dem Gewicht (Grid `1fr auto`) ist bei 360 px mit langer Beschriftung (fi „Yksikkö“) und Hinweis/Fehler im Nachbarfeld knapp, bricht aber dank `minmax(0,1fr)` nicht. → Bei Gelegenheit per Browsercheck mit fi prüfen.
2. [niedrig] jar-types.tsx:~58 – Wechselt man die Einheit g/kg, bleibt der getippte Text unverändert (kein Umrechnen). Das ist nachvollziehbar, die Vorschau/Hinweis fehlt aber. → Optional kurzer Hinweis oder Umrechnung.
3. [niedrig] labels-dialog.tsx:~36 – Vorbelegung 105x74 erscheint erst nach Laden von `useJarTypes()`; das Format kann dabei sichtbar umspringen. → Optional Auswahl bis zum Laden deaktivieren.

Positiv: nur Tokens und bestehende Komponenten (Field, Input, selectClass mit min-h-12), keine festen Farben oder Inline-Styles; Labels an allen neuen Feldern; `break-words`/`min-w-0` in Listenkarte; Information (Art, Gewicht) als Text; Zahlenformat je Sprache über Intl; keine externen Ressourcen; Aktionen bleiben offline gesperrt wie bisher; i18n de/en vollständig; browsercheck (honig, lager) Exit 0 laut build.md.
Urteil: OK
