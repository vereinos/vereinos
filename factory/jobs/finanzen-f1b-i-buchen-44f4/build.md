## Runde 1
Status: FERTIG
Commits: a2f21874 finanzen: book entries with doc numbers, reversal and hash chain (auf main b96fdd86 mit F1a-ii, per Fast-Forward-Merge von main übernommen)
Geändert:
- `modules/finanzen/internal/store/migrations/0003_entries.sql` – `entries`/`entry_lines` STRICT mit allen CHECKs der Spec (doc_no-Suffix per `printf`, booked_on-Jahr, source/import_id, transfer_pair_id, Hash-Form), UNIQUEs, Trigger `*_immutable` (UPDATE immer), `*_retained` (DELETE vor retain_until), `*_year_closed` (INSERT in CLOSED-Jahr, auch für Positionen).
- `store/entries.go` – Typen und Signaturen exakt wie „Schnittstelle für F1b-ii/F1c“; `checkBooking` (erst Form → 400, dann Konto/Jahr/Kategorie/Kostenstelle), `nextNumber` (MAX+1), `BookEntries` (alles oder nichts, ≤ 5000, `*EntryError{Index}`), `ReverseEntry`, `Entries`, `Entry`.
- `store/chain.go` – `chainRecord` in Spec-Reihenfolge, `ChainStart`, `chainTail`, `entryHash`, `VerifyChain` (state, broken_at = chain_seq, head, count, gaps je Konto).
- `store/audit.go` – `ENTRY_BOOKED`/`ENTRY_REVERSED`, Details `MANUAL`/`IMPORT`/`REVERSED`.
- `store/subjects.go` – Export `entries_booked` (id, doc_no); `EntriesBookedBy` für `retained`.
- `api/entries.go`, `api/server.go`, `api/vos.go`, `api/records.go` – Routen, Fehlercodes, `retained` mit `entries`, Datenart `entries` nicht mehr „angekündigt“.
- Tests: `store/entries_test.go` (AK 1, 5, 7, 8 inkl. Testvektor), `api/entries_test.go` (AK 2–6, 9–11), `store/store_test.go` (Schema).
- Doku: `docs/finanzen-verfahren.md` (Grundfassung, alle geforderten Abschnitte, [Annahme]/[Verein] markiert), README (API Stand F1b-i), `docs/datenschutz/finanzen.md` (Einträge, Abschnitt „Prüfpunkte R2, R4, R14“). `module.json` 2026.11.3.
Prüfungen: ./scripts/check – grün (web übersprungen, pnpm fehlt lokal). Zusätzlich `go test -race` für store und api grün (im Image golang:1 mit CGO, da golang:1-alpine kein -race kann).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Zunächst gegen einen Platzhalter für F1a-ii gebaut; nach dem Merge von F1a-ii auf main habe ich main übernommen, den Platzhalter vollständig entfernt und alle Tests legen Kategorien/Kostenstellen jetzt über die echte Store-API bzw. `POST /api/categories`/`/api/cost-centers` an. Kein Rest davon im Commit.
- Testvektor: `ChainStart(2026)` = `abf37875…0ebf`, Beispielbuchung `07908e55…97f3`; beide unabhängig mit Python (sha256, JSON mit Go-Escaping von `<>&`) nachgerechnet. `encoding/json` escaped `<`, `>`, `&` als `<` usw. – Teil des festen Formats.
- Auslegungen: Storno prüft zuerst `is_reversal`, `already_reversed`, `year_closed` (Jahr des Originals), dann das Jahr von `booked_on` (nicht eröffnet → `422 year_not_open`, damit AK 3 auch für Storno gilt), dann die Datumsregeln (`400`). Storno prüft den Aktiv-Stand des Kontos nicht (deaktiviertes Konto kann storniert werden). Reihenfolge eines Storno-Paars: TRANSFER_OUT zuerst.
- `VerifyChain`: Lücke in `chain_seq` → broken_at = fehlende Stelle; eine Nummernlücke steht in `gaps`, ändert `state` aber nicht selbst (Erklärung über number_floors kommt mit F1b-ii). Das Löschen der letzten Buchung ist ohne Anker nicht erkennbar – in der Verfahrensdoku als ehrliche Grenze genannt.
- `GET /api/entries` antwortet `{"entries", "more"}` (Vorgabe-Limit 100); ein unbekanntes Konto ergibt eine leere Liste.
- README sagte bisher „Ab F1b-i ist der Anfangsbestand gesperrt, sobald das Jahr Buchungen hat“ – das steht nicht in der Spec; ich habe den Satz auf „kommt mit einem späteren Job“ geändert. Bitte als Folge-Punkt im Backlog prüfen.
- Prüfpunkte R2/R4/R14 stehen offen in `docs/datenschutz/finanzen.md` für den Maintainer.
