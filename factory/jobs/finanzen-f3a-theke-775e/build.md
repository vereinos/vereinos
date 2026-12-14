## Runde 1
Status: FERTIG
Commits: 03b0dba5 finanzen: cash counts, open-till takings and daily report (F3a)
Geändert:
- `modules/finanzen/internal/store/migrations/0006_cash_counts.sql`: Tabelle `cash_counts` (STRICT) mit Index `(account_id, counted_on)`, Trigger `cash_counts_immutable` (nur Leeren von `counted_by_sub`), `cash_counts_retained`, `cash_counts_year_closed`; CHECK `diff_cents = counted_cents - book_cents`.
- `store/counts.go` (neu): `CountPreview`, `SaveCount`, `Counts`, `Count`, `CountReportData`, `CountsBy`; Stückelungen, Buchungstexte („Tageslosung“, „Kassendifferenz Zählung“) als Konstanten an einer Stelle; Fehler `ErrNotCash`, `ErrTakingsNegative`, `ErrCountOrder`, `CountChangedError`; `checkDayCounted`.
- `store/entries.go`: Quelle `COUNT`, Art `TAKINGS` nur aus `SaveCount`, `day_counted` beim Buchen (beide Hälften einer Umbuchung, auch aus Entwurf) und beim Storno; **Fehlerbehebung:** `counterKind(TAKINGS)` war `IN`, ist jetzt `OUT` (sonst hätte das Storno einer Losung die Einnahmen verdoppelt; die Jahresübersicht erwartete schon `OUT`).
- `store/audit.go`: `COUNT_SAVED` mit `TAKINGS`/`DIFFERENCE`/`NO_ENTRY`, `ENTRY_BOOKED` mit Detail `COUNT`.
- `store/accounts.go`, `store/setup.go`: Anfangsbestand auch gesperrt, sobald das Konto im Jahr gezählt ist (sonst ließe sich der Soll einer gespeicherten Zählung nachträglich verschieben).
- `store/purge.go`, `daily/daily.go`: Fristlauf löscht `cash_counts` je Jahr vor den Buchungen, zählt sie im Log.
- `store/subjects.go`: `/vos/export` mit `cash_counts` (`id`, `account_id`, `counted_on`); `EraseAccount` leert `counted_by_sub` nicht.
- `api/counts.go` (neu), `api/server.go`: fünf Routen in `routes()`, Interface `Store` erweitert, Fehlercodes `not_cash`, `takings_negative`, `count_order`, `count_changed` (mit `book_cents`), `day_counted`.
- `api/vos.go`, `api/records.go`: `retained` nennt `cash_counts`; Eintrag `cash_counts` nicht mehr „angekündigt“, ohne Zeuge; Prüfprotokoll-Zweck nennt Zählen.
- `printout/day.go` (neu), `report.css`, `report.go`: Kassenbericht Tag / Zählprotokoll als `html/template` mit derselben eingebetteten CSS; drei neue CSS-Regeln (`.sign`, `.fixed`) – `StyleSource`/`CSP` werden aus der CSS gehasht, die Shell-CSP (`uiCSP`) nimmt `printout.StyleSource` und bleibt damit automatisch richtig (`TestUICSP` grün).
- Tests: `store/counts_test.go`, `api/counts_test.go`, `printout/day_test.go` mit Golden-Dateien `printout/testdata/day_open_till.html`, `day_ledger.html` (ohne CSS, `go test -update` schreibt sie); Versionsprüfungen in `store_test.go`, `entries_test.go`, `setup_test.go` auf 0006/14 Tabellen.
- Doku: `docs/finanzen-verfahren.md` Abschnitt 11 + Änderungsverzeichnis, Rechte-Tabelle; `docs/datenschutz/finanzen.md` Zeile `cash_counts`, `audit_log`, Maßnahmen, Auskunft/Löschung, Abschnitt „Prüfpunkt R3“ (R3-a…g wörtlich aus der Spec, [Annahme]-Punkte markiert); `modules/finanzen/README.md` Abschnitt „Kassenzählung und Tageslosung (F3a)“; `module.json` 2026.11.12 (`provides` unverändert).
Prüfungen: ./scripts/check – grün (inkl. web nach `pnpm install --offline` im Worktree; `# skipped 0`, „all checks passed“)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung von der Spaltenliste:** zusätzliche Spalte `after_seq` (chain_seq der letzten Buchung des Jahres vor der Zählung, im Hash). Ohne sie ließe sich der Bericht einer Zählung nicht reproduzierbar rechnen, weil am gezählten Tag D weiter gebucht werden darf (auch nach der Zählung, auch eine zweite Zählung am selben Tag). Der Bericht nimmt nur Buchungen mit `chain_seq <= after_seq` und prüft die Gleichung des retrograden Schemas gegen `diff_cents`; passt sie nicht (Datei von außen geändert), antwortet er 500 statt falsch zu drucken.
- Stornos zählen in Vorschau und Bericht auf der Seite ihres Originals (wie Jahresübersicht): Storno der Losung mindert „schon gebuchte Tageslosung“, Storno einer Ausgabe erscheint als negative Ausgabe-Zeile mit eigener Belegnummer.
- Strenge Formregeln (in README dokumentiert): `OPEN_TILL` lehnt `reason` ab; ohne Differenz sind `lines` und `reason` `400 invalid`. Kein Geschäftsjahr: Vorschau `404 year_not_found`, Zählen `422 year_not_open` (wie Buchen).
- `day_counted` prüft Zählungen mit `mode = OPEN_TILL` (Kopie in der Zählung), nicht den aktuellen Modus des Kontos – ein späterer Wechsel auf `LEDGER` öffnet gezählte Thekentage nicht wieder.
- Bericht druckt Buchungstexte der Ausgaben (Spec: „einzeln mit Belegnummer und Text“), aber keine `sub` und keine Namen aus dem Modul; Unterschriftszeile leer.
- F3b-Hinweis aus der Spec unverändert gültig: alle fünf Routen unter `/api/accounts/{id}/count…`.
