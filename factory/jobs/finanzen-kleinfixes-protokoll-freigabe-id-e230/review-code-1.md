# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (selbst gelaufen, "all checks passed", Log im Scratchpad `check-e230-r1.log`; kein wackliger Test aufgetreten, keine Wiederholung nötig)

## Prüfung der Akzeptanzkriterien
1. `TestOpeningAuditDetail` (store/accounts_test.go) prüft die genaue Folge der `OPENING_SET`-Details: 5000 → `CREATED`, nochmal 5000 → unverändert, 7000 → `CREATED,UPDATED`, 0 → `…,UPDATED`. Das gilt für `SetOpening` (gated) und für `setOpening(..., false)` mit Vier-Augen an. Dazu `RequestOpening` (kein Eintrag) und `ConfirmApproval` (genau ein `CREATED`). Der Test würde rot, wenn `SetOpening` immer `UPDATED` schriebe, weil er die Folge als Zeichenkette vergleicht und nicht nur zählt. `accounts.go` ist unverändert. Erfüllt.
2. `api/inboxdecide.go` setzt `approval_id` auf `nil`, wenn `!mayDecide(ActionReverse, sess)`. `approval_pending` bleibt gesetzt. `TestInboxReverseApprovalID` deckt lesen, lesen+buchen, lesen+bestaetigen, alle Rechte, teilkasse (403) und lesen+teilkasse ab. Der Body wird wörtlich auf `"approval_id":null` geprüft. Erfüllt.
3. `reverseTarget` setzt `ApprovalPending` nur bei offener und nicht abgelaufener Freigabe. Die Uhr ist über den Store injiziert (`s.now()`). Die Stufen "no approval", "booked" und "expired" (Uhr um `ApprovalDays` + 1 s weiter) sind getestet und für alle Sessions `false`. Erfüllt.
4. `guidedOf` liest `waiting` aus `approval_pending`. Das Feld `approvalId` und sein Typ sind entfernt, in `web/finanzen/src` bleibt kein Rest. Der Fake (`inbox-fake.ts`) gibt die Kennung nur bei `mayDecide(REVERSE)` heraus und rechnet `approval_pending` wie der Server. Der neue vitest-Test für den reinen Leser und der Unit-Fall sind vorhanden, Typecheck und vitest laufen in `check` grün. Erfüllt.
5. README (Kopf und Zeile `GET /api/inbox/{n}`) und `docs/finanzen-verfahren.md` (Abschnitt 17, Änderungsverzeichnis) beschreiben `approval_pending` und die Regel für `approval_id` genauso wie der Code. `module.json` und der README-Kopf stehen auf 2026.11.70. Erfüllt.

Sichtbare Oberfläche: unverändert. Es gibt weder neue Texte noch Komponenten- oder Stiländerungen. Nur die Datenquelle von `waiting` und die Testdaten ändern sich. Die UI- und UX-Reviews entfallen zu Recht.

Stabilität, Ressourcen, Sicherheit: Es gibt keine zusätzliche Abfrage, `approval_pending` kommt aus der vorhandenen Abfrage in `reverseTarget`. Es entsteht kein Panic-Pfad. Die Kennung geht nicht mehr an reine Leser. `409 reverse_first` bleibt laut Spec unverändert und liegt hinter `finanzen.buchen`.

## Konflikte
- Gegen `main`: keine. `merge-tree` ist sauber. `main` hat seit dem Abzweigpunkt nur `factory/backlog.md` geändert.
- `finanzen-f8-ii-d-quelle-trennen-3441` ändert dieselben Dateien: `docs/finanzen-verfahren.md`, `inboxdecide_test.go`, `module.json`, `README.md`, `lib/inbox.ts`, `test/inbox-fake.ts` und `types.ts`. Textkonflikte sind wahrscheinlich bei Version und README-Kopf, im Änderungsverzeichnis, in `types.ts` und `inbox-fake.ts`. Beim Merge von Hand auflösen.
- `finanzen-freigabe-leserecht-knopf-6ce9` überschneidet sich nur in `inboxdecide_test.go` und `module.json` (Version). Das ist leicht aufzulösen.

## Befunde
Keine.

Urteil: OK
