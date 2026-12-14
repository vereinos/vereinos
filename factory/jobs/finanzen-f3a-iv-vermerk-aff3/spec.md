# Finanzen F3a-iv: Vermerk „Rückbuchung einer geschlossenen Kasse“ aus fester Quelle

## Ziel
Kassenprüfer sehen auf der Prüfseite unter „Nachbuchungen“, welche Nachbuchung die Rückbuchung einer geschlossenen Kasse ist (`closing`). Heute wird dieser Vermerk bei jedem Aufruf neu ermittelt: Die Kasse muss gerade inaktiv sein und der Buchungstext muss zum aktuellen Kassennamen passen. Benennt jemand die Kasse um oder aktiviert sie wieder, ändert sich deshalb `facts_sha256` auch abgeschlossener Jahre, und ein offener Prüfentwurf scheitert mit `facts_changed`. Außerdem lässt sich der Vermerk von Hand nachbauen. Danach stammt der Vermerk aus einer unveränderlichen Markierung, die nur `CloseCashBox` schreibt.

## Umfang
- **Migration `modules/finanzen/internal/store/migrations/0013_cash_box_closings.sql`** (neue Datei; die Migrationen 0001–0012 bleiben unverändert). Sie legt die Tabelle `cash_box_closings` (STRICT) an, nach dem Muster von `carry_corrections` (F4a-iii):
  - `entry_id TEXT PRIMARY KEY REFERENCES entries(id)`: die TRANSFER_OUT-Hälfte der Rückbuchung aus der Kasse,
  - `account_id TEXT NOT NULL REFERENCES accounts(id)`, `closed_on` (Zähltag = `booked_on`), `created_at`, `retain_until` (Prüfung `date(x) IS x`).
  - Es gibt **kein `created_by_sub`**. Wer gebucht hat, steht schon in `entries.created_by_sub` und im Prüfprotokoll (Datensparsamkeit). Die Tabelle enthält damit keine personenbezogenen Daten.
  - Trigger `cash_box_closings_insert`: Die Buchung muss existieren und all das erfüllen: `account_id` stimmt, `kind = 'TRANSFER_OUT'`, `source = 'MANUAL'`, `transfer_pair_id IS NOT NULL`, `reverses_id IS NULL`, `booked_on = closed_on`, `retain_until` ist dasselbe wie bei der Buchung, und das Konto hat `kind = 'CASH'`.
  - Trigger `cash_box_closings_immutable`: jedes UPDATE wird abgewiesen.
  - Trigger `cash_box_closings_retained`: ein DELETE vor `retain_until` wird abgewiesen.
- **Altfälle (in derselben Migration):** Die Migration markiert einmalig nach der alten Regel. Markiert wird jede TRANSFER_OUT-Buchung mit Quelle MANUAL aus einer Barkasse, die beim Migrieren inaktiv ist und deren Text `'Kassenbestand bei Schließung ' || name` lautet. Begründung: finanzen ist unveröffentlicht, Altfälle gibt es nur in Entwicklungs- und Testdaten. Das Nachtragen hält aber `facts_sha256` über die Migration hinweg exakt gleich, offene Prüfentwürfe bleiben also gültig. Ließe man die Altfälle ohne Vermerk, würde die Migration selbst Entwürfe ungültig machen. Fehlmarkierungen gefälschter Altfälle sind möglich, aber nur in diesen Testdaten.
- **`store/festkasse.go` `CloseCashBox`:** Wird gebucht (`BookCents > 0`), wird in derselben Transaktion eine Zeile für die TRANSFER_OUT-Hälfte der Kasse eingefügt. Bei Bestand 0 gibt es keine Buchung und deshalb auch keine Zeile.
- **`store/audits.go` (~Z. 512):** `closing` ist genau dann wahr, wenn eine Zeile in `cash_box_closings` auf eine Buchung desselben `transfer_pair_id` zeigt. Beide Hälften tragen den Vermerk wie bisher. `accounts.active`, `accounts.name` und `CloseReturnText` fallen aus der Abfrage. Den Kommentar an `AuditLate` passt der Job an. JSON-Feld und `omitempty` bleiben, deshalb gibt es keine Änderung an Oberfläche und Druckansicht.
- **`store/purge.go`:** Die Zeilen werden vor ihren Buchungen gelöscht, mit derselben Bedingung wie `carry_corrections` (eigene `retain_until` und Buchung fällig). `PurgeResult` und das Log in `daily.go` bekommen dafür die Zahl `cash_box_closings`.
- **`store_test.go` TestSchema:** Tabelle und die drei Trigger kommen in die Liste. **`module.json`:** Version 2026.11.29 → 2026.11.30.
- **Doku:** Ein Satz in `docs/finanzen-verfahren.md` (Abschnitt Kasse schließen) sagt, woher der Vermerk stammt.

## Nicht im Umfang
- **Markierung in `entries`** (Spalte oder eigene `source`): Sie wäre Teil des Buchungs-Hashs, also nur für neue Buchungen möglich. Bestehende Buchungen sind per Trigger unveränderlich. Außerdem bräuchte es eine Änderung an Kette und Prüfer.
- **`audit_log` als Quelle** (`ACCOUNT_CHANGED/DEACTIVATED`): Dieser Eintrag nennt nur das Konto, nicht die Buchung. Er wird 10 Jahre nach `at` gelöscht, die Buchung aber erst mit ihrem `retain_until` (Jahresende + 10). Der Vermerk würde also vor der Buchung verschwinden, und `facts_sha256` würde sich durch den Fristlauf ändern. Dazu kommt, dass `audit_log` Personenbezug (`sub`) hat.
- **Kennzeichnung im Kassenbuch:** Heute gibt es dort keine, nur den Buchungstext. Ein Feld `Entry.cash_box_closing` mit Chip wie „Übertragskorrektur“ wäre eine Oberflächenänderung, siehe „Später“.
- **Storno einer Rückbuchung:** Heute ist es erlaubt, `ReverseEntry` hat keine Sperre. Das Storno bucht den Bestand in die inaktive Kasse zurück. Der Vermerk bleibt an der ursprünglichen Buchung, denn sie *war* die Rückbuchung. Das Storno selbst erscheint ohne Vermerk unter „Stornos“. Dieses Verhalten ändert der Job nicht.
- Keine neuen oder geänderten Routen. Die Rechte bleiben fail-closed wie bisher.

## Akzeptanzkriterien
1. **Umbenennen und Reaktivieren:** Eine Kasse wird später als am Zähltag geschlossen, die Buchung ist also `late`, und beide Hälften haben `closing: true`. Danach ändern Umbenennen und Reaktivieren (`PATCH /api/accounts/{id}`) `facts_sha256` des Jahres nicht. Das gilt auch, nachdem das Jahr abgeschlossen wurde. Ein vorher angelegter Prüfentwurf lässt sich danach ohne `facts_changed` unterschreiben (Store-Test, ein Fall für ein offenes und einer für ein abgeschlossenes Jahr).
2. **Nachbau von Hand:** Eine von Hand gebuchte, verspätete Umbuchung aus einer Barkasse mit dem Text `Kassenbestand bei Schließung <Name>` bekommt keinen Vermerk, auch wenn die Kasse danach deaktiviert wird. In `cash_box_closings` entsteht keine Zeile.
3. **Trigger:** Die Tabelle weist alles Unpassende ab (Test je Fall). Beim Einfügen sind das eine fremde Buchung, die IN-Hälfte, eine Stornobuchung, ein anderer Tag, ein anderes `retain_until` und ein Konto, das keine Barkasse ist. Abgewiesen werden auch jedes UPDATE und ein DELETE vor `retain_until`. TestSchema kennt die Tabelle und die Trigger, ein zweiter Start ändert nichts. Bei einer Schließung mit Bestand 0 entsteht keine Zeile.
4. **Migration mit Altfällen:** Eine Datenbank mit Schema 0012 enthält eine Schließung mit Nachbuchung (Kasse inaktiv) und ein Jahr ohne Schließung. Darauf läuft 0013 fehlerfrei und trägt die Schließung nach. `facts_sha256` beider Jahre ist vor und nach der Migration gleich (Test über die Migrationsfunktion mit vorbereitetem Stand).
5. **Fristlauf und Betroffenenrechte:** Der Fristlauf löscht die Zeile zusammen mit ihrer Buchung nach `retain_until`, aber nicht vorher. `/vos/export` und `/vos/erase` eines `sub`, der eine Kasse geschlossen hat, laufen fehlerfrei. Die Tabelle erscheint weder im Export noch unter `retained`, weil sie keine Personendaten enthält. Der Test für `/vos/records` und `docs/datenschutz/finanzen.md` bleibt grün und unverändert.
6. `./scripts/check` ist grün. Die vorhandenen Tests zu `closing` (`TestCloseCashBoxLater`, `TestAuditLateNotClosing`, `festkasse.test.tsx`) und die Routen- und Rechte-Tests laufen unverändert durch.

## Sicherheit & Datenschutz
- Die Tabelle enthält keine personenbezogenen Daten: nur Konto, Buchung und Tage. Sie gehört deshalb in keinen Eintrag von `/vos/records`, Export und Löschung bleiben unverändert. Ihre Frist ist die der zugehörigen Buchung (10 Jahre, gerechnet ab dem Ende des Geschäftsjahres) und wird per Trigger erzwungen.
- Die Unveränderlichkeit steckt in den Triggern und hängt nicht vom Go-Code ab. Hash-Kette und Buchungen bleiben unberührt.
- Modulgrenze: Alles bleibt im Modul finanzen, es gibt keine neue Kern-API.

## Vorbild
Das eigene Muster `carry_corrections` (F4a-iii): eine Begleittabelle mit Insert-, Immutable- und Retained-Trigger, die eine gewöhnliche Kettenbuchung kennzeichnet, ohne ihren Hash zu berühren.

## Später
- Kassenbuch: ein Feld `cash_box_closing` an `Entry` aus derselben Quelle (LEFT JOIN wie bei `carry_corrections`) und ein Chip „Rückbuchung bei Schließung“ (de/en).
- Storno einer Rückbuchung: entweder sperren wie die Übertragskorrektur (409 `cash_box_closing` mit Trigger als zweiter Linie) oder die Kasse dabei wieder aktivieren. Zu entscheiden ist, ob eine inaktive Kasse mit Bestand ≠ 0 zulässig sein darf.
- Test „Rückbuchung ins offene Vorjahr, danach Jahresabschluss“ (Kleinkram 2 aus F3a-ii, Code-Review Runde 3).
