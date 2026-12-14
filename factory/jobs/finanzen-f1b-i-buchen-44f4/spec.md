# Finanzen F1b-i: Buchen mit Belegnummer, Storno und Hash-Kette

## Ziel
Der Kassenwart kann im Modul `finanzen` bisher nur Jahre und Konten anlegen, aber nichts buchen. Danach bucht er über die API Einnahmen, Ausgaben und Umbuchungen. Jede Position braucht einen Bereich, jede Buchung bekommt eine lückenlose Belegnummer je Konto und Jahr und ist unveränderlich. Korrekturen gehen nur per Storno, und eine Hash-Kette je Jahr macht Manipulationen sichtbar. Die Grundfassung der Verfahrensdokumentation (GoBD) entsteht. Nur Backend; Voraussetzung ist F1a-ii (Migration 0002).

## Umfang
- **Migration `0003_entries.sql`** (die Nummer ist reserviert): `entries` und `entry_lines` wie in Konzept Abschnitt 4, `STRICT`.
  - `entries`: `id`, `account_id` REF accounts, `year` REF fiscal_years, `number` ≥ 1, `doc_no` (`<code>-<year>-<number %04d>`; ein CHECK prüft Jahr und Nummer im Suffix), `chain_seq` (UNIQUE(year, chain_seq)), `booked_on` (ISO, Jahr = `year`), `kind` (IN|OUT|TRANSFER_OUT|TRANSFER_IN|TAKINGS; TAKINGS lehnt Go bis F3a ab).
  - weiter: `amount_cents` 1…100.000.000.000, `text` 1–140, `transfer_pair_id?` (Pflicht genau bei TRANSFER_*, UNIQUE(transfer_pair_id, kind)), `reverses_id?` REF entries (UNIQUE wo nicht NULL), `source` (MANUAL|LEDGER|BANK|IMPORT|COUNT), `import_id?` (UUID ohne FK; CHECK `(source='IMPORT') = (import_id IS NOT NULL)`), `ledger_ref?`, `line_key?` (UNIQUE(account_id, line_key) wo nicht NULL; ohne Schreiber bis F7a/F8), `created_by_sub`, `created_at`, `prev_hash`, `hash` (64 hex), `retain_until` (= `retention.RecordRetainUntil(year)`).
  - `entry_lines`: `entry_id` REF entries, `line_no` 1–20, `area` (IDEELL|VV|ZB|WGB), `category_id` REF categories, `cost_center_id?` REF cost_centers, `amount_cents` > 0, PK(entry_id, line_no). Umbuchungen haben keine Positionen.
  - Trigger: `UPDATE` auf beiden Tabellen bricht immer ab. `DELETE` bricht ab, solange `retain_until >= date('now')`. `INSERT` in ein Jahr mit `state='CLOSED'` bricht ab (zweite Linie hinter Go).
- **Store** `internal/store/entries.go`, `chain.go`: Buchen, Storno, Liste, Kette (Signaturen siehe Schnittstelle). Prüfungen in derselben Transaktion (`_txlock=immediate`):
  - Konto existiert (`422 unknown_account`) und ist aktiv (`409 account_inactive`). Das Jahr von `booked_on` ist eröffnet (`422 year_not_open`) und `OPEN` (`409 year_closed`). `booked_on` ≤ heute (Europe/Berlin), sonst `400 invalid`. Text ohne Steuer- und Formatzeichen.
  - IN/OUT: 1–20 Positionen. `amount_cents` ist die Summe der Positionen (Überlaufprüfung). Bereich Pflicht, es gibt keine Vorbelegung auf dem Server (fehlt er: `400 invalid`). `checkCategory(…, kind)` und `checkCostCenter` aus F1a-ii, die Fehler bildet die API auf `422` ab wie dort festgelegt.
  - TRANSFER: Von- und Nach-Konto sind verschieden. Es entstehen zwei Buchungen (TRANSFER_OUT, TRANSFER_IN) mit je eigener Belegnummer und gemeinsamer `transfer_pair_id`.
- **Storno**: Pflichtfelder `booked_on` und `reason` (1–140, wird `text`). Die Gegenbuchung hat die Gegenart (IN↔OUT) und `reverses_id`; die Positionen werden 1:1 kopiert, ohne Prüfung von Richtung und Aktiv-Stand. Bei einer Umbuchung wird das Paar gemeinsam storniert (neues Paar), auch wenn nur eine Hälfte angegeben ist.
  - Fehler: das Original ist selbst ein Storno → `409 is_reversal`; schon storniert → `409 already_reversed`; Jahr des Originals `CLOSED` → `409 year_closed`. `booked_on` muss im Jahr des Originals liegen, ≥ Original und ≤ heute, sonst `400 invalid`.
- **Hash-Kette** je Jahr in Reihenfolge von `chain_seq`. `ChainStart(year)` = SHA-256 von `"vereinos finanzen entry chain v1 <year>"`. `hash` = SHA-256(`prev_hash` + `"\n"` + `encoding/json` eines festen Structs `chainRecord`).
  - Felder von `chainRecord` in dieser Reihenfolge: `v`=1, `id`, `year`, `chain_seq`, `account_id`, `number`, `doc_no`, `booked_on`, `kind`, `amount_cents`, `text`, `transfer_pair_id`, `reverses_id`, `source`, `import_id`, `ledger_ref`, `line_key`, `created_at`, `lines[{line_no, area, category_id, cost_center_id, amount_cents}]`.
  - Nicht in der Kette: `created_by_sub`, `retain_until`.
  - `VerifyChain` meldet `complete|broken`, `broken_at` (chain_seq), `head`, `count` und Nummernlücken je Konto (Muster spenden `ChainResult`).
- **API** (JSON, Fehlerform, 64 KiB, Origin, `415`, unbekannte Felder `400` wie in F1a):
  - `POST /api/entries` (`finanzen.buchen`): `{kind: IN|OUT|TRANSFER, account_id, to_account_id?, booked_on, text, amount_cents? (nur TRANSFER), lines?}`. Antwort `201 {"entries":[…]}`.
  - `POST /api/entries/{id}/reverse` (`finanzen.buchen`): `{booked_on, reason}`. Antwort `201 {"entries":[…]}`.
  - `GET /api/entries?account_id=&year=&after=<number>&limit≤500` (`finanzen.lesen`): Buchungen mit Positionen und `reversed_by_id`, sortiert nach `number`. `account_id` und `year` sind Pflicht.
  - `GET /api/entries/{id}` (`finanzen.lesen`) und `GET /api/years/{year}/chain` (`finanzen.lesen`).
- **Prüfprotokoll**: `ENTRY_BOOKED` (Detail `MANUAL`/`IMPORT`) je Buchung und `ENTRY_REVERSED` (Detail `REVERSED`) je Gegenbuchung, Objekt ist die Buchungs-ID.
- **Pflicht-Endpunkte**:
  - `/vos/export` nennt die eigenen Buchungen (`id`, `doc_no`).
  - `/vos/erase` lässt Buchungen unverändert und meldet `entries` als `retained` (lit. c, wie `audit_log`).
  - `/vos/records` hat die Datenart Buchungen mit Positionen (§ 63 Abs. 3, § 147 AO, 10 Jahre).
- **Doku**:
  - `docs/finanzen-verfahren.md` (Grundfassung, Deutsch) mit den Abschnitten Zweck und Geltung, System und Rollen, Buchen und Belegnummern, Bereiche, Unveränderbarkeit (Trigger, Storno, Kette, ehrliche Grenze: Schreibzugriff auf die Datei, Gegenmittel Anker und Backups), Zeitgerechtigkeit (Regeln, Durchsetzung ab F1b-ii), Aufbewahrung, Belege/Kontoauszüge/E-Rechnungen, Datensicherung und Änderungsverzeichnis. Fachliche Annahmen werden als solche gekennzeichnet.
  - README (API Stand F1b-i) und `docs/datenschutz/finanzen.md` mit den Prüfpunkten unten.
- **Manifest**: `version` 2026.11.3, sonst unverändert.

## Nicht im Umfang
Entwürfe, `late`/Nachbuchung, `cash_negative`, Restore-Sperre und Nummern-Untergrenzen, Fristlauf (DELETE), Monatsanker (alles F1b-ii). CSV-Import (F1c). Tageslosung/TAKINGS (F3a). Vier-Augen und frische Bestätigung beim Storno (F4d/F2a). Jahresabschluss (F4a). Suche im Buchungstext. Oberfläche (F2a).

## Akzeptanzkriterien
1. Eine F1a-ii-Datenbank wird auf 0003 migriert. Danach gilt (`store_test`): `UPDATE` auf `entries`/`entry_lines` bricht ab. `DELETE` bricht vor `retain_until` ab, danach nicht. `INSERT` in ein `CLOSED`-Jahr bricht ab. Die CHECKs zu `source`/`import_id` und `transfer_pair_id` greifen.
2. `POST /api/entries` IN mit zwei Positionen ergibt `201`, `doc_no` `K1-2026-0001`, Betrag = Summe und `retain_until` 2036-12-31. Ein Tabellentest deckt jede Regel aus „Umfang“ ab: Positionen 0/21, Bereich fehlt/ungültig, Betrag 0/zu groß, Text, Datum in der Zukunft, `unknown_account`, `account_inactive`, die fünf Kategorie-/Kostenstellen-Fehler, TAKINGS → `400`.
3. Datum in einem nicht eröffneten Jahr → `422 year_not_open`. In einem `CLOSED`-Jahr (per SQL gesetzt) → `409 year_closed`. Das gilt für Einnahme, Umbuchung und Storno.
4. Eine Umbuchung erzeugt zwei Buchungen mit eigener Nummer auf beiden Konten, gleicher `transfer_pair_id` und ohne Positionen. Gleiches Konto → `400`.
5. Belegnummern sind je Konto und Jahr lückenlos ab 1, auch für Storno und Umbuchung. 20 parallele Buchungen auf ein Konto ergeben genau 1–20 (Race-Test mit `-race`).
6. Storno: Gegenart, kopierte Positionen (auch mit inzwischen deaktivierter Kategorie) und `reversed_by_id` am Original. `is_reversal`, `already_reversed`, `year_closed` und die Datumsregeln werden getestet. Das Storno einer Umbuchungshälfte storniert das Paar.
7. `VerifyChain`: Nach Buchungen auf mehreren Konten ist die Kette `complete` und `head` entspricht dem letzten `hash`. Nach Änderung per SQL bei entferntem Trigger (Betrag, Bereich einer Position, gelöschte Zeile) ergibt sich `broken` mit korrektem `broken_at`; eine Nummernlücke wird gemeldet. `GET /api/years/{year}/chain` liefert das Ergebnis. Ein fester Testvektor fixiert `ChainStart(2026)` und den Hash einer Beispielbuchung.
8. `BookEntries` mit 5 Einträgen, von denen der dritte fehlerhaft ist, schreibt nichts. Der Fehler ist `*EntryError{Index: 2}`, und die nächste Nummer bleibt 1. Mit `Source{Kind: IMPORT, ImportID}` tragen alle Buchungen `source=IMPORT` und dieselbe `import_id`.
9. Rechte: POST ohne `finanzen.buchen` → `403`, GET mit `finanzen.lesen` → `200`. Die Liste filtert nach Konto und Jahr und blättert mit `after`/`limit`.
10. Das Prüfprotokoll schreibt genau eine Zeile je Buchung bzw. Gegenbuchung, ohne Text, Betrag und Belegnummer. Ein Log-Test zeigt, dass keine Texte, Beträge und Belegnummern in den Logs stehen.
11. `/vos/export`, `/vos/erase` (`retained` enthält `entries`, Buchungen unverändert) und `/vos/records` wie unter „Umfang“.
12. `docs/finanzen-verfahren.md` hat alle genannten Abschnitte. README, Datenschutz-Doku mit den Prüfpunkten R2/R4/R14 und Manifest 2026.11.3 sind ergänzt. `vos module validate` und `./scripts/check` sind grün.

## Sicherheit & Datenschutz
Schreiben nur mit `finanzen.buchen`, Lesen mit `finanzen.lesen`. Buchungstexte können Namen enthalten (lit. c, Frist wie die Buchung). Die README und die Verfahrensdoku empfehlen, Namen nur aufzunehmen, wenn sie nötig sind. `created_by_sub` ist pseudonym und bleibt als Teil der Aufzeichnung (`retained`). Es steht nicht in der Kette, damit eine spätere Entscheidung zur Löschung die Kette nicht bricht. Logs enthalten nur Methode, Route, Status und Anzahlen. Modulgrenze: keine neuen Kern-Aufrufe.

## Prüfpunkte R2/R4/R14 (Mensch hakt vor dem Merge ab; fachliche Annahmen, nicht geprüft)
- [ ] R2-a Buchungen und Positionen werden bis 31.12. des Geschäftsjahres + 10 Jahre aufbewahrt (E4: Kassenbuch = Aufzeichnung, § 147 Abs. 3 AO). Die 8 Jahre für Buchungsbelege (BEG IV) betreffen nur Papierbelege beim Verein, weil VereinOS keine Belegdateien speichert (E12).
- [ ] R2-b Vor `retain_until` ist kein Löschen möglich (Trigger). Gelöscht wird erst im Fristlauf F1b-ii.
- [ ] R4-a Unveränderbarkeit: Es gibt kein Ändern und kein Löschen, Korrektur nur als Storno mit eigener Nummer und Grund. Das Original bleibt sichtbar.
- [ ] R4-b Belegnummern sind lückenlos je Konto und Jahr (`K1-2026-0001`), Nummern werden nie wiederverwendet, und der Papierbeleg trägt dieselbe Nummer.
- [ ] R4-c Die Hash-Kette je Jahr umfasst alle Buchungen samt Positionen. Die Verfahrensdoku nennt ehrlich die Grenze bei Schreibzugriff auf die Datei; der Anker außerhalb kommt mit F1b-ii.
- [ ] R4-d Keine Buchung in ein abgeschlossenes Jahr (`409 year_closed`) und keine Buchung mit einem Datum in der Zukunft.
- [ ] R4-e Die Verfahrensdoku beschreibt die Zeitgerechtigkeit (bar täglich, unbar binnen 10 Tagen, spätestens bis Ende des Folgemonats). Die Durchsetzung kommt mit F1b-ii.
- [ ] R4-f Gliederung und Inhalt von `docs/finanzen-verfahren.md` genügen als Grundfassung (GoBD Rz. 151 ff.).
- [ ] R14-a Die Verfahrensdoku sagt: Der Kontoauszug ist Buchungsbeleg und bleibt beim Verein. Elektronisch empfangene Rechnungen werden im Ursprungsformat außerhalb von VereinOS revisionssicher abgelegt; der Buchungstext bzw. die Belegnummer verweist darauf.

## Schnittstelle für F1b-ii/F1c (fest, Paket `store`)
```go
type NewLine struct { Area, CategoryID string; CostCenterID *string; AmountCents int64 }
type NewEntry struct { Kind string /* IN|OUT|TRANSFER */; AccountID string; ToAccountID *string
    BookedOn, Text string; AmountCents int64 /* TRANSFER only */; Lines []NewLine }
type Source struct { Kind string /* MANUAL|IMPORT */; ImportID string /* UUID, IMPORT only */ }
type EntryError struct { Index int; Err error } // Unwrap; Index into in
// All or nothing in one immediate transaction; at most 5000 entries; returns entries in order (TRANSFER gives two).
func (s *Store) BookEntries(ctx context.Context, in []NewEntry, src Source, sub string) ([]Entry, error)
func (s *Store) ReverseEntry(ctx context.Context, id, bookedOn, reason, sub string) ([]Entry, error)
func nextNumber(ctx context.Context, q querier, accountID string, year int) (int, error) // MAX+1; F1b-ii adds floors
func checkBooking(ctx context.Context, q querier, e NewEntry, today time.Time) error   // F1b-ii adds late, cash_negative, restore
func ChainStart(year int) string
func chainTail(ctx context.Context, q querier, year int) (seq int, hash string, err error)
func (s *Store) VerifyChain(ctx context.Context, year int) (ChainResult, error)
var ErrUnknownAccount, ErrAccountInactive, ErrYearNotOpen, ErrYearClosed, ErrIsReversal, ErrAlreadyReversed error
```

## Vorbild
`modules/spenden` S2a: Nummer per `MAX+1` in der Immediate-Transaktion, `ChainStart` als fester Text je Jahr, `VerifyChain` mit `Gaps`, Trigger `*_immutable`/`*_retained`. Übernommen werden alle vier Muster, die Kette läuft aber über Daten statt HTML.

## Später
Restore-Sperre mit `number_floors` und Monatsanker (F1b-ii). Frische Bestätigung bzw. Vier-Augen beim Storno (F2a/F4d). `chain_head` in `fiscal_years` beim Abschluss (F4a). Suche im Buchungstext für die Auskunft.
