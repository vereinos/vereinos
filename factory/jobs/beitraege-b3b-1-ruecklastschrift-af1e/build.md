## Runde 1
Status: FERTIG
Commits: c46f5fc7 beitraege: returns, bank fee and recollection (B3b-1)
Geändert:
- `modules/beitraege/internal/store/migrations/0008_returns.sql` – Teil-Unique-Index `payments_return_once`; Trigger `payments_return_reason` (RETURN nur mit Einzugsposten und bekanntem Code; zusätzlich: kein Grundcode an anderen Zahlungen).
- `internal/store/returns.go` (neu) – `ReturnItem` (eine Transaktion, `_txlock=immediate`), `ReturnInput.Validate`, `ReturnDeadline` (13 Monate, am Monatsende gekürzt), Mandat → `INVALID` bei MD01/AC04 (`invalidateMandate`, `MandateRetainUntil` wie Widerruf), Gebührenposten `rf:<item>`, `RETURN_BOOKED` mit Codewort; Wiedereinzug: `returnedKeys`/`selectReturns` (Liste `recollect`, Prüfung der Häkchen), Konstanten `ReturnFeeHint`, `MaxReturnFeeCents`, `KindFee`/`KindReturnFee`, `SkipReturned`/`SkipReturnFee`, Fehler `ErrCollectionNotBooked`, `ErrAlreadyReturned`, `ErrReturnTooLate`, `ErrFeeNotConfirmed`, `ErrRecollectInvalid`.
- `internal/store/collections.go` – `selectCharges` bekommt `recollect`, überspringt `return_fee` und `returned` (eigene Funktion `selectReturns`, im Schleifen-Switch nur zwei neue `case`); `PreviewCollection`/`CreateCollection` mit variadischem `recollect ...string` (bestehende Aufrufe unverändert), Feld `Recollect` in der Vorschau, `CollectionItem.Returned`, Item-Abfrage in `collectionItems` ausgelagert.
- `internal/store/charges.go`, `history.go`, `subjects.go` – `kind` an Charge/OpenItem/HistoryCharge/ChargeExport (`insertCharge` und `scanCharge` setzen es), `return_reason` an Payment/HistoryPayment/PaymentExport (Export nur für das Mitglied, nicht im Konto-Export).
- `internal/store/validate.go` – Beitragssatz mit `rf:`-Beitragsart wird abgelehnt (Gebührenposten nie Beitragsart).
- `internal/store/audit.go` – Aktion `RETURN_BOOKED`.
- `internal/api/collections.go`, `server.go` – Route `POST /api/collection-items/{id}/return` (`beitraege.einziehen`, Log nur „collection item returned“), `recollect`-Query der Vorschau, `recollect_item_ids` beim Anlegen, Fehlercodes `fee_not_confirmed` (400), `collection_not_booked`, `already_returned`, `return_too_late`, `recollect_invalid` (409).
- `internal/api/records.go`, `docs/datenschutz/beitraege.md` – Grundcode und Bankgebühr mit Zweck und Frist, Audit-Aktion, Absatz „Rücklastschrift“, Abschnitt „Prüfpunkt R8“ mit den Texten.
- `README.md` – Ablauf Rücklastschrift, Codes und Folgen, Wiedereinzug, Gebühr; Vorschau-/Anlegefelder.
- `module.json` – Version 2026.11.11 → 2026.11.12.
- Tests: `store/returns_test.go` (neu: Buchung, Goroutinen-Doppelbuchung + Index, Zustände, Datumstabelle inkl. 31.01.+13 Monate, Mandat je Code, Trigger, Wiedereinzug inkl. Verwerfen, Nicht-Angebote je Code/Mandat/Verfall/bezahlt, Gebühr inkl. Rollback, Migration), `api/returns_test.go` (neu: API-Fehlercodes, Vorschau/Anlegen mit Häkchen, Export, Erase, Log-Puffer), Rollen-Tabellentest erweitert; `booking_test.go` (TestBookedInCollection auf neues Verhalten), `mandates_test.go` (Writer-Liste um `invalidateMandate`).
Prüfungen: ./scripts/check – grün („web: übersprungen“, weil im Worktree kein `web/node_modules`; die Änderung berührt `web/` nicht).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Merge mit B3b-2: In `PreviewCollection` ändern sich nur zwei Zeilen (`selectCharges(..., recollect)` und `Recollect: sel.recollect` im Literal) plus die Signatur (variadisch). `CreateCollection` ebenso. Die Logik steckt in `returns.go`.
- „Letzter Einzugsposten“ eines Schlüssels = jüngster Einzugsposten in einem `BOOKED`-Lauf (nach `created_at`). Wird ein Wiedereinzugs-Lauf verworfen/abgelehnt, gilt wieder die Rücklastschrift (`returned`). Ein Schlüssel nach AC04/MD01/AC06/MD06/OTHER bleibt dauerhaft `returned` und wird per Überweisung o. Ä. beglichen – so verlangt es die Spec.
- Mandat `INVALID` nur, wenn es noch aktiv ist; ein schon beendetes (REVOKED/EXPIRED) oder gelöschtes Mandat bleibt unverändert (sonst ginge der Widerrufs-/Verfallsgrund verloren).
- `GET /api/collections/{id}` mit `returned.reason` und `return_reason` in `GET /api/charges/{id}` bzw. der Historie sind mit `beitraege.lesen` lesbar – so steht es in der Spec für das Lauf-Detail; der Konto-Export enthält den Code nicht.
- Vorschau mit unzulässiger `recollect`-ID antwortet ebenfalls `409 recollect_invalid` (Spec nennt das nur fürs Anlegen), doppelte IDs `400 invalid`.
- Gebühren-Schlüssel mit Guthaben fließen wie bisher in das Guthaben des Mandats ein (unverändertes Verhalten von `selectCharges`).
- Prüfpunkt R8 (Texte, Obergrenze, Gebühr bei MD01/MD06) steht für den Maintainer in `docs/datenschutz/beitraege.md`.

## Runde 2
Status: FERTIG
Commits: 411afab0 beitraege: no bank fee for MD01 returns, 404 before validation; dfc2560e Merge branch 'main' into factory/beitraege-b3b-1-ruecklastschrift-af1e
Geändert:
- `internal/store/returns.go` – `ErrFeeNotAllowed` und `noFeeReasons` (MD01): `ReturnInput.Validate` lehnt `fee_cents` bei MD01 ab (Entscheidung maintainer-r8.md); `Validate` läuft in `ReturnItem` erst nach dem Nachschlagen des Postens, damit eine unbekannte ID immer `404` liefert.
- `internal/api/server.go` – `ErrFeeNotAllowed` → `400 fee_not_allowed`; Routen-Kommentar nach dem Merge zusammengeführt.
- `internal/store/returns_test.go`, `internal/api/returns_test.go` – MD01 mit Gebühr wird abgelehnt (nichts gebucht), MD06 mit Gebühr geht durch, unbekannte ID mit ungültigen Eingaben → `404`.
- `README.md` – „im Zweifel nicht“ durch feste Regel ersetzt, `fee_not_allowed`, 404-Reihenfolge, Sichtbarkeit von `return_reason` mit `beitraege.lesen` (Review-Code niedrig 2).
- `docs/datenschutz/beitraege.md` – Prüfpunkt R8 als entschieden vermerkt, offene Fragen entfernt, MD01-Regel im Absatz „Rücklastschrift“.
- Merge main (B3b-2, B5-ii): `CollectionPreview` hat `Recollect` und `PrenoticeWarnings`; Routen beider Seiten; Rollen-Test deckt `/api/collection-items` und `/api/prenotices`; README-Rechteabsatz vereint; `prenotice.go` ruft `selectCharges(ctx, tx, d, nil)`; `module.json` 2026.11.14.
Prüfungen: ./scripts/check – grün (keine übersprungenen Go-Tests; „web: übersprungen“, weil im Worktree kein `web/node_modules`, `web/` unverändert).
Review-Punkte:
- Maintainer R8 (keine Gebühr bei MD01, Doku): behoben.
- Code niedrig 1 (Fensterfunktion `returnedKeys`): laut Review kein Handlungsbedarf, nicht geändert.
- Code niedrig 2 (`return_reason` mit `beitraege.lesen`): im README ausdrücklich genannt (Datenschutz-Doku nannte es schon).
- Code niedrig 3 (Version): beim Merge neu vergeben, 2026.11.14.
- Code niedrig 4 (Validate-Reihenfolge): behoben, unbekannte ID → 404.
Hinweise für Reviewer:
- Die Vorabankündigungs-Liste (B3b-2) wählt wie die Vorschau ohne Häkchen aus: zurückgebuchte Schlüssel (`returned`) erscheinen dort nicht. Ein Wiedereinzug erscheint also nicht auf der Liste; die Warnung `prenotice_warnings` der Vorschau mit `recollect` meldet ihn dann (`missing`, `date` oder `amount`, je nach vorhandener Ankündigung).
- `fee_not_allowed` wird vor Betragsprüfung und Häkchen geprüft (nach Grundcode und Datum).
