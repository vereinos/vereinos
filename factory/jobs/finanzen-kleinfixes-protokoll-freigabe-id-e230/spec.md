# Finanzen: Prüfprotokoll Anfangsbestand absichern, Freigabe-Kennung im Eingangskorb nur mit Freigabe-Recht
## Ziel
Ein ungeprüfter Hinweis meint, dass beim ersten Anfangsbestand `OPENING_SET/UPDATED` statt `CREATED` im Prüfprotokoll steht. Der Hinweis stimmt nicht. Ein Test auf Store-Ebene soll das dauerhaft absichern. Außerdem bekommen reine Leser im Eingangskorb heute die Kennung einer offenen Storno-Freigabe, die sie weder sehen noch entscheiden dürfen. Danach sehen sie nur noch, dass eine Freigabe wartet.

## Umfang
**Punkt 1, Befund:** In `setOpening` (`modules/finanzen/internal/store/accounts.go`) schreibt nur der Scan aus `opening_balances` in das äußere `err`. Der `switch` belegt `err` nicht neu, und der Zweig `err != nil && !ErrNoRows` beendet die Funktion. Die Prüfung `errors.Is(err, sql.ErrNoRows)` sieht also das Ergebnis des Scans. Die späteren Aufrufe (`booked`, `refuseFourEyes`, `audit`) deklarieren mit `if err := …` ein eigenes `err`, und `err = tx.ExecContext` kommt erst nach der Wahl von `detail`. Es gibt **keinen Fehler**, der Code bleibt unverändert. `api/accounts_test.go` prüft schon einmal `CREATED` und einmal `UPDATED`.
- Neuer tabellengetriebener Test in `store/accounts_test.go` (oder der passenden vorhandenen Testdatei). Fälle: erster Bestand → `CREATED`; Änderung → `UPDATED`; gleicher Betrag → kein neuer Eintrag. Dazu der ungeschützte Weg `gated=false` (bestätigte `ACCOUNT_CHANGE`): Ein erster Bestand ergibt auch dort `CREATED`.

**Punkt 2, Befund:** `GET /api/inbox/{n}` (Recht `finanzen.lesen`) liefert `proposal.reverse.approval_id` aus `store.reverseTarget` an jeden Leser. Die Oberfläche braucht die Kennung nicht. `lib/inbox.ts` (`guidedOf`) liest daraus nur `step1 = 'waiting'`, und `components/inbox-steps.tsx` verlinkt auf die Liste `/approvals`, nicht auf die einzelne Freigabe. `approvalId` aus `guidedOf` wird nirgends gelesen. Bei `409 reverse_first` steht `approval_id` ebenfalls im Body. Alle Routen dorthin verlangen aber `finanzen.buchen`, und das ist eine Gruppe von `mayDecide(REVERSE)`. Dort bleibt alles, wie es ist.
- `store.ProposalReverse` bekommt `ApprovalPending bool` (`json:"approval_pending"`). Der Wert ist `true`, wenn eine offene, nicht abgelaufene `REVERSE`-Freigabe existiert.
- `api.getInboxProposal` setzt `reverse.approval_id` auf `null`, wenn `!mayDecide(store.ActionReverse, sess)`. Ein Freigabe-Recht für ein Storno heißt nach der vorhandenen Tabelle: `finanzen.buchen` oder `finanzen.bestaetigen`. `approval_pending` bleibt immer gesetzt. Es kommen keine neuen Rechte dazu.
- Oberfläche: `types.ts` bekommt `approval_pending: boolean`. `guidedOf` leitet `waiting` aus `approval_pending` ab. Das unbenutzte Feld `approvalId` fällt weg. Testdaten und `test/inbox-fake.ts` werden angepasst.
- Doku: Die README-Zeile zu `GET /api/inbox/{n}` nennt `approval_pending` und die Regel für `approval_id`. `docs/finanzen-verfahren.md` (Eingangskorb, „Neue Revision oder Storno nach dem Buchen“) bekommt einen Satz dazu.
- Version `modules/finanzen/module.json` → 2026.11.70 (vorläufig). Keine Migration.

## Nicht im Umfang
Kein Umbau von `setOpening`. Keine Änderung am Body von `409 reverse_first`, an `/api/approvals` oder an der Benachrichtigung.

## Akzeptanzkriterien
1. Der neue Store-Test belegt: erster Anfangsbestand → genau ein `OPENING_SET/CREATED`, eine Änderung → `UPDATED`, gleicher Betrag → kein Eintrag. Das gilt auch über `gated=false`. Der Test läuft ohne Codeänderung an `accounts.go` grün.
2. API-Test: Bei offener Storno-Freigabe bekommt ein Konto nur mit `finanzen.lesen` bei `GET /api/inbox/{n}` die Werte `approval_id: null` und `approval_pending: true`. Konten mit `finanzen.buchen` oder `finanzen.bestaetigen` bekommen die Kennung und `approval_pending: true`.
3. Ohne offene Freigabe, mit abgelaufener Freigabe und nach gebuchtem Storno ist `approval_pending` für alle `false`.
4. vitest: Ein reiner Leser mit `approval_pending: true` und `approval_id: null` sieht Schritt 1 als „wartet“, mit dem Link auf `/approvals`. `pnpm typecheck` und `./scripts/check` sind grün.
5. README und `docs/finanzen-verfahren.md` beschreiben `approval_pending` und die Rechte-Regel für `approval_id` so, wie der Code sie umsetzt. Die Version ist 2026.11.70.

## Sicherheit & Datenschutz
Die Kennung einer Freigabe geht nur an Konten, die sie nach `mayDecide` entscheiden dürften. Das passt zur Sichtbarkeit in `/api/approvals` (`approvalVisible`). Wer ein Storno beantragt, hat immer `finanzen.buchen` und bekommt die Kennung deshalb weiter. `approval_pending` enthält keine personenbezogenen Daten. Die Modulgrenzen bleiben, es gibt keine neue Datenart.

## Bedienung
Es gibt keine neuen Texte. Die vorhandenen Texte `inbox.steps.waiting` und `inbox.steps.toApprovals` bleiben gleich.
