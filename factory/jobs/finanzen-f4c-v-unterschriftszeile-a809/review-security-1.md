# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Diff nur in web/finanzen (closing.tsx, index.css, Locales, Tests), e2e, Doku/Hilfe und Versionssprung in modules/finanzen/module.json; kein Server-Code, keine Rechte- oder Manifest-Änderung außer der Version.
- Keine neue Abfrage: `useClosing(year)` in ClosingPage nutzt denselben Query-Key `keys.closingOf(year)` wie YearView (react-query dedupliziert), gcTime/staleTime 0 unverändert; `useMe()` war schon vorher im Einsatz. Keine neuen Daten, keine neuen Endpunkte.
- Vereinsname als React-Textknoten gerendert (Test mit `TSV <Muster> & "Co"` prüft textContent und keine Kindelemente); kein dangerouslySetInnerHTML/innerHTML (no-fixed-colors.test.ts sichert das ab).
- Druck: ClubName nur bei geschlossenem Jahr, `hidden print:block`; Unterschriftszeile `hidden print:flex` nur mit statischen i18n-Texten („Ort, Datum“, „Unterschrift“), keine personenbezogenen Daten. Vorher ausgeblendete Elemente (`print:hidden` bei Knöpfen/Banner) bleiben unverändert; PrintedAt steht weiter im Nachweis, nichts Wichtiges wird im Druck ausgeblendet.
- Keine neuen Abhängigkeiten; keine Logs; keine Geheimnisse.
Urteil: OK
