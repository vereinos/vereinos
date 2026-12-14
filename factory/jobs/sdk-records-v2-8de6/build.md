## Runde 1
Status: FERTIG
Commits: 043a2ff sdk: add vos-records.v2 with recipients, transfers and measures
Geändert:
- `sdk/contracts/vos-records.v2.json` (neu): alle Felder von v1 plus `toms` (0–50 Texte), je Record `recipient_categories` (Enum, `uniqueItems`, max. 5) und `third_country_transfers` (0–20 `{country ^[A-Z]{2}$, recipient, safeguard enum, details}`); nur Schlüsselwörter, die `vosconform` kennt, kein `if/then`.
- `sdk/vosconform/validate.go`: Konstante `RecordsV2`, `RecordsContract(body)` (nur v1/v2; Fehler ohne Werte, JSON-Fehler werden bewusst nicht eingepackt, weil `encoding/json` Zeichen aus dem Body zitiert); ID-Eindeutigkeit gilt weiter für alle `vos-records.*`.
- `sdk/vosconform/validate_test.go`: Tabellenfälle für v2 (leere und gefüllte Arrays; abgelehnt: unbekannte/doppelte Kategorie, `gb`, `GBR`, unbekannte Garantie, fehlendes `toms`/`third_country_transfers`/`recipient_categories`, unbekannte Eigenschaft in Record und Hülle, doppelte ID, 6 Kategorien, v2-Felder unter v1 und umgekehrt), `TestRecordsContract`, keine Werte in Fehlern, `TestRecordsV2KeepsV1` (v2 enthält jede v1-Record-Eigenschaft mit gleichem Schema).
- `sdk/vosconform/conformtest/conformtest.go`: `Options.RequireRecordsV2`; `/vos/records` wird gegen den genannten Vertrag geprüft. Prüfung der Antwort in `recordIDs(reporter, …)` ausgelagert (kleines Interface statt `*testing.T`), damit ein Test das Durchfallen beobachten kann; `Run` behält seine Signatur.
- `sdk/vosconform/conformtest/conformtest_test.go`: Referenzmodul auch in v2 (mit `RequireRecordsV2`), `TestRecordIDs` (v1 fällt mit `RequireRecordsV2` durch, ungültige Kategorie, fehlendes `toms`, v3, ohne `contract`).
- `core/internal/records/records.go`: `Record.RecipientCategories`, `Record.ThirdCountryTransfers`, `Transfer`, `Doc.TOMs`; `records.Core` bleibt v1 und byteweise gleich (SHA-256 der JSON-Ausgabe vor/nach geprüft).
- `core/internal/records/records_test.go`: `TestCoreStaysV1`, `TestDocRoundTrip` (leere v2-Arrays bleiben `[]`, v1 bekommt keine neuen Felder).
- `core/internal/ropa/ropa.go`: `decode` über `RecordsContract` + passendes Schema; `ModulePart.Contract` (nur bei `ok`) und `ModulePart.TOMs` (immer Liste, leer bei v1/nicht ok).
- `core/internal/ropa/markdown.go`: Zeilen „Empfängerkategorien“/„Drittlandübermittlung“ (mit „Keine“/„None“, mehrere Übermittlungen nummeriert), „Maßnahmen des Moduls“ (auch ohne Records; ohne eigene ein Satz), v1-Hinweis unter der Modulüberschrift; alle Labels und Enum-Bezeichnungen in den de/en-Tabellen; Modultexte maskiert, Enum-Werte nur als feste Labels.
- `core/internal/ropa/ropa_test.go`, `markdown_test.go`: `TestBuildV1AndV2` (beide `ok`, JSON mit `contract`, `toms`, `recipient_categories`, `third_country_transfers`; sechs v2-Verstöße ergeben `invalid`, kein Wert im Log), `TestMarkdownV1AndV2` (de/en), `TestMarkdownV2Details` (keine Modul-TOMs, keine Records, mehrere Übermittlungen, Maskierung von `|`, `#`, `<`, `[`, `` ` `` in Empfänger/Details/TOMs), `TestLabelsInBothLanguages`, `TestLabelsOfTheEnums` (liest die Enums aus dem v2-Schema).
- `core/internal/dataexport/collect.go` + `export_test.go`: Modul-Records auch in v2 annehmen (siehe Hinweise), Test `TestRecordsV2`.
- `modules/chat/internal/vos/records.go`, `vos_test.go`: v2; `messages`/`members` `internal`+`core`, `attachments`/`directory` `internal`, Rest `[]`; keine Übermittlung; 3 TOMs. Test prüft mit `vosconform.Validate(RecordsV2)` und `conformtest` mit `RequireRecordsV2`. `vos.go`, `vostoken`, Login nicht berührt (paralleler Job).
- `modules/imkerei/internal/api/vos.go`, `vos_test.go`: v2; jede Verarbeitung nennt ihre Kategorie ausdrücklich; `map-tiles` und `geocoder` `third_party` mit Übermittlung `GB`/`adequacy` an die OpenStreetMap Foundation, `details` nennt Standard-Host, `IMKEREI_MAP_TILES` bzw. `IMKEREI_GEOCODER` und `off`; 3 TOMs. Neuer `TestVosRecordsV2`, `conformtest` mit `RequireRecordsV2`.
- Doku: `sdk/pflicht-endpunkte.md` (Tabelle v1/v2, v2 empfohlen, Feldtabelle, `RecordsContract`, `RequireRecordsV2`), `docs/datenschutz/verzeichnis.md` (Ablauf, Art.-30-Tabelle, Selbstauskunft, JSON-Form, Markdown, Maskierung, Technik, „Später“), `docs/datenschutz/imkerei.md`, `docs/datenschutz/chat.md` (Absatz „Verarbeitungsverzeichnis im Kern“), `docs/datenschutz/auskunft.md` (Prüfung gegen v1 oder v2), `docs/architektur.md` (ein Halbsatz zu v2).
Prüfungen: ./scripts/check – grün. `go test -race` (golang:1, CGO_ENABLED=1) für `sdk/vosconform/...`, `core/internal/records`, `core/internal/ropa`, `core/internal/dataexport`, `modules/chat/internal/vos`, `modules/imkerei/internal/api` – grün. Protokolle in `WT/.cache/check.log`, `WT/.cache/race.log`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **`omitzero` statt `omitempty`** bei den neuen Feldern in `records.Record`/`Doc`: Die Spec nennt `omitempty`; damit würde ein v2-Record mit `recipient_categories: []` im JSON des Verzeichnisses das Feld verlieren und „keine Empfänger“ wäre von „v1, keine Angabe“ nicht zu unterscheiden. `omitzero` (Go ≥ 1.24, go.mod hat 1.27) lässt nur `nil` weg: v1 und `records.Core` bleiben byteweise gleich, v2 behält `[]`. Absicht der Spec (v1 unverändert, neue Felder optional) bleibt erhalten.
- **`dataexport` geändert, obwohl der Auskunftsbericht nicht im Umfang ist:** `collect.go` prüfte Modul-Records fest gegen v1. Mit Imkerei und Chat auf v2 wären deren Zwecke und Fristen aus dem Auskunftsbericht verschwunden („Zwecke/Fristen nicht verfügbar“) und `records.json` fehlte – eine Regression. Die Änderung ist minimal (Vertrag über `RecordsContract`, bei Fehler weiter v1); der Bericht zeigt weiter nur die v1-Felder, `records.json` enthält die ganze Antwort. `TestRecordsV2` schlägt ohne die Änderung fehl (geprüft).
- `ModulePart.Contract` ist `omitempty` (nur bei `ok`), `ModulePart.TOMs` immer eine Liste wie `records` – der Web-Parser ignoriert beide (Teil b).
- Imkerei: Bei `IMKEREI_MAP_TILES=off` meldet das Modul die Übermittlung trotzdem (statische Records); das sagt `details` ausdrücklich, Ableitung aus der Konfiguration steht unter „Später“. `medicine_record_holds` und `keeper_profiles` haben `[]` (nur die Person selbst), nicht `authority`: Die Herausgabe an die Behörde macht die Halterin bzw. der Halter, nicht der Verein.
- `conformtest`: Bei unlesbarem `contract` meldet `recordIDs` den Fehler und prüft Header/Schema gegen v2 weiter, damit auch Header-Fehler sichtbar bleiben (dadurch ggf. zwei Meldungen).
- Neues Docker-Volume `vereinos-gomod` für den `-race`-Lauf angelegt (Modul-Cache), sonst keine Container berührt.

## Runde 2
Status: FERTIG
Commits: db84521 records: no recipients for tombstones, name tile CDN, one contract error
Geändert:
- modules/imkerei/internal/api/vos.go – `inspection_deletions` mit `RecipientCategories: noRecipients` (passend zu „Niemand“); `mapTilesDetails` (de/en) nennt die Auslieferung der Kacheln über das CDN Fastly (USA) mit Verweis auf die Datenschutzerklärung der OSMF.
- modules/imkerei/internal/api/vos_test.go – `TestVosRecordsV2` prüft, dass `inspection_deletions` und `sessions` genau `[]` melden.
- docs/datenschutz/imkerei.md – Kachel-Host-Absatz um den CDN-Weg (Fastly, USA) ergänzt.
- sdk/pflicht-endpunkte.md – Ausrichtung der `:`-Spalte im Beispiel für `conformtest.Options` vereinheitlicht.
- sdk/vosconform/conformtest/conformtest.go – bei unlesbarem `contract` meldet `recordIDs` nur noch diesen Fehler (plus etwaige Status-/Header-Fehler) und prüft nicht mehr zusätzlich gegen das v2-Schema; `jsonAnswer` überspringt das Schema bei leerem Vertrag.
- sdk/vosconform/conformtest/conformtest_test.go – `TestRecordIDs` prüft für „v3“ und „no contract“ genau eine Fehlermeldung.
Prüfungen: ./scripts/check – grün (Protokoll: WT/.cache/check-r2.log)
Review-Punkte:
- review-security-1 #1 (`inspection_deletions` → keine Empfänger): behoben, mit Test.
- review-security-1 #2 (CDN Fastly in `details`): behoben in de/en und in docs/datenschutz/imkerei.md.
- review-code-1 #1 (Ausrichtung Codeblock): behoben.
- review-code-1 #2 (doppelte Fehlermeldung bei unlesbarem `contract`): behoben, mit Test.
Hinweise für Reviewer: Nur Kleinkram; keine Änderung an Schema, Kern oder Chat. Im Verzeichnis ändert sich für Imkerei die Empfängerkategorie von `inspection_deletions` (von `internal` auf keine) und der Text `details` von `map-tiles`.
