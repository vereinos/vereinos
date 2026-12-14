## Runde 1
Status: FERTIG
Commits: b35aab52 finanzen: reopen a closed year with request and second person (F4a-ii)
Geändert:
- `modules/finanzen/internal/store/migrations/0010_year_reopenings.sql` – Tabelle `year_reopenings` mit CHECK zweite Person (`decided_by_sub <> requested_by_sub` bei CONFIRMED), Teil-Unique-Indizes (ein PENDING je Jahr, ein CONFIRMED je closing_id), Insert-/Update-/Delete-Trigger; `fiscal_years_state` ersetzt (CLOSED→OPEN nur ohne Vermerk, year+1 nicht CLOSED, CONFIRMED-Antrag auf dem letzten Abschluss).
- `internal/store/reopening.go` (neu) – RequestReopen, ConfirmReopen, CancelReopen, ExpireReopenings, ReopenYear; Regel „wann wiederöffnen“ an einer Stelle (`reopenBlock`), `reopen_blocked`-Schlüssel; Erase-Teil, `ReopeningsBy`.
- `internal/store/closing.go` – `YearChecklist` mit `reopenings`/`reopen_blocked`; Wiederabschluss überträgt nur geänderte Bestände (`OPENING_SET CARRIED` nur bei Änderung).
- `internal/store/audits.go` – `reopenings.requests` (bestätigte Anträge mit Grund, ohne sub), `omitempty`.
- `internal/store/audit.go` – Aktionen `REOPEN_REQUEST`, `YEAR_REOPENED`, Details `REQUESTED|WITHDRAWN|DECLINED|EXPIRED|OPEN`.
- `internal/store/subjects.go`, `purge.go` – Export (`reopen_requests` mit eigenem Grund, `reopen_decisions` ohne), Erase, Fristlauf.
- `internal/retention` – `ReopenDays = 7`, `ReopenYears = 1`, `ReopenRetainUntil`.
- `internal/api/server.go` – Routenfeld `anyRight` mit `route.allows` (fail-closed), drei Routen (nicht partial), Fehlercodes.
- `internal/api/reopening.go` (neu), `closing.go` (`mine`), `vos.go` (retained `year_reopenings`), `records.go` (neue Datenart, audit_log-Zweck).
- `internal/daily/daily.go` – `ExpireReopenings` im Daily-Lauf.
- `internal/printout/audit.go` + Goldens – Zeile „Wiederöffnungen“.
- `module.json` 2026.11.21; `docs/finanzen-verfahren.md` (Abschnitt 12 „Wiederöffnen“, 13, Änderungsverzeichnis); `docs/datenschutz/finanzen.md` (Datenart, audit_log, Auskunft/Löschung, Logs, Abschnitt „Prüfpunkte R4-s bis R4-w“ mit [Annahme]/[Verein]).
- Tests: `store/reopening_test.go`, `api/reopening_test.go`, `api/server_test.go` (TestRouteAllows: „route without right and without anyRight is closed“ + Durchlauf durch `api()`), `daily_test.go` (TestExpireReopenings), Anpassungen Tabellenzahl/Migrationsversion.
Prüfungen: ./scripts/check – grün (`# skipped 0`)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Abweichung Signatur:** `ReopenYear(ctx, year, reopeningID, sub)` statt ohne `sub`. Ohne entscheidendes Konto kann weder `decided_by_sub` gesetzt noch die zweite Person per CHECK/Trigger gesichert werden (der Trigger verlangt bei CONFIRMED beide subs). F4d reicht das bestätigende Konto der Freigabe durch.
- `ErrExpired`: Ein bei Confirm/Cancel gefundener abgelaufener Antrag wird trotz Fehlerantwort als `EXPIRED` committet (`onPending`), damit AK 4 („der Antrag ist EXPIRED“) gilt. Andere Fehler rollen auch das Verfallen anderer Anträge zurück; der nächste Aufruf/Daily holt das nach.
- `reopenings.requests` ist `omitempty`: So bleibt `facts_sha256` von nie wiedergeöffneten Jahren gleich wie vor F4a-ii, und offene Prüfentwürfe bleiben nach dem Update unterschreibbar. Mit bestätigtem Antrag ändert sich der Hash (getestet).
- Nicht wirksame Anträge löscht der Fristlauf im Jahresdurchlauf und schreibt dabei `RECORDS_PURGED` für ihr Jahr (gleicher Weg wie die übrigen Datensätze).
- Antwortobjekt `Reopening` enthält zusätzlich `year` und `closing_id` (keine Personendaten).
- `restore_unconfirmed` sperrt Antrag und Bestätigung, nicht `cancel`; `reopen_blocked` kennt nur die vier Spec-Schlüssel.
- README nicht geändert (F3c-ii ändert sie parallel); Version steht dort noch auf 2026.11.18 – beim Merge nachziehen.
- R4-w (Übertragskorrektur, F4a-iii) nur als Prüfpunkt dokumentiert, nicht gebaut.

## Merge mit main
Commit: 14bfb3ed Merge branch 'main' into factory/finanzen-f4a-ii-wiederoeffnen-5686
- `docs/datenschutz/finanzen.md`: Zeile `audit_log` von F4a-ii (Aktionen `REOPEN_REQUEST`, `YEAR_REOPENED`), Zeile `role_directory` von F3c-ii (`GET /api/roles`).
- `docs/finanzen-verfahren.md`: Änderungsverzeichnis mit beiden Zeilen (2026.11.19 F3c-ii, dann 2026.11.21 F4a-ii).
- `modules/finanzen/internal/api/server.go`: Rechte-Kommentar vereint (Wiederöffnen + „departments and roles“); Routentabelle enthält `GET /api/roles` und die drei Wiederöffnen-Routen.
- `modules/finanzen/module.json`: Version 2026.11.21.
- `modules/finanzen/README.md`: Stand 2026.11.21 mit F4a-ii, Rechte `abschliessen`/`bestaetigen`, `GET …/closing` mit `reopenings`/`reopen_blocked`, die drei Routen, Teilkassen-Tabelle (neue Routen gesperrt), Prüfprotokoll und Fristen.
Prüfungen: `go vet`/`go test ./modules/finanzen/...` grün vor dem Merge-Commit; `./scripts/check` siehe Runde 2.

## Runde 2
Status: FERTIG
Commits: 14bfb3ed Merge branch 'main' into factory/finanzen-f4a-ii-wiederoeffnen-5686; add3f843 finanzen: order closings by number, not clock (F4a-ii review)
Geändert:
- `store/migrations/0010_year_reopenings.sql` – neue Spalte `year_closings.closing_no` (1, 2, … je Jahr), Rückfüllung nach rowid, Unique-Index `(year, closing_no)`, Insert-Trigger `year_closings_no` (nur max+1), `year_closings_immutable` neu mit `closing_no`; `fiscal_years_state` wählt den letzten Abschluss nach `closing_no DESC`.
- `store/closing.go` – Insert setzt `closing_no` in derselben Transaktion; `yearClosings` sortiert nach `closing_no` (damit auch `lastClosing`, Prüfseite, `auditorConflict`, Bestätigung); `YearChecklist` lässt fällige Anträge vorher verfallen.
- `store/audits.go` – `auditWindow` endet am spätesten `closed_at` aller Abschlüsse (siehe Hinweise).
- `store/reopening.go` – `ReopenYear` gibt bei leerer oder beantragender `sub` früh `ErrSamePerson`; `reopenBlocked` mit `slices.ContainsFunc`.
- Tests: `TestReopenClockBack` (Wiederabschluss mit zurückgestellter Uhr: neuer Abschluss ist der letzte, alter Antrag → `ErrClosingChanged`, direktes SQL CLOSED→OPEN scheitert am Trigger); `TestMigrateToReopenings` prüft die Nummerierung und „other closing“ mit früherem `closed_at`; `TestMigrateToClosing` (closing_test, Trigger-Tabelle) mit Umnummerieren, fehlender/doppelter/übersprungener Nummer; `TestAuditWindow`; `TestReopenNextYearClosed` (`ReopenYear` mit `""`/gleicher sub); `TestReopenExpiry` (Checkliste zeigt fälligen Antrag als EXPIRED, `reopen_blocked` null). Test-Inserts in `audits_test`, `daily_test`, `closing_test` mit `closing_no`.
- `docs/finanzen-verfahren.md` (Abschnitt 12: letzter Abschluss nach Nummer, Verfall auch beim Abruf von `…/closing`; Abschnitt 13: Ende des `changes`-Fensters), `modules/finanzen/README.md` (Verfall vor der Antwort).
Prüfungen: ./scripts/check – grün (`# skipped 0`, „all checks passed“)
Review-Punkte:
- Security 1 (letzter Abschluss nach Wanduhr): behoben über `closing_no` statt rowid – rowid kann sich bei `VACUUM` ändern (Tabelle ohne INTEGER PRIMARY KEY), eine erzwungene Folge nicht. 0008/0009 nicht geändert; die Spalte kommt in 0010.
- Code 1 (`ReopenYear` leere sub): behoben, früh `ErrSamePerson` (auch bei gleicher sub).
- Code 2 (Schleife `reopenBlocked`): behoben.
- Code 3 (fälliger Antrag in `GET …/closing`): behoben, `YearChecklist` ruft `expireDue` in seiner Transaktion (schreibt dann `REOPEN_REQUEST/EXPIRED` wie jeder andere Aufruf).
- Code 4 (Merge): erledigt, siehe „Merge mit main“.
Hinweise für Reviewer:
- F4b-Prüffenster: `audit_log.at` ist selbst Wanduhrzeit, daher bleibt das Fenster zeitbasiert. Sein Ende ist jetzt das späteste `closed_at` aller Abschlüsse statt das des letzten: Bei zurückgestellter Uhr fehlen so keine Zeilen aus der Zeit der Wiederöffnung (konservativ; im Sonderfall können eigene `OPENING_SET CARRIED`-Zeilen des Wiederabschlusses in `changes` erscheinen). Für Jahre mit einem Abschluss oder normaler Uhr ändert sich nichts (`facts_sha256` gleich). Die Prüfung `audited_on ≥ Tag des letzten Abschlusses` nutzt weiter `closed_at` des (nach Nummer) letzten Abschlusses.
- Export (`subjects.go`) sortiert die eigenen Abschlüsse weiter nach `closed_at` – nur Anzeige über Jahre hinweg, keine Sicherung.
- `GET …/closing` schreibt jetzt ggf. (Verfall fälliger Anträge); es lief schon vorher in einer `immediate`-Transaktion.
