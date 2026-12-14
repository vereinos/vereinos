# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Exit 0, "all checks passed", im Worktree, keine vitest-Zeitüberschreitung)

Geprüft: Commit 13f25090 (und Merge ec203861) gegen review-security-1.md und review-code-1.md.

## Prüfung der Schwerpunkte
- **R13-g/R13-h als Literale:** `TestAudit` prüft Feststellungen-Satz, Entlastung JA, Fußzeile, Titel und Eingangssatz jetzt als Literale. Der NO-Fall prüft "Die Prüfung hat keine Beanstandungen ergeben." und "Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands nicht." als Literale und zusätzlich, dass "Feststellungen" fehlt. Die R13-h-Sätze in `TestReportAudited` waren schon Literale. Der Nein-Satz wird nach Entscheidung des Orchestrators nicht erneut beanstandet. Code-1-Befund 2 ist damit behoben.
- **Kassenbericht ohne Vermerk byte-gleich zu main:** Ich habe es nachgemessen. Auf einem frischen Worktree von main (6ee43c38) habe ich `Report(overview(false))` in eine Datei geschrieben und mit `testdata/report_draft.html` des Branches verglichen. Das Golden-File maskiert das CSS (`<style></style>`). Mit dieser Maskierung ist der Unterschied genau der eine Block `<style>…</style>`, alles andere ist byte-gleich (Titel, Kopf, Leerzeilen, Rest). Das CSS selbst ist im Diff `main...HEAD` von `report.go` unverändert. Der Template-Diff bestätigt es: Titel, `<p class="draft">`, "ohne Prüfvermerk" und `</header>` erzeugen ohne Vermerk dieselben Bytes wie vorher. Code-1-Befund 3 ist behoben. Das Golden-File `report_draft.html` ist neu, `report_audited.html` ohne die Leerzeile.
- **Security 1 (Anfangsbestände):** `auditorConflict` fragt `opening_balances` (`set_by_sub`, Quelle MANUAL) und nach `/vos/erase` `audit_log` (`OPENING_SET`, `detail <> CARRIED`, `object_id LIKE '%:' || year`) ohne Zeitfenster ab. Die Platzhalter sind richtig verschoben (`numbered(9, …)`, ?6–?8). Das `object_id`-Format `<Konto>:<Jahr>` hat vor dem Jahr immer ein ":", sodass ein Jahr nicht auf ein längeres Jahr passt. Behoben.
- **Security 2 (Verwerfen):** `DiscardAuditDraft` prüft den Konflikt nach der Zustandsprüfung (`draft_closed`/`audited` behalten Vorrang) und liefert `ErrAuditorIsBookkeeper`. Der API-Test prüft 409 `auditor_is_bookkeeper`. Behoben.
- **`TestAuditorConflictOpening`:** aussagekräftig. Es prüft Verhalten über die öffentliche Funktion: Anfangsbestand im Dezember fürs Folgejahr (true), nach `EraseAccount` mit nachgewiesen leerem `set_by_sub` (true, nur über das Log), CARRIED (false), reine Jahreseröffnung (false), Anfangsbestand eines anderen Jahres (false für 2026, true für 2025). Die Negativfälle sind wichtig, weil sie die Abgrenzung der Regel sichern.
- **Discard-Tests:** `TestDiscardAudit` prüft drei Buchführende (Buchung, Abschluss, Einrichtung) mit `ErrAuditorIsBookkeeper`. Es bleibt der anschließende reguläre Ablauf (Verwerfen, neuer Entwurf) erhalten. `TestAuditDiscard` prüft den HTTP-Code. Ausreichend.
- **Doku:** Verfahrensdoku (Anfangsbestand-Regel, Verwerfen-Sperre, Zeuge bis F3a-ii immer false) und Datenschutzdoku (Entwürfe nach erase ohne Kennung, nicht `retained`) sind ergänzt. Code-1-Befunde 4 und 5 sind damit erledigt, der Zeuge steht im Backlog unter F3a-ii.

## Erwartbare Merge-Konflikte mit F3c-ii (factory/finanzen-f3c-ii-teilkassen-ui-766b)
`git diff main...F3c-ii` und `main...F4b` überschneiden sich in diesen Dateien. Ich habe den Merge nicht ausgeführt, die Liste folgt aus den Dateilisten.
- `modules/finanzen/module.json`: beide ändern die Version (F4b 2026.11.18, F3c-ii 2026.11.17). Beim Merge 2026.11.18 behalten, falls F3c-ii zuerst landet.
- `modules/finanzen/internal/api/server.go`: F4b fügt sechs Audit-Routen hinzu, F3c-ii die Route `GET /api/roles`. Beide Änderungen liegen in der Routentabelle, vermutlich nahe beieinander; beide Zeilen behalten.
- `modules/finanzen/README.md`: Routen-/Funktionsabschnitt, beide ergänzen.
- `docs/finanzen-verfahren.md` und `docs/datenschutz/finanzen.md`: F3c-ii ändert eine Zeile bzw. einen Satz, F4b mehrere Abschnitte (13, Tabelle der Datenarten, Änderungstabelle). Wahrscheinlich nur Text-Konflikt bei der Versionstabelle am Ende.
- Kein inhaltlicher Konflikt: F3c-ii berührt `api/scope.go`, `coredir`, Web-Dateien und Hilfe, F4b nicht.

## Befunde
1. [niedrig] modules/finanzen/internal/store/audits_test.go (`TestAuditorConflictOpening`) – Die Schleife `for _, q := range []string{ … }` läuft über genau ein Element → direkt `ExecContext` ohne Schleife aufrufen.
2. [niedrig] modules/finanzen/internal/store/audits_test.go (`TestAuditorConflictOpening`) – Der CARRIED-Fall ist eine von Hand eingefügte Logzeile mit Objekt `x:2026`, nicht das Ergebnis eines echten Abschlusses. Für die Regel reicht das; ein Test über echten Abschluss des Vorjahres (Abschließender darf das Folgejahr prüfen) wäre aussagekräftiger → optional.

Keine Befunde "hoch" oder "mittel".

Urteil: OK
