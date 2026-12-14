## Runde 1
Status: FERTIG
Commits: f371132c beitraege: charge runs, cancellations, payments and retention (B1b)
Geändert:
- `modules/beitraege/internal/store/migrations/0002_charges.sql` – `charges`, `payments`, `member_holds` (alle STRICT), beide UNIQUE-Teilindizes, CHECKs auf Vorzeichen je Methode/Storno, Trigger gegen UPDATE (Ausnahme nur `created_by_sub → NULL`, alle übrigen Spalten gleich) und DELETE vor `retain_until`.
- `store/charges.go` – `RetainYears`/`RetainUntil` (einzige Stelle der Fristregel), `insertCharge`/`insertPayment` (einzige INSERTs, setzen `retain_until`), Vorschau/Lauf (`_txlock=immediate`, `expect`-Vergleich), Liste/Detail, Storno, Korrektur, Zahlung, Verrechnung, Erstattung, offene Posten (Summen in Go mit Überlaufprüfung), `PurgeCharges`.
- `store/calc.go` – reine Rechenregeln: `prorate`, `reduce`, `computePlan` (Satz am ersten Tag je Teilzeitraum, Hinweise), `checkResolvable` (Pseudonym-Sperre > 20 % und ≥ 5).
- `store/period.go` – die vier Zeitraumformen, Teilzeiträume.
- `store/subjects.go` – Export Mitglied (Posten/Zahlungen ohne `created_by_sub`, `held_since`) und Konto (`charges_created`/`payments_created` ohne Pseudonyme und Notiz); Erase Mitglied legt `member_holds` an, Erase Konto leert `created_by_sub`.
- `store/store.go`, `data.go`, `validate.go` – `Options.Now`, neue Fehler, `querier`, Lesefunktionen auch in Transaktionen, `ValidCoreID`.
- `coredir/coredir.go` – `Memberships(ctx)` (alle Seiten, je Aufruf frisch, Formprüfung), `RegisterMembers(ctx)` (frisch, mit ETag je Seite), gemeinsames `get`.
- `fakecore/fakecore.go` – `/api/v1/module/memberships` seitenweise mit ETag.
- `api/charges.go`, `server.go`, `vos.go`, `records.go` – zehn neue Routen, Fehlercodes, `retained` bei gesperrtem Mitglied, Records `charges`, `payments`, `member_holds`, `memberships_read` (Fristtext mit `store.RetainYears`).
- `cmd/beitraege/main.go` – täglicher Fristlauf, loggt nur Anzahlen.
- `module.json` – 2026.11.2, `core.memberships.read`; `packaging/unreleased-modules` unverändert.
- `README.md`, `docs/datenschutz/beitraege.md` – Routen und Regeln; Frist als Regel in Worten mit Beispiel, Abschnitt „Prüfpunkt R6“ mit den sechs Fragen.
- Tests: `store/charges_test.go` (RetainUntil-Tabelle, AST-Grep-Test, Migration auf B1a-DB, Trigger je Spalte, Fristlauf mit Uhr „Posten 2007 mit Storno 2010“, Zeiträume, Rechentabelle, Pseudonym-Tabelle, Überlauf), `api/charges_test.go` (Lauf, parallele Läufe, Sperre, Storno/Korrektur, offene Posten mit Grenzen und Filtern, ungültige Eingaben, Erase mit Sperre, Export), Rollentabelle um alle neuen Routen erweitert, `TestConformance` mit `RetainedData`, `TestLogs` um Lauf/Storno/Zahlung/Erstattung/Erase, `coredir`- und `main`-Tests.
Prüfungen: ./scripts/check – grün
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **R6 in einer Zeile:** Code `RetainYears` in `store/charges.go`; `/vos/records` liest die Konstante; in der Doku steht die Zahl nur im Absatz „Frist für Belege“ (eine Zeile mit Beispiel). `TestRecordsDocumented` prüft `**<RetainYears> Jahre**` in der Doku und den Text in `/vos/records`; `TestRetainUntil` nennt die Erwartungswerte für 8 Jahre (bei 10 Jahren mit anzupassen).
- **Abweichung „mit ETag“ bei Zugehörigkeiten:** Spec verlangt ETag und zugleich, dass die Pseudonyme aus den Zugehörigkeiten nur während des Laufs im Speicher bleiben. Ein ETag nützt nur mit behaltenem Seiteninhalt; ich habe die Datensparsamkeit vorgezogen: `Memberships` hält nichts zwischen Läufen und sendet darum kein `If-None-Match`. Das Register wird je Lauf frisch mit ETag gelesen (es liegt ohnehin als `register_cache` im Speicher). Kommentar in `coredir.go`, README.
- **Annahmen der Rechenregeln:** „Eintritt“ ist `started_on` der überlappenden Zugehörigkeit dieser Beitragsart (bei mehreren die früheste); „im Zeitraum“ heißt nach dem ersten Tag (Eintritt am 1. zählt voll, auch bei NEXT). Bei einem Satzwechsel mitten im angefragten Zeitraum gilt je Teilzeitraum der Satz an dessen erstem Tag, aber nur, wenn sein Rhythmus zum Teilzeitraum passt (Monatssatz bis Juni, Jahressatz ab Juli → für 2027 nur Januar–Juni). PERCENT rundet den Abzug kaufmännisch. `fee_type_without_rate` = am ersten Tag des angefragten Zeitraums gilt kein Satz. `proof_missing_or_old` = Prüfdatum fehlt oder liegt vor Beginn − 12 Monate.
- **Korrektur:** Neuposten hat `base_cents = amount_cents` und keine Ermäßigungskopie (Betrag von Hand).
- **Vorschau-Recht:** `POST /api/charge-runs/preview` verlangt `beitraege.verwalten` (liest alle Zugehörigkeiten beim Kern, erster Schritt des Laufs); Spec sagt nur „Lesen lesen, Schreibendes verwalten“.
- **Neue Codes über die Spec hinaus:** `422 unknown_charge` (Posten im Body unbekannt, wie `unknown_reduction` in B1a), `409 different_members` (Verrechnung über Mitglieder), `409 is_cancellation` auch für Zahlung/Verrechnung/Erstattung auf ein Storno. `GET /api/open-items` ohne `state` = `open`.
- **Fristlauf:** löscht nach dem früheren Datum aus Store-Uhr und `date('now')` (Muster Imkerei), Schlüssel einzeln, Zahlungen vor Posten; Sperren ohne Posten danach. `created_at` ist UTC; Jahr der Frist daraus (an Silvester ab 23 Uhr MEZ also ein Jahr früher als nach Ortszeit, praktisch ohne Folge, weil Fälligkeit/Zahltag als Datum mitzählen).
- Lesen-im-Lauf: Die Berechnung läuft in der Schreibtransaktion des Laufs (gleiche Funktion wie die Vorschau), dadurch erkennt ein paralleler zweiter Lauf `preview_changed` (Test mit vier gleichzeitigen Läufen).

## Runde 2
Status: FERTIG
Commits: df7360a3 beitraege: bound due_on/paid_on, club time zone for today
Geändert:
- `store/validate.go` – `minDate` (2000-01-01), `validPaidOn` (bis heute + 1 Jahr), `validDueOn` (bis Ende des Zeitraums + 2 Jahre).
- `store/charges.go` – `RetainUntil` deckelt das Jahr bei 9999 (nie fünfstellig); `Payment.Validate(today)` und `Refund` prüfen den Bereich von `paid_on`; `CorrectCharge` prüft `due_on` gegen den Zeitraum des Postens (in der Transaktion, nach dem Laden); `Offset` setzt `paid_on` auf heute in der Vereinszone; Kommentar zu `Existing` in `prepareRun`.
- `store/store.go` – `DefaultZone`, `Options.Location`, `today()` in der Vereinszone (wie Imkerei).
- `cmd/beitraege/main.go` – `VOS_TIMEZONE` (Standard `Europe/Berlin`, `Local`/ungültig bricht den Start ab), `time/tzdata` (Standardbibliothek), Zone in der Log-Zeile `listening`.
- Tests: `TestDateBounds` (Tabelle `paid_on`/`due_on` an beiden Grenzen, auch 2207 und 9999), `TestToday` (Silvester 23:30 UTC = 01.01. Berlin: Verrechnung datiert 2027-01-01, `paid_on` + 1 Jahr nach Berliner Datum), `TestRetainUntil` um 9991/9992+, `TestLoadZone`, `TestConfigFromEnv` mit `VOS_TIMEZONE`; API: ungültige Bereiche bei Zahlung, Erstattung, Korrektur → `400 invalid`; `TestPseudonymLock` benennt den Fall „Zugehörigkeit ohne Beitragsart zählt als bekannt“. Zahltage 2028 in `TestOpenItems` auf 2027 gezogen (Tests laufen mit echter Uhr).
- `README.md`, `docs/datenschutz/beitraege.md` – Bereiche, `VOS_TIMEZONE`, Verrechnungsdatum in Vereinszone.
Prüfungen: ./scripts/check – grün
Review-Punkte:
- Security [niedrig] Datumsbereiche/fünfstelliges Jahr: behoben (s. o.).
- Code 1 [niedrig] `OpenItems` ohne Grenze: nicht trivial (Abteilung in SQL, Seitengrenze, API-Form) – bleibt für später (B4a), wie im Review vorgeschlagen.
- Code 2 [niedrig] Kommentar zu `Existing`: behoben.
- Code 3 [niedrig] `paid_on` der Verrechnung in UTC: behoben, jetzt Vereinszone.
- Code 4 [niedrig] Zugehörigkeit ohne Beitragsart im Sperren-Test: behoben (eigener Schritt in `TestPseudonymLock`).
Hinweise für Reviewer:
- `due_on` aus der Sollstellung selbst ist nicht zusätzlich begrenzt: Er ergibt sich aus Zeitraum + `due_offset_days` (≤ 364) und liegt damit immer im Bereich; `ParsePeriod` nimmt nur vierstellige Jahre.
- Untergrenze 2000-01-01 gilt nur für neu erfasste Daten; Bestand ist unverändert (Zeilen sind ohnehin unveränderlich).
- `RetainUntil` deckelt statt Fehler: Mit den Grenzen an der API kann nur eine extrem falsche Server-Uhr (Jahr ≥ 9992) den Deckel erreichen; 9999-12-31 bleibt im Textvergleich korrekt.

## Runde 3
Status: FERTIG
Commits: 5d66c1f2 beitraege: bound the year of a charge run to 2000..today+2
Geändert:
- modules/beitraege/internal/store/validate.go – neu `validRunPeriod(p, today)`: Jahr 2000 bis heute + 2.
- modules/beitraege/internal/store/charges.go – `prepareRun` bekommt `today` (`s.today()`, Vereinszone) und prüft den Zeitraum vor allem anderen, gilt damit für `PreviewCharges` und `RunCharges`; sonst `invalid("period")` → `400 invalid`. `ParsePeriod` und damit die Filterparameter behalten den vollen Bereich.
- modules/beitraege/internal/store/charges_test.go – Tabelle in `TestDateBounds` (2000, 1999, 2028, 2029, 2207, 9999, auch mit Halbjahr/Monat); `TestToday` prüft die Vereinszone (Silvester 23:30 UTC: 2029 erlaubt, 2030 nicht).
- modules/beitraege/internal/api/charges_test.go – Vorschau mit 1999, Jahr+4 und 2207 sowie Lauf mit 2207 und gültigem `expect` liefern `400 invalid`.
- modules/beitraege/README.md, docs/datenschutz/beitraege.md – Grenze dokumentiert (die Doku beschrieb die übrigen Datumsgrenzen schon).
Prüfungen: ./scripts/check – grün
Review-Punkte:
- review-security-2 Befund 1 (niedrig, Zeitraum eines Laufs unbegrenzt): behoben.
Hinweise für Reviewer: Vorhandene Tests mit festen Jahren (API 2027/2028, Store 2027) liegen in der Grenze, solange das aktuelle Jahr ≥ 2026 ist. Der API-Test nutzt Jahr + 4 statt + 3, damit er in der Stunde um Silvester (UTC vs. Berlin) nicht kippt. `seedCharge` und `TestPurgeCharges` legen Posten direkt an und laufen nicht über den Lauf.
