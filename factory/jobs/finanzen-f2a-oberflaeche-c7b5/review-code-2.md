# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (inkl. Typen und Tests der Oberfläche, Modul-Manifeste)
## Befunde
Merge mit F1d/F1d-ii: Version 2026.11.8 in module.json, README-Stand-Satz (F1d-ii, F2a-i, Jahresübersicht/Kassenbericht mit Druck) und der F1d-Abschnitt sind konsistent; die Routen (overview, printout) kommen aus main und laufen durch die grünen Modultests. Kein Konflikt-Rest.
Nacharbeit gegen die Reviews: UI 1 (Chip bricht um, Select unsichtbar darüber, Label per htmlFor, Fokusring per focus-within), UI 2 (Karten unter 840 px), UX 1–6 (Leer-Text mit Hilfelink, dialogText, reverse.dayLastOfYear, cash_negative, askClose, aria-describedby an Fortsetzen) und Code 1 (area weglassen) sind umgesetzt und durch Tests belegt.
1. [niedrig] web/finanzen/src/lib/booking.ts (bookBody) – `lineArea(...) as Area` ist ein Cast; sicher nur, weil die Validierung vorher leere Bereiche abfängt. → Optional: kurzer Kommentar oder Typ-Guard.
2. [niedrig] README/Hilfe/Locales – Der Satz „eine Oberfläche dafür folgt“ muss mit F2a-ii raus; im build.md vermerkt, bitte im Backlog festhalten.
Urteil: OK
