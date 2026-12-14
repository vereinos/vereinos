# UI-Review Runde 1

## Befunde
Keine.

Geprüft: `web/app/src/pages/connect.tsx`, `connect.test.tsx`, `lib/mcp.ts`, `lib/mcp.test.ts`, Locales `de.json`/`en.json` sowie der Browsercheck-Bericht `WT/.cache/browsercheck/20261110T155044Z` (52/52 grün, Screenshots `core/ki-anwendungen/*/02-zustimmung.png` hell/dunkel, Desktop/Mobil).

- **Material 3:** Neue Gruppen-Überschrift (`h3`, `text-title-small`) und Liste nutzen dieselben Tokens wie der bestehende Kern-Werkzeug-Block (`text-body-medium`, `text-body-small`, `text-on-surface-variant`), keine festen Farben oder Inline-Styles, keine neu gebaute Listen-/Card-Komponente.
- **Responsiv:** Mobile-Screenshot (360–412 px) zeigt die Gruppe „Aus dem Modul „Imkerei““ ohne Umbruchprobleme, Buttons bleiben nutzbar; Desktop nutzt die vorhandene Spaltenbreite der Karte weiter sinnvoll.
- **Hell/Dunkel:** Beide Themen in den Screenshots geprüft, Kontrast der neuen Texte entspricht dem bereits geprüften Muster (gleiche Tokens wie `readOnly`-Hinweis).
- **Barrierefreiheit:** Jede Modulgruppe hat eine eigene `aria-labelledby`-Section mit `h3`; der personenbezogene Hinweis steht als eigener Text (`mcp.connect.personal`), nicht nur farblich abgesetzt. Tastatur-/Fokusverhalten unverändert, da keine neuen interaktiven Elemente hinzukamen.
- **PWA:** Keine externen Schriften/CDNs, nur lokale i18n-Strings.
- **Sprachen:** `localText` mit Rückfall (Oberflächensprache → en → de → Fallback) deckt fehlende Übersetzungen ab; Modul-/Werkzeugnamen und `break-all` an bestehenden Stellen (Host, Redirect-URI) fangen lange Zeichenketten ab. Deutsche und englische Testfälle vorhanden (`connect.test.tsx`), kein Hinweis auf Layoutbruch bei langen Titeln.
- Browsercheck-Bericht bestätigt: keine neuen Befunde auf `/verbinden` (Schritt „Zustimmung“); vorhandene Hinweise (Ziel < 48 px, axe „ungeprüft“) liegen ausschließlich auf `/konto/sicherheit`, nicht in diesem Diff.

Urteil: OK
