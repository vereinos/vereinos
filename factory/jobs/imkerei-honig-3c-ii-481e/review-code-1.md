# Code-Review Runde 1
Prüfungen: ./scripts/check – grün

## Befunde
Keine.

Stichproben, die ich geprüft habe und die der Spec entsprechen:
- `harvests.go`: `harvestLot` liefert Kennung/Nummer nur bei `Role == OWNER`, `inLot` für alle; über `TestHarvestLot` (Rollen-Tabelle inkl. leere Rolle) und `TestHarvestLotOwnerOnly` (Liste, Einzelabruf, `weight`/`finalize`) abgedeckt – erfüllt AK1.
- `honeyprint.go`/`honeylabels.go`: Parameterprüfung (Format, `count` 0–1000, `skip` 0..PerSheet-1, Bidi/Steuerzeichen in `origin`/`extra`, Längen) vor Ressourcenprüfung (Charge/Abfüllung 404); `TestHoneyLabels` und `TestHoneyLabelsRefused` decken alle vier Formate, Seitenumbruch, Escaping (`<script>`) und alle genannten 400/404-Fälle einzeln ab – erfüllt AK2/AK3. `origin` fehlend vs. leer übergeben wird korrekt unterschieden (Vorgabe vs. keine Zeile).
- `honeytrace.go`: Druckseite und CSV mit BOM, CRLF, `csvText`-Formelschutz (`=`/`+` am Anfang), Spalte „Art“, de/en-Kopf; `TestHoneyTracePrintCSV` prüft Zeilen für zwei Ernten, Konflikt-Behandlung, gelöschtes Volk, Abfüllung und Bestätigung in beiden Sprachen – erfüllt AK4.
- Alle drei neuen Routen `apiRight(RightWrite, …)`; `TestHoneyRoles` prüft 404 für fremde Chargen (EDITOR/VIEWER/Fremde) und 403 für reine Lese-/Helfen-Rechte für `labels`, `trace/print`, `trace/csv`; `TestHoneyLogs` prüft, dass Losnummer, Sorte, `origin`, `extra`, Name/Anschrift nicht in Logs landen – erfüllt AK5 und die Datenschutz-Vorgabe.
- Oberfläche: `useCreateFillings` ruft `api.createFillings` direkt auf (kein `lib/save.ts`/Queue); `honey-online.test.ts` prüft das als Quelltext-Test (kein `POST …/fillings` außerhalb `lib/api.ts`, `save/queue/sync/offline` kennen Honig nicht) und dass alle `honey.*`/`harvest.*`/`inventory.*`-Schlüssel der Honig-Seiten in de+en existieren – erfüllt AK9 und Textvollständigkeit.
- Lager: `movementTypes('HONEY')` liefert nur `CONSUMPTION`/`ADJUSTMENT`, Losauswahl Pflichtfeld bei Honig-Bewegungen, `CREATABLE_CATEGORIES` schließt `HONEY` vom Anlegen aus, `HoneyLots`-Komponente zeigt Lose mit Bestand/MHD – erfüllt AK10.
- Keine neuen Abhängigkeiten (kein `go.mod`/`package.json`-Diff), nur Standardbibliothek; `styleCSP`/`renderStyled` aus `medicinerecord.go` wiederverwendet statt dupliziert (Einfachheit).
- Modulversion auf `2026.11.12` angehoben, README und `docs/datenschutz/imkerei.md` angepasst (Satz zur Losnummer an der Ernte ersetzt), `packaging/module-images.json` unverändert (kein Eintrag vorhanden, wie im Build-Protokoll vermerkt).

AK12 „manueller Druck 70x37 in Chrome“ bleibt laut Übergabe offen (kein Drucker) – das ist laut Auftrag kein Befund.

Urteil: OK
