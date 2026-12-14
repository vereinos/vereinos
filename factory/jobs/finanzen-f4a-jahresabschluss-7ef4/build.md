## Runde 1
Status: FERTIG
Commits: 40d416a5 finanzen: close a fiscal year with checklist and carry
(vorher `git merge main` als Fast-Forward auf 3d5b8ceb: F3b, finanzen 2026.11.13, Migration 0007, K-F1/K-F3)

Geändert:
- `modules/finanzen/internal/store/migrations/0008_year_closing.sql` – `year_closings` (unveränderlich bis auf `closed_by_sub` → NULL, kein DELETE vor `retain_until`), Sperre der Anfangsbestände eines `CLOSED`-Jahres, `fiscal_years_state` (nur `OPEN`→`CLOSED`).
- `store/closing.go` (neu) – Prüfliste (Schlüssel nur hier), Vorschau, `checklist_sha256`, `CloseYear` als reine Wirkung in einer Transaktion, `ClosingsBy`.
- `store/chain.go` – `verifyChain` rechnet Zählungen nach (`countHash`, `COUNT_SAVED`), neue Felder `counts_state`, `counts_broken` (≤ 20), `count_count`, `counts_sha256`; `today` als Parameter (auch in `overview.go`).
- `store/cash.go` – `firstNegativeDay` aus `checkCash` herausgelöst, damit der Konflikt „Barkasse würde negativ“ mit dem übertragenen Betrag rechnet.
- `store/accounts.go` – `SetOpening`: geschlossenes Jahr `ErrYearClosed` (vorher 404), `CARRIED` → `ErrOpeningCarried`; Konstante `OpeningCarried`.
- `store/drafts.go` – `draftDay`/`checkDraftYear`: Entwurf anlegen/ändern mit `payload.booked_on` in geschlossenem Jahr → `ErrYearClosed`.
- `store/audit.go` – `YEAR_CLOSED`, Details `CLOSED`, `CARRIED`.
- `store/purge.go`, `daily/daily.go` – Fristlauf löscht `year_closings` mit dem Jahr, zählt `Closings`.
- `store/subjects.go` – Export `year_closings` (Jahr, Zeitpunkt), Erase lässt `closed_by_sub` stehen.
- `api/closing.go` (neu), `api/server.go` – Routen `GET /api/years/{year}/closing` (`lesen`), `POST /api/years/{year}/close` (`abschliessen`), beide ohne `partial` (Teilkassen 403); Fehlercodes `checklist_failed` (+`keys`), `checklist_changed`, `bank_mismatch` (+`accounts`), `opening_carried`.
- `api/vos.go`, `api/records.go` – `retained` nennt `year_closings`; neuer Eintrag `year_closings` im Verarbeitungsverzeichnis, `audits` nur noch Prüfvermerk (ab F4b).
- Tests: `store/closing_test.go`, `api/closing_test.go` (neu); `counts_test.go` (Schließen ans Ende, weil `CLOSED`→`OPEN` jetzt scheitert), `store_test.go` (16 Tabellen, neue Trigger), `subcash_test.go` (Version über `latestVersion`).
- `module.json` 2026.11.15; `README.md`, `docs/finanzen-verfahren.md` (Abschnitt 12, Abschnitt 5, Änderungsverzeichnis), `docs/datenschutz/finanzen.md` (Zeile `year_closings`, Aktionen, Auskunft/Löschung, Abschnitt „Prüfpunkte R4-j bis R4-r“ mit [Annahme]/[Verein]).

Prüfungen: ./scripts/check – grün (`# skipped 0`; vorher `pnpm install --frozen-lockfile --offline` in web/, nichts in web/ geändert).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Annahme „Entwurf gehört zum Jahr über `payload.booked_on`“ geprüft:** stimmt. Der Entwurfsinhalt ist der Body von `POST /api/entries` (`api/drafts.go` `readDraft` → `entryInput.BookedOn`, JSON `booked_on`). Ein fehlender/ungültiger Tag zählt als „kein Tag“; `no_drafts` greift dann über „gespeichert bis 31.12.“ (Tag von `created_at` in Europe/Berlin).
- Spec nennt einen Trigger `opening_balances_year_closed`; SQLite braucht je Ereignis einen, daher `…_insert`, `…_update`, `…_delete`. Der UPDATE-Trigger erlaubt `set_by_sub` → NULL, sonst würde `/vos/erase` in geschlossenen Jahren scheitern (Test in `TestClosedYearLocked`).
- `checklist_sha256` = SHA-256 über das JSON von `ClosingCheck` (Prüfliste, `bank`, `locks`, `carry`, `next_year_created`, Kettenkopf, Anzahlen, `counts_sha256`); ohne `state`, `closings` und Zeitstempel.
- Antwortform GET: flach (`checks[]` mit `key`, `ok`, `accounts`, `ids`; `bank`, `locks`, `carry`, `next_year_created`, `chain_head`, `entry_count`, `count_count`, `counts_sha256`, `state`, `checklist_sha256`, `closings`). `next_year_created` = true heißt „der Abschluss legt das Folgejahr an“.
- `cash_counted` nimmt die **letzte** Zählung des 31.12. (nach `created_at`); eine Buchung nach der Zählung am selben Tag macht den Punkt rot.
- Konflikt: abweichend (fehlender Wert zählt als abweichend) und (Zählung im Folgejahr oder Barkasse ab 1.1. negativ); zusätzlich Konflikt, wenn der Betrag außerhalb des erlaubten Bereichs läge (nur bei manipulierten Daten möglich).
- Reihenfolge der Ablehnungen in `CloseYear`: 404 → `year_closed` → `restore_unconfirmed` → `checklist_failed` → `checklist_changed` → `bank_mismatch`; ein Bankkonto, das nicht bestätigt werden muss, ist ebenfalls `bank_mismatch`, doppelt `400 invalid`.
- Verhaltensänderung: `PUT …/opening/{year}` auf ein geschlossenes Jahr antwortet jetzt `409 year_closed` statt `404 year_not_found` (AK 7). `web/finanzen` hat `year_closed` schon, `opening_carried` und die neuen Codes übersetzt F4c.
- `COUNT_SAVED` wird nur verlangt, solange die Zeile nach `retention.AuditPurgeBefore(heute)` noch aufbewahrt werden muss (Tag aus `created_at` der Zählung).
- `AckRestore` darf weiter `number_floors` in geschlossenen Jahren schreiben (kein neuer Trigger dafür, nicht in der Spec).

## Runde 2
Status: FERTIG
Commits: e4d48149 finanzen: carry zero balances so no carried opening stays editable

Geändert:
- `store/closing.go` – neues `closedAccounts`: Konten des Abschlusses = `balances(year)` ohne Konten, die nach dem 31.12. (Europe/Berlin) angelegt wurden und im Jahr weder Anfangsbestand noch Buchungen haben. `carries` übernimmt jetzt **jedes** dieser Konten, auch mit 0 (vorher nur ≠ 0 oder mit Anfangsbestand year+1); Konten außerhalb des Abschlusses werden nicht mehr mit 0 überschrieben. Vergleich „abweichend“ wertet einen fehlenden Anfangsbestand als 0 (sonst wäre leere Kasse + fehlender Wert + Zählung im Folgejahr ein Schein-Konflikt). `closingCheck` gibt die Bestände zurück, `CloseYear` rechnet sie nicht mehr zweimal; Abschlussdatensatz `balances` = genau die übernommenen Konten.
- `store/accounts.go` – `opening_locked` in `Accounts` ist auch `true` bei `source = CARRIED`; Kommentare.
- `store/closing_test.go` – `TestCarryZero` (leere Barkasse, Kasse ohne Anfangsbestand, deaktiviertes Konto mit 0, deaktiviertes Konto ohne Daten, Konto nach dem 31.12.: Vorschau, Datensatz, `ErrOpeningCarried`, Assistent, `opening_locked`); `TestCarryPreview` um Konto H (nach dem 31.12. angelegt, bleibt frei); `TestYearChecklist` um 23:30 Berlin (rot) / 23:30 UTC = 1.1. Berlin (grün), zwei Zählungen am 31.12. (letzte stimmt → grün), leere Barkasse ohne Zählung (grün), Entwurf ohne Tag 23:59 Berlin (rot) vs. 00:01 Berlin (nicht gezählt). Basis-Prüfungen gelten jetzt nur für den Fall ohne `mutate`.
- `api/closing_test.go` – `TestCloseLocksZeroBalance`: genau der Fall aus dem Security-Review (leere Barkasse 31.12., Abschluss, `PUT …/opening/2026` → `409 opening_carried`), dazu später angelegtes Konto frei und `GET /api/accounts?year=2026` mit `opening_locked`.
- `docs/finanzen-verfahren.md` (Abschnitt 12, `cash_counted`), `docs/datenschutz/finanzen.md` (R4-l), `modules/finanzen/README.md` (`opening_locked`, `POST …/close`).

Prüfungen: ./scripts/check – grün (`# skipped 0`, Exit 0)

Review-Punkte:
- Security 1 (mittel, R4-l): behoben wie vorgeschlagen (CARRIED auch bei 0 für jedes Konto des Abschlusses), Test im Store und in der API.
- Code 1 (Grenzfälle): behoben, vier Fälle als Tabellenzeilen (Zeitzone in beide Richtungen, Entwurf ohne Tag in beide Richtungen).
- Code 2 (Assistent meldet Konto als fehlend): erledigt durch Security 1 – jedes Konto des Abschlusses hat im Folgejahr eine Zeile; `setupOf` unverändert, getestet in `TestCarryZero`.
- Code 3 (`opening_locked` bei CARRIED): Server-Seite behoben. Der Text der Oberfläche lautet weiter „gebucht, Anfangsbestand bleibt“; ein eigener Text für übernommene Bestände bleibt F4c (bitte im Backlog von F4c festhalten).
- Code 4 (balances doppelt): behoben, `CloseYear` nutzt die Bestände aus `closingCheck`.

Hinweise für Reviewer:
- **Deaktivierte Konten:** `balances(year)` enthält ein deaktiviertes Konto nur mit Anfangsbestand oder Buchungen im Jahr. Es gehört dann zum Abschluss und bekommt CARRIED (auch 0) – sonst bliebe genau die Lücke aus dem Review (reaktivieren, Anfangsbestand von Hand setzen). Folge: ein deaktiviertes Konto mit 0 wird jedes Jahr mit 0 weitergetragen und erscheint in der Jahresübersicht, bis der Fristlauf das Jahr löscht. Eine Zeile je Jahr ist der Preis für die lückenlose Sperre; die Oberfläche kann es in F4c ausblenden. Ein deaktiviertes Konto ohne jede Zeile im Jahr gehört nicht zum Abschluss und bleibt frei (sein Buchbestand ist ohnehin nie gesetzt worden).
- **Abweichung vom Wortlaut der Spec** („je Konto mit Bestand ≠ 0 oder vorhandenem Anfangsbestand“): jetzt alle Konten des Abschlusses; ein Konto, das erst nach dem 31.12. angelegt wurde und im Jahr nichts hat, wird nicht mehr mit 0 überschrieben, auch wenn es im Folgejahr einen Anfangsbestand hat (so vom Security-Review verlangt).
- „Angelegt nach dem 31.12.“ = Tag von `accounts.created_at` in Europe/Berlin > 31.12.
- Mehr `OPENING_SET/CARRIED`-Einträge im Prüfprotokoll (je Konto des Abschlusses einer), weiterhin ohne Beträge.
