## Runde 1
Status: FERTIG
Commits: 0b304dba finanzen: decide proposals of the ledger inbox (F8-ii)
(vorher `git merge main --no-edit`: „Bereits aktuell“, main bei 4d120fce)

Geändert:
- `modules/finanzen/internal/store/migrations/0020_ledger_inbox_decisions.sql` – neu: `conflict_decided_at`/`conflict_decided_by_sub` mit CHECK (nur mit `conflict_at` bzw. mit Entscheidung), `UNIQUE INDEX ledger_inbox_entry (entry_id)`, Index `(source, reverses)`, Index auf `conflict_decided_by_sub`, Datenkorrektur Regel 5, Trigger `ledger_inbox_entry_insert`/`_update` (BOOKED/MATCHED ⇔ `entry_id`) und `ledger_inbox_decided` (Zustand, `entry_id`, `decided_at` fest, `decided_by_sub` nur leeren).
- `store/inboxdecide.go` – neu: `InboxProposal`, `BookInbox`, `MatchInbox`, `IgnoreInbox`, `DecideInboxConflict`, Fehlertypen (`ReverseFirstError`, `LineKeyKnownError`, `DuplicateError`, `ErrInboxDecided` …), Export-/Erase-Helfer.
- `store/inbox.go` – Regel 5 neu in `storeEntry`; Ersetzen leert `decided_by_sub`; `InboxItem` mit `conflict_decided_at`; `conflicts`-Zähler und `conflict=`-Filter zählen nur offene Konflikte; gemeinsame Spaltenliste/Scan.
- `store/entries.go` – `Source` mit `LedgerRef`/`LineKey`, Quelle `LEDGER` nur aus `BookInbox` (`BookEntries` lehnt sie ab).
- `store/audit.go` – `INBOX_DECIDED` und Details `BOOKED`, `MATCHED`, `IGNORED`, `CONFLICT_KEPT`, `CONFLICT_IGNORED`, `LEDGER`.
- `store/subjects.go` – Export `inbox_decisions`, `inbox_conflict_decisions`; Erase leert `decided_by_sub` außer bei BOOKED/MATCHED und `conflict_decided_by_sub` überall.
- `api/inboxdecide.go` – neu: fünf Handler, `decideFail` mit allen Codes.
- `api/server.go` – Store-Interface, eigener Block am Ende der Routentabelle (5 Routen, Teilkasse geschlossen).
- `api/vos.go`, `api/records.go` – `retained` nennt `ledger_inbox_decided_by`; neuer Verzeichniseintrag `ledger_inbox_decided_by`, Text von `ledger_inbox` angepasst.
- Tests: `store/inboxdecide_test.go` (Trigger/CHECK an der Grenze, Migrationstest mit 2026.11.52-Bestand, line_key), `store/inbox_test.go` (Regel 5 als Tabellenfälle aller Reihenfolgen; alter Fall setzt jetzt `entry_id`), `store/store_test.go` (Schema), `api/inboxdecide_test.go` (Routentabelle, Vorschlag tabellengetrieben, Buchen samt Ablehnungen ohne Seiteneffekt, Wettlauf, Restore-Sperre, Doppelbuchung, Verknüpfen, Ignorieren mit Uhr, Konflikt, neue Revision mit/ohne Vier-Augen, Storno der Quelle, Export/Erase, Fehlercodes), `api/entries_test.go` (`TestChainRoute` mit einer Korb-Buchung).
- `module.json` 2026.11.53 (nur Version); `README.md` (Stand, Abschnitt „Entscheidungen im Eingangskorb (F8-ii)“, F8-i-Abschnitt angepasst); `docs/finanzen-verfahren.md` (nur Abschnitt 17 und eine Zeile Änderungsverzeichnis); `docs/datenschutz/finanzen.md` (Zeile `ledger_inbox_decided_by`, `audit_log`-Aktionen, Absatz F8-ii).

Prüfungen:
- `./scripts/check` auf dem committeten Stand (0b304dba) – grün („✓ all checks passed“, Node `# tests 80`, `# pass 80`, `# skipped 0`). `web/node_modules` fehlte, vorher `pnpm install --frozen-lockfile`. Kein fremder Test gescheitert.
- `./scripts/browsercheck --module finanzen` auf demselben Stand – Exit 0, 92/92 grün (23 je Kombination), 191 Tests bestanden, Abläufe und Vorjahr grün, 275 s (`.cache/browsercheck/20261201T081212Z`).

Review-Punkte: – (Runde 1)

Entscheidungen der Spec (festgelegt, zur Nachprüfung):
1. Regel 5 erweitert statt Sonderfall: nicht gebuchte Revisionen eines gebuchten, dann stornierten Eintrags werden ersetzt (`SUPERSEDED/reversed`), auch Revisionen nach einem nicht ersetzten Storno.
2. Neubuchung erst nach gebuchtem Storno (`409 reverse_first`), nie Storno und Neubuchung in einem Schritt.
3. Die Konfliktfassung wird nie gebucht.
4. `booked_on` nur ≥ Tag des Eintrags; `late` gilt wie bei Handbuchungen.
5. Doppelbuchungs-Suche über alle Konten, Bestätigung per `confirm_duplicate`.
6. Feste Ignorier-Gründe statt Freitext.

Eigene Festlegungen (nicht in der Spec, bitte mitprüfen):
- Regel 5 „Revision nach Storno“ greift nur, wenn eine Revision gebucht/verknüpft ist („ohne gebuchte Revision bleibt alles wie in F8-i“); „nicht ersetzt“ = Zustand ≠ `SUPERSEDED`. Ersetzen einer `IGNORED`-Zeile leert deren `decided_by_sub`.
- Jede Zeile mit `reverses` gilt als Storno-Vorschlag (`book` → `use_match`); ohne gebuchte Revision von X kann sie nur ignoriert werden (`match` → `entry_mismatch`).
- `match` eines Storno-Vorschlags prüft weder Betrag noch Art, sondern nur „Storno der Buchung einer gebuchten/verknüpften Revision von X“ – der Storno der Quelle trägt den Betrag der letzten Revision, die gebuchte kann eine ältere sein. Normale `match` lehnen zusätzlich Storno-Buchungen und Übertragskorrekturen ab; unbekannte Buchung → `409 entry_mismatch`.
- `line_key_known` zählt nur nicht stornierte Buchungen (über alle Konten). Trägt eine stornierte Buchung desselben Kontos den `line_key`, bucht der Korb ohne `line_key` (sonst verletzt der vorhandene UNIQUE-Index `(account_id, line_key)` die Neubuchung nach Storno, AK 10).
- Neue Codes ohne Vorgabe der Spec: `409 conflict_mismatch` (kein Konflikt oder anderer `conflict_sha256`), Konflikt schon entschieden bzw. `ignore` auf Nicht-`NEW` → `409 inbox_decided`. Antworten: `book` `201 {"item","entry"}`, sonst `200 {"item","entry":null}`.
- `locked`: `old_rev` bei `SUPERSEDED` mit `new_rev`/`old_rev`, `decided` bei jedem anderen Zustand ≠ `NEW`, `conflict` bei `NEW` mit offenem Konflikt. `reverse` nur bei `NEW`; `approval_id` nur für offene, nicht abgelaufene `REVERSE`-Freigaben.
- Doppelbuchungs-Prüfung beim Buchen läuft nach allen `BookEntries`-Prüfungen in derselben Transaktion (Rollback bei Warnung, keine Nummer verbraucht), damit z. B. `year_closed` vor der Warnung kommt.
- `conflicts` in `GET /api/inbox/sources` und `conflict=true|false` in `GET /api/inbox` beziehen sich jetzt auf offene Konflikte (vorher jede Zeile mit `conflict_at`).
- Rechtsgrundlage `ledger_inbox_decided_by` in `/vos/records`: lit. c und f (wie `year_reopenings`).

Hinweise für Reviewer:
- Atomarität: alle Entscheidungen in `inTx` (immediate); Wettlauf-Test `TestInboxBookParallel`.
- Jeder CHECK/Trigger der 0020 hat einen Grenztest (`TestInboxDecisionTriggers`); die Go-Prüfungen davor liefern Codes (`entry_linked`, `conflict_mismatch`, `inbox_decided`), `TestDecideFail` prüft alle Codes und dass nur Unbekanntes 500 wird.
- Datenkorrektur der 0020 ist auf echten 2026.11.52-Daten praktisch leer (dort gab es kein BOOKED); belegt mit `TestMigrateToInboxDecisions`.
- Logs: Handler loggen nichts außer dem Request-Log; `TestInboxBookAPI` prüft Log und Prüfprotokoll auf Betrag, Text, `line_key`, `msg_id`.
