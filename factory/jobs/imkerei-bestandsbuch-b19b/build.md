## Runde 1
Status: FERTIG
Commits: 9bfb04b imkerei: print the medicine record per year as HTML and CSV
Geändert:
- `modules/imkerei/internal/store/migrations/0010_holding_profiles.sql` – neue Tabelle `holding_profiles` (STRICT, `owner_sub` PK, 5 Felder mit Längen-CHECK, `updated_at`); 0001–0009 unverändert.
- `internal/store/holding.go` – `HoldingProfile`/`SaveHoldingProfile` (alle Werte `nil` löscht die Zeile), Lesen für den Export.
- `internal/store/store.go` – `Store.Location()`.
- `internal/store/members.go` – Export liefert `HoldingProfile`, Erase löscht die Zeile in derselben Transaktion (nicht gesperrt).
- `internal/report/` (neu: `report.go`, `html.go`, `csv.go`, `texts.go`, Tests, `testdata/*.html|*.csv`) – Druckseite über `html/template` mit konstantem `<style>` und `CSP` mit dessen SHA-256, CSV wie `buildMedicineRecordsCsv` plus Formel-Schutz, Texte de/en aus den Stockkarte-Locales, Zahlen-/Tagesformat je Sprache, Tage in der Vereinszone.
- `internal/api/holding.go` – `GET`/`PUT /api/holding/profile` (11 Felder, getrimmt, leer → `null`, die 6 nicht benötigten Felder nur leer erlaubt).
- `internal/api/records.go` – `GET /api/inventory/medicine-records/{file}`: Pfad-Regex (sonst 404), Jahr 2000…aktuelles Jahr+1 in der Vereinszone (sonst 400), Abfrage `[1.1.Y, 1.1.Y+1) − 1 ns`, Header (CSP, nosniff, no-store, no-referrer, Content-Disposition je Sprache).
- `internal/api/server.go` – Routen (Recht `drucken`, auch für `PUT`), Store-Interface (`Location`, `HoldingProfile`, `SaveHoldingProfile`), `Config.Now` als Uhr für „Erstellt am“ und die Jahresgrenze (nil = `time.Now`, `cmd/imkerei` unverändert).
- `internal/api/vos.go` – `/vos/export` mit `holdingProfile` (5 Felder + `updatedAt` oder `null`), `/vos/records` mit `holding_profiles`.
- Tests: `store/holding_test.go` (TestMigration0010, TestHoldingProfile, TestLocation), `api/holding_test.go`, `api/records_test.go` (Golden `medicine-records-2026-de.html|-en.html|-de.csv`, Vereinszone Berlin/UTC, Escaping, Pfade, Rechte, Helfer), `log_test.go` um Betriebsdaten-Marker und die neuen Routen ergänzt; `env_test.go` mit `newEnvIn(t, loc)` und `Now`; JSON-Goldens `vos-export*.json` nur um `"holdingProfile": null` ergänzt.
- `store/feeding_test.go` – Befüllung der 1d-i-Datenbank als `seed1dI`/`tables1dI` herausgezogen (für TestMigration0010 wiederverwendet), `user_version` gegen `latest(t)` statt fest 9.
- `.gitattributes` – `**/testdata/*.csv -text`, sonst würde `eol=lf` die CRLF der CSV-Goldens beim Commit zerstören.
- `README.md` – Stand 1d-ii, Aufbau, API-Tabelle, Abschnitte „Ausgabe“ und „Betriebsdaten“, Rollen, Pflicht-Endpunkte, Datenarten, Logs.
Prüfungen: ./scripts/check – grün (gofmt, vet, alle Go-Tests inkl. TestImports, Manifeste, shellcheck; web übersprungen, kein node_modules)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung „Wartezeit bis“:** Statt das JSON-`withdrawalUntil` (Datum + n × 24 h) in die Zone umzurechnen, nimmt die Ausgabe den Kalendertag der Behandlung in der Vereinszone plus n Kalendertage (`AddDate`). Außerhalb der Nächte der Zeitumstellung ist das Ergebnis identisch; um die Umstellung herum würde die 24-h-Rechnung den Tag sonst um einen verschieben (Test `TestDays`). Das JSON bleibt unverändert.
- **Art-Text:** „Einkauf“/„Korrektur“ (de) bzw. „Purchase“/„Correction“ wie `movementTypes` von Stockkarte; die Spec nennt „Kauf/Korrektur“ nur beschreibend.
- **Golden-Tests:** Die drei Goldens aus AK 3 liegen End-to-end in `api/testdata` (mit gesperrtem Eintrag, Erwerb, `-5`, Behandlung ohne Charge/Wartezeit); `report/testdata` hat zusätzlich Goldens zu einem festen `Book` (inkl. leerem Jahr und en-CSV).
- **Leeres Profil:** `PUT` mit lauter leeren Werten löscht die Zeile (Löschfrist „bis die Person die Werte leert“); `GET` liefert dann wieder 11 × `null`, der Export `null`.
- **Mengen im Druck:** Erwerb wie `formatStockQuantity` (ab 1000 g/ml in kg/l), Anwendungen wie `formatStockNumber` + Einheit (`pcs` → „Stk.“/„pcs“); höchstens zwei Nachkommastellen, Tausendertrennung je Sprache. CSV ungerundet mit Punkt in der gespeicherten Einheit.
- **Formel-Schutz** gilt für alle Textfelder aus Nutzereingaben (Mittel, Einheit, Charge, Lieferant, Stand, Volk, Anwender, Bemerkung), nicht für die vom Modul formatierten Labels, Tage und Zahlen.
- Fehlertexte nennen nur Feldnamen (`holderName is too long`, `phone is not supported yet`), nie Werte; der Log-Test prüft Name, Straße, Ort, Registriernummer und Telefon als Marker.
