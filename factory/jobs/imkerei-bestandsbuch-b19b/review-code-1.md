# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (gofmt, vet, alle Go-Tests inkl. TestImports, Modul-Manifeste, shellcheck; web übersprungen, kein node_modules – wie in build.md vermerkt, unverändert zum Repo-Zustand)

## Befunde
1. [niedrig] `modules/imkerei/internal/report/html.go:113` – `day := func(x *time.Time) string` nimmt einen Zeiger, wird aber an einer Stelle (`day(&d.Date)`, `day(&a.Date)`) stets mit der Adresse eines Werts aufgerufen, der nie nil ist; der Nil-Zweig ("—") ist nur für `a.ExpiryDate` relevant. Funktioniert korrekt, ist aber ein unnötiger Umweg – könnte zwei Funktionen (`day(t time.Time)` und `dayOrDash(t *time.Time)`) sein. Keine funktionale Auswirkung, nur Lesbarkeit.
2. [niedrig] `modules/imkerei/internal/store/holding.go:24` – `HoldingProfile.empty()` prüft nur die vier Pflichtfelder (nicht z. B. zukünftige Felder), was aber exakt der Spec entspricht (5 Felder); keine Änderung nötig, nur als Hinweis für künftige Erweiterungen (Später-Punkt „weitere Betriebsdaten“) dokumentiert.
3. [niedrig] README-Diff an `modules/imkerei/README.md` sehr umfangreich, aber inhaltlich korrekt und konsistent mit dem Code (Rollen-Tabelle, Pflicht-Endpunkte, Datenarten, Ausgabe/Betriebsdaten-Abschnitte). Keine Abweichung gefunden.

Stichproben, die ich geprüft habe und für korrekt halte:
- Vereinszone (AK 4): `records.go` berechnet `from`/`to` über `time.Date(...,loc)` und `-time.Nanosecond`; `Book.withdrawalUntil` addiert Kalendertage statt 24h-Vielfache, um DST-Sprünge zu vermeiden (begründete, dokumentierte Abweichung in `build.md`, mit `TestDays` abgedeckt) – nachvollziehbar und spec-konform, da Spec nur „Tage“ in der Vereinszone verlangt, nicht die exakte 24h-Rechnung.
- Escaping/Formel-Schutz (AK 5): HTML nutzt durchgehend `html/template` (kein `text/template`), CSV-Formel-Schutz (`csv.go:33-41`) prüft genau die in der Spec genannten Zeichen (`=+-@`, Tab, CR) nur bei Textfeldern (`csvCell.text`), Zahlen/Labels (`own(...)`) bleiben unverändert – durch `TestMedicineRecordsBookEscapes` und die CSV-Golden-Werte (`-5`, `=HYPERLINK`) abgedeckt.
- Header/CSP (AK 6): CSP-Hash wird aus der tatsächlich ausgelieferten `style`-Konstante berechnet (`html.go:46-50`) und im Test gegen das tatsächlich gesendete `<style>` nachgerechnet (`records_test.go:138-145`); `Content-Disposition` je Sprache korrekt.
- Pfad-Validierung (AK 7): Regex `^([0-9]{4})\.(html|csv)$` schließt `.HTML`, `.pdf`, `26.csv`, `02026.csv` korrekt aus (404); Jahr-Grenzen (2000…aktuelles Jahr+1) ergeben 400; Helfer (Bernd) sehen im eigenen Druck/CSV nichts von Annas Stand (Test `TestMedicineRecordsBook`, Abschnitt „Bernd“).
- Pflicht-Endpunkte (AK 8): `/vos/export` liefert `holdingProfile` korrekt (inkl. `null` nach Erase, in derselben Transaktion gelöscht, `members.go` `Erase`), `/vos/records` führt `holding_profiles` mit Zweck/Rechtsgrundlage/Löschfrist/Empfänger in de/en.
- Logs (AK 9): `log_test.go` ergänzt Marker für Name, Straße, Ort, Registriernummer und Telefon, auch für abgelehnte Anfragen (zu lang, unbekanntes Feld, `phone`), inklusive der neuen Routenmuster.
- Migration (AK 1): `TestMigration0010` prüft, dass eine 0009-Datenbank mit allen Tabellen unverändert bleibt und `user_version` 10 ist; `holding_profiles` bleibt leer.
- Betriebsdaten (AK 2): tabellengetriebener Test `TestHoldingProfileAPI` deckt Trimmen, Leerwert→null, zu lang, unbekanntes Feld, nicht-leeres `phone`/`email`/`association`, 11×null ohne Datensatz, Isolation zwischen Personen, `403` ohne Recht und bei Cross-Origin-PUT.
- Datensparsamkeit: `holding_profiles` STRICT-Tabelle mit CHECK-Constraints je Länge, DB verweigert leere Strings zusätzlich zur API-Validierung (defensiv, von `TestHoldingProfile` abgedeckt).
- Modulgrenzen: keine neuen Abhängigkeiten, keine Kern-Importe in `internal/report`; Paket ohne Datenbankzugriff, reine Formatierung.

Keine hohen oder kritischen Befunde gefunden. Die Abweichung bei der Wartezeitberechnung ist in `build.md` begründet und mit Test abgedeckt, ebenso die Bezeichnung „Einkauf/Korrektur“ statt „Kauf/Korrektur“ (reine Wortwahl, von der Spec nur beschreibend gemeint).

Urteil: OK
