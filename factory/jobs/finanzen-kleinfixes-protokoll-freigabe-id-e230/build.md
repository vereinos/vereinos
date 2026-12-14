## Runde 1
Status: FERTIG
Commits: efbf7fe5 finanzen: approval id in inbox only for deciders, opening audit test
Geändert:
- `modules/finanzen/internal/store/accounts_test.go` (neu): `TestOpeningAuditDetail` sichert das Prüfprotokoll beim Anfangsbestand ab; `accounts.go` ist unverändert.
- `modules/finanzen/internal/store/inboxdecide.go`: `ProposalReverse.ApprovalPending` (`json:"approval_pending"`), gesetzt in `reverseTarget` zusammen mit der Kennung (offene, nicht abgelaufene `REVERSE`-Freigabe).
- `modules/finanzen/internal/api/inboxdecide.go`: `getInboxProposal` setzt `reverse.approval_id` auf `null`, wenn `!mayDecide(store.ActionReverse, sess)`; `mayDecide`/`may_decide.json` unverändert, nur benutzt.
- `modules/finanzen/internal/api/inboxdecide_test.go`: `TestInboxReverseApprovalID`, Tabellentest über Rechtekombinationen und Zustände.
- `web/finanzen/src/types.ts`: `approval_pending: boolean` in `Proposal.reverse`.
- `web/finanzen/src/lib/inbox.ts`: `guidedOf` liest „wartet“ aus `approval_pending`; das unbenutzte Feld `approvalId` ist entfernt.
- `web/finanzen/src/test/inbox-fake.ts`: Der Fake rechnet `approval_pending` und gibt `approval_id` wie der Server nur bei `permissionsOf(rights).mayDecide('REVERSE')` heraus.
- `web/finanzen/src/inbox-link.test.tsx`, `web/finanzen/src/inbox.test.tsx`: Testdaten um `approval_pending` ergänzt, neuer Test für den reinen Leser.
- `modules/finanzen/README.md`: Kopf auf 2026.11.70, Zeile `GET /api/inbox/{n}` mit `approval_pending` und der Regel für `approval_id`.
- `modules/finanzen/module.json`: Version 2026.11.70.
- `docs/finanzen-verfahren.md`: Abschnitt 17 „Neue Revision oder Storno nach dem Buchen“ um einen Satz ergänzt, Zeile 2026.11.70 im Änderungsverzeichnis.

Je AK:
1. Code: keine Änderung an `setOpening`. Test: `store/accounts_test.go` `TestOpeningAuditDetail`. Teilfall `gated` (`SetOpening`, Vier-Augen aus) und Teilfall `ungated` (`setOpening(..., gated=false)` in `inTx`, Vier-Augen an). Ablauf: 5000 → `CREATED`, 5000 → nichts Neues, 7000 → `UPDATED`, 7000 → nichts, 0 → `UPDATED`. Dazu der echte Weg `RequestOpening` + `ConfirmApproval`: Der Antrag schreibt kein `OPENING_SET`, die Bestätigung des ersten Bestands schreibt genau ein `CREATED`. Ohne Codeänderung grün.
2. Code: `api/inboxdecide.go:74`, `store/inboxdecide.go:418`. Test: `api/inboxdecide_test.go` `TestInboxReverseApprovalID`. Bei offener Freigabe bekommen `lesen` und `lesen+teilkasse` die Werte `approval_id: null` (im Body wörtlich geprüft) und `approval_pending: true`. `lesen+buchen`, `lesen+bestaetigen` und alle Rechte bekommen die Kennung der Freigabe und `true`. `teilkasse` allein bekommt wie bisher `403`.
3. Gleicher Test, Stufen „no approval“, „booked“ (nach Bestätigung durch ein zweites Konto) und „expired“ (Uhr `retention.ApprovalDays` + 1 s weiter): `approval_pending` ist für alle `false`, `approval_id` ist für alle `null`.
4. Code: `web/finanzen/src/lib/inbox.ts:362`. Tests: `inbox-link.test.tsx` „a reader sees step 1 waiting from approval_pending without the id of the approval, with the link to the approvals“. Dort hat das Konto nur `lesen`, die Freigabe ist im Fake offen, der Vorschlag hat `approval_id: null` und `approval_pending: true`. Schritt 1 steht auf `waiting`, der Link „Zu den Freigaben“ zeigt auf `/approvals`, und es gibt keinen Knopf „Stornieren“. Dazu kommt der Unit-Fall in „knows the state of step 1“. `pnpm typecheck` läuft in `./scripts/check` mit und ist grün.
5. README (Kopf und Zeile `GET /api/inbox/{n}`) und `docs/finanzen-verfahren.md` (Abschnitt 17 und Änderungsverzeichnis) sagen dasselbe wie der Code: `approval_pending` steht für eine offene, nicht abgelaufene `REVERSE`-Freigabe, `approval_id` geht nur an `finanzen.buchen` oder `finanzen.bestaetigen`, alle anderen bekommen `null`. Version 2026.11.70 in `module.json` und im README-Kopf.

Prüfungen auf dem committeten Stand efbf7fe5:
- `./scripts/check`: grün („✓ all checks passed“, `# skipped 0`). Vitest finanzen: 44 Dateien und 1380 Tests bestanden. Kein wackliger Test ist aufgetreten, eine Wiederholung war nicht nötig.
- `./scripts/browsercheck --module finanzen`: Exit 0, Summe 100/100 grün, 227 Tests bestanden, Vorjahr grün. Ordner `.cache/browsercheck/20261202T085201Z`.

Review-Punkte: keine (Runde 1).

Hinweise für Reviewer:
- Das Schwärzen geschieht nur in der API (`getInboxProposal`). Die Store-Struktur trägt die Kennung weiter, weil `checkReverseFirst` sie für `409 reverse_first` braucht. Dieser Body bleibt laut Spec unverändert; seine Routen verlangen `finanzen.buchen`.
- `lesen+teilkasse` öffnet die Route über `lesen` (ganzer Zugriff). `mayDecide(REVERSE)` ist für diese Kombination falsch, deshalb bekommt sie `null`. `teilkasse` allein bekommt wie bisher `403`.
- Der parallele Job, der das Bestätigen an `finanzen.lesen` bindet, ändert am Ergebnis hier nichts. Die Route verlangt `lesen` ohnehin. Die Doku nennt deshalb nur „buchen oder bestaetigen“.
- Offen für später: nichts.
