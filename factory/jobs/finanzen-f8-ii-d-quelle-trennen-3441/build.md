## Runde 1
Status: FERTIG
Commits: 6fa8fa8d finanzen: disconnect and reconnect inbox sources (store, API, WIP) · e3b25d98 finanzen: UI and help for disconnecting inbox sources · 56673e94 finanzen: API tests, docs and version 2026.11.69 for source disconnect · 8915ce73 finanzen: E2E flow for disconnecting and reconnecting a source · 77e0cf9a finanzen: E2E of disconnecting with plural texts and fixed cards
Geändert: siehe unten
Prüfungen: ./scripts/check – grün (✓ all checks passed, # skipped 0); ./scripts/browsercheck --module finanzen – grün (Exit 0)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer: siehe unten

Fortsetzung eines angehaltenen Builders: Sein uncommitteter Zwischenstand (Store, Migration, Abholen, Abstimmung, Store- und Fetch-Tests) war gut und ist übernommen; dazu Routen-Test, API-Tests, Oberfläche, Hilfe, Doku, Version und E2E.

### Geändert
- `modules/finanzen/internal/store/migrations/0028_ledger_sources_disconnect.sql` – Spalten `disconnected_at`, `disconnected_by_sub` (CHECK wie 0020), Trigger `ledger_sources_fixed` neu (alle Regeln von 0019/0022/0024 plus Trennen/Wiederanschließen), Trigger `ledger_inbox_disconnected_insert`/`_update`. **Nummer 0028 statt 0029** (Vorgabe Orchestrator: lückenlose Nummern im Worktree; beim Merge ggf. umbenennen). Tests finden die Datei über `*_ledger_sources_disconnect.sql`.
- `store/inboxdisconnect.go` (neu) – `DisconnectSource`, `reconnect`, Fehler `ErrSourceDisconnected`, `*SourceChangedError`, Export-Ref.
- `store/inbox.go` – `ConnectSource` schließt getrennte Quelle wieder an, `MaxLedgerSources` zählt nur nicht getrennte; `StoreInboxPage`, `ResetInboxSource`, `InboxSourceFailed` weisen getrennte Quelle ab (nichts gespeichert/gezählt); `MarkInboxNotified` nur für nicht getrennte; `LedgerSource.DisconnectedAt`.
- `store/inboxcutoff.go` – `reclassify` aus `ChangeCutoff` herausgelöst (auch fürs Wiederanschließen), `mutable()` zählt `disconnected` mit, `ChangeCutoff` → `ErrSourceDisconnected`, `ReopenInbox` → `not_ignored`/`disconnected`.
- `store/inboxreconcile.go` – `ReconcileRows` liefert `DisconnectedAt` statt Zeilen, wenn die Quelle (auch erst während der Abstimmung) getrennt ist.
- `store/closing.go` – `disturbed_sources` ohne getrennte Quellen. `store/audit.go` – Detail `DISCONNECTED`. `store/subjects.go` – Export/Erase von `disconnected_by_sub`.
- `inbox/fetch.go` – Tageslauf/„Alle abholen“ ohne getrennte Quellen, Modul getrennt → `ErrSourceDisconnected`, Trennen während des Abholens endet still ohne Fehlerzählung/Benachrichtigung.
- `inbox/ids.go` – Zustand `disconnected` mit `disconnected_at`, kein Abruf beim System; Urteil-Regel an einer Stelle: `const DisconnectedInVerdict = true`.
- `api/inbox.go`, `api/server.go` – Route `POST /api/inbox/sources/{module}/disconnect` (Lesen+Buchen, `partialDeny`), Fehlercodes; `api/records.go` – Eintrag `ledger_sources_disconnected_by`; `api/vos.go` – Kommentar.
- Oberfläche: `components/inbox-disconnect.tsx` (neu: Knopf, Rückfrage, „Trennen geht nicht“), `inbox-sources.tsx` (getrennte Karte), `inbox-wizard.tsx` (Satz beim Wiederanschließen), `inbox-entry.tsx` (Hinweis bei `IGNORED/disconnected`), `pages/inbox.tsx` (Wiederanschließen über den Assistenten, „Alle abholen“ nur mit verbundener Quelle), `pages/audit-reconciliation.tsx` (Zustand mit Datum, Urteil sagt warum), `lib/inbox.ts`, `lib/api.ts` (`open` an `ApiError`), `lib/format.ts` (`formatDayOf`), `types.ts`, `locales/{de,en}.json`, `test/inbox-fake.ts`.
- Hilfe: `docs/hilfe/{de,en}/finanzen-eingangskorb-trennen.md` (neu, 45 Zeilen, Anker `trennen`, `nicht-moeglich`, `wieder-anschliessen`, `abstimmung`), je ein Satz in `finanzen-eingangskorb.md` (ohne neue Zeile) und `finanzen-abstimmung.md`; `docs/hilfe/hilfe_test.go`.
- Doku: `docs/finanzen-verfahren.md` §13 (Zustand, Urteil), §17 (Route, Absätze „Quelle trennen“, „Wieder anschließen“, Protokoll, Aufbewahrung, „Später“), Versionstabelle; `docs/datenschutz/finanzen.md` (Datenart + Absatz); `modules/finanzen/README.md`; `module.json` 2026.11.69.
- E2E: `web/e2e/flows/finanzen/eingangskorb-trennen.spec.ts` (neu).

### Akzeptanzkriterien → Code und Test
1. Migration/Trigger: `0028_ledger_sources_disconnect.sql`; `store/inboxdisconnect_test.go` `TestMigrateToSourcesDisconnect` (DB von 2026.11.66 mit Quellen in allen Zuständen bleibt gleich; danach die Regeln von 0019/0022/0024 und die neuen, je SQL direkt). Bestehende Migrationstests `TestMigrateToSourcesCutoff`/`TestMigrateToSourceStorage` laufen mit `legacyColumns` weiter. `vos module validate` grün (2026.11.69).
2. Store: `TestDisconnectSource` (tabellengetrieben), `TestDisconnectKeepsOthers` (Störung/Meldung einer anderen Quelle bleibt), `TestDisconnectRefused` (gebucht, gebucht+storniert, verknüpft, Zahl weicht ab, negativ, schon getrennt, unbekannt, Restore – ohne Seiteneffekt; nach Lösen der letzten Verknüpfung gelingt es), `TestDisconnectRaces` (Trennen gegen Buchen/Verknüpfen/Seite/zweites Trennen: nie eine gebuchte, verknüpfte oder offene Zeile an getrennter Quelle).
3. Wiederanschließen: `TestReconnect`, `TestReconnectLikeFresh` (Feeds wie `TestCutoffLikeFresh`), `TestReconnectPurgedComesBack` (Uhr-Test), `TestReconnectMaxSources`.
4. Getrennt: `inbox/disconnect_test.go` `TestFetchDisconnected`, `TestFetchDisconnectedDuring`, `TestReconcileDisconnectedSource`, `TestReconcileDisconnectedDuring`; Store `TestDisconnectedSource`, `TestDisconnectClosing`, `TestReconcileRowsDisconnected`; API `TestInboxDisconnectAPI`.
5. API/Rechte: `api/inboxdecide_test.go` `TestInboxDecisionRoutes` (Routentabelle + 403 für nur Lesen/nur Buchen/Teilkasse), `api/inboxdisconnect_test.go` `TestInboxDisconnectAPI` (Codes, Herkunft 403, Logs ohne Text/ID/Sub), `TestInboxDisconnectRights`, `TestInboxDisconnectFail`, `TestInboxDisconnectRestore`.
6. Datenschutz: `TestInboxDisconnectSubject` (Export, Erase, Records, Doku), Store `TestDisconnectSubject` (auch: Wiederanschließen leert), `TestRecordsDocumented`.
7. Oberfläche: `web/finanzen/src/inbox-disconnect.test.tsx` (13 Tests), `audit-reconciliation.test.tsx` (getrennte Quelle), i18ncheck/no-fixed-colors über die bestehenden Tests.
8. E2E: `eingangskorb-trennen.spec.ts`; Hilfe ≤ 60 Zeilen (vitest + `hilfe_test.go`).

### Entscheidungen
- Migration heißt im Worktree 0028 (Vorgabe Orchestrator), Doku nennt die Nummer nur im README-Kopf und in §17 einmal.
- Abstimmungsurteil: getrennte Quelle → `incomplete`, umschaltbar an einer Stelle (`inbox.DisconnectedInVerdict`); Seite und Hilfe sagen warum und was hilft.
- Eine Quelle, die erst während der Abstimmung getrennt wird, erscheint als `disconnected` (vorher dokumentiert als `missing`, das galt für eine verschwundene Quelle und bleibt dafür).
- Wiederanschließen läuft über denselben Assistenten: getrennte Quellen erscheinen dort neben den verfügbaren; „Wieder anschließen“ öffnet ihn bei Schritt 2 mit dem bisherigen Stichtag. „Später“ merkt sich das wie beim ersten Anschließen.
- `source_booked` beim Trennen zeigt einen eigenen Text (`inbox.error.disconnect_booked`), nicht den des Stichtags.
- „Vorschläge ansehen“ der getrennten Karte filtert auf „Ignoriert“, dort stehen ihre Vorschläge.
- E2E zeigt „Trennen geht nicht“ (gebucht / nur verknüpft) mit `page.route` + `route.fulfill` auf der echten, vorher per `pageFetch` gelesenen Antwort (wie `eingangskorb.spec.ts` für den leeren Zustand); `source_changed` kommt echt vom Server (Karte mit einer Zahl zu viel).

### Offen für später
- nichts, das Zahlen, Sicherheit/Datenschutz oder Bedienung blockiert.

### Prüfungen
- `./scripts/check` auf dem Endstand 77e0cf9a: „✓ all checks passed“, `# skipped 0`, kein wackliger Test aufgetreten (finanzen vitest 1385 bestanden).
- `./scripts/browsercheck --module finanzen` Lauf 1 (`.cache/browsercheck/20261202T082341Z`): Exit 1, 100/104, 223 bestanden / 4 gescheitert – nur der neue Ablauf: e2e-Texte kennen keine Pluralregeln (`inbox.disconnect.ask`), und bei mobile-hell waren spenden/beitraege noch nicht angeschlossen. Behoben in 77e0cf9a.
- Lauf 2 (`.cache/browsercheck/20261202T083149Z`): **Exit 0, 104/104 grün, 227 Tests bestanden**, Vorjahr grün. Alle anderen Eingangskorb-, Abstimmungs- und Abschluss-Abläufe grün (vier Projekte parallel).
- Fotos (relativ zu WT, je Projekt `desktop-dunkel`, `desktop-hell`, `mobile-dunkel`, `mobile-hell`): `.cache/browsercheck/20261202T083149Z/screenshots/finanzen/eingangskorb-trennen/<projekt>/quelle-trennen-und-wieder-anschliessen/` `01-karte-mit-quelle-trennen.png`, `02-trennen-geht-nicht-nur-verknupft.png`, `03-trennen-geht-nicht-gebucht.png`, `04-ruckfrage-trennen-mit-zahl-hinweis.png`, `05-ruckfrage-trennen-mit-zahl-knopfe.png`, `06-ruckfrage-trennen-zahl-geandert.png`, `07-getrennte-quelle-mit-wieder-anschliessen.png`, `08-vorschlage-der-getrennten-quelle-unter-ignoriert.png`, `09-abstimmung-mit-getrennter-quelle.png`, `10-abstimmung-urteil-mit-getrennter-quelle.png`, `11-wieder-anschliessen-schritt-stichtag.png`.
- `core/cmd/vos-testcore` nicht geändert, daher keine Läufe für spenden/beitraege nötig.

### Hinweise für Reviewer
- Trigger `ledger_sources_fixed` in 0028: jede Bedingung hat einen SQL-Test nach der Migration.
- Wettlauf: `DisconnectSource` prüft Bedingung und Zahl in derselben `_txlock=immediate`-Transaktion; der Trigger auf `ledger_inbox` verhindert zusätzlich `NEW/BOOKED/MATCHED` an getrennter Quelle.

## Runde 2
Status: FERTIG
Commits: 28ae55b6 Merge main into factory/finanzen-f8-ii-d-quelle-trennen-3441 (Merge von main/F8-iv-b, Zusammenspiel mit F8-iv-b und UX-Befunde in einem Commit, weil sich die Änderungen in denselben Dateien kreuzen, v. a. `locales/*.json`)
Geändert:
- Konflikte (`finanzen-verfahren.md`, README, `module.json`, `hilfe_test.go`, `inbox/ids.go`, `store/audit.go`, `locales/*`, `audit-reconciliation.tsx`): beide Seiten behalten; Version **2026.11.68** (Tabelle .66, .67, .68); §17 „Später“ zusammengeführt.
- `0028_ledger_sources_disconnect.sql` → `0029_ledger_sources_disconnect.sql` (`git mv`, Inhalt gleich), Nennungen in README, §17, Versionstabelle.
- `store/inboxdisconnect_test.go` – `TestMigrateToSourcesDisconnect` startet jetzt bei 2026.11.67 (28 Migrationen, die letzte `0028_audit_reconciliations.sql`, geprüft); `store/auditreconcile_test.go` `TestMigrateToReconciliations` nimmt nur Migrationen vor der eigenen (sonst 28 statt 27).
- `store/auditreconcile.go` – `ReconcileDisconnected` in `reconcileStates`; `ReconciliationVerdict` ist die eine Stelle der Regel (Kommentar mit Maintainer-Entscheidung 2026-12-02); `inbox.DisconnectedInVerdict` entfällt, `inbox.StateDisconnected = store.ReconcileDisconnected`. Festgehalten wird nur der Zustand, kein `disconnected_at` (`RecordedSource` bleibt ohne Feld, keine Schemaänderung; der Bericht braucht das Datum nicht).
- `printout/audit.go` – eigener Text „nicht geprüft (der Bereich war zu diesem Zeitpunkt nicht angeschlossen)“, eigene Urteilssätze für „nur getrennt“ und „getrennt und nicht geantwortet“, bei Abweichung „Außerdem war nicht jeder Bereich angeschlossen.“; neue Vergleichsdatei `testdata/audit_note_disconnected.html`; `audit_draft.html`, `audit_note.html`, `*_reconciled.html` unverändert.
- Oberfläche: `pages/audit-reconciliation.tsx` (`notChecked`, eigener Satz `reconciliation.onlyDisconnected`, festgehaltener Stand `record.verdict.disconnected`), `components/inbox-wizard.tsx` (beim Wiederanschließen Text + Hilfe-Link `#wieder-anschliessen` statt Stichtag-Absatz), `locales/de.json`/`en.json`.
- Hilfe: `finanzen-abstimmung-festhalten` (de/en, je 1 Satz, 49 Zeilen), `finanzen-eingangskorb-trennen` (de/en, 1 Satz, 45 Zeilen). Doku: §13 und R13-i (`docs/datenschutz/finanzen.md`) mit dem Wortlaut.
- Tests: `TestReconciliationVerdictDisconnected`, `TestRecordReconciliationDisconnected`, `TestRecorded` (getrennt, ohne `disconnected_at`), `TestAuditReconciliationDisconnected` (4 Fälle + Vergleichsdatei), `TestReconcileWording`/`TestReconcileHelp` angepasst; vitest: Abstimmung nur getrennt / gemischt / mit Abweichung, festgehaltener Stand nur getrennt, Wizard ohne Stichtag-Absatz + Hilfe-Link, neuer Wortlaut de/en, Karte; E2E `eingangskorb-trennen.spec.ts` prüft Urteil je Fall und dass der Stichtag-Absatz fehlt.
Prüfungen: ./scripts/check – grün („✓ all checks passed“, `# skipped 0`, kein wackliger Test; gelaufen auf dem Baum, der unverändert als 28ae55b6 committet wurde). ./scripts/browsercheck --module finanzen – Exit 0, `.cache/browsercheck/20261202T090451Z`, 104/104 grün, 231 Tests, Vorjahr grün.
Review-Punkte:
- UX 1 [mittel] Wiederanschließen-Text: behoben (neuer Wortlaut, Stichtag-Absatz beim Wiederanschließen ausgeblendet, `inbox-cutoff.test.tsx` unverändert grün, Karte ergänzt, Hilfe sagt dasselbe).
- UX 2 [niedrig] Einleitung bei nur getrennter Quelle: behoben auf Seite, im festgehaltenen Stand und im Prüfbericht; gemischter Fall sagt beides.
- Code-Merge-Hinweise 1–5: umgesetzt (Nummer, Version, Zustand, eine Stelle des Urteils, Bericht).
- Security/UI: keine Punkte.
Hinweise für Reviewer: Festhalten mit getrennter Quelle ist per Store-/Printout-Test belegt, nicht im E2E (Festhalten verändert den gemeinsamen Prüfstand des Testkerns). Fotos (mobile-hell/-dunkel) unter `.cache/browsercheck/20261202T090451Z/screenshots/finanzen/eingangskorb-trennen/<projekt>/quelle-trennen-und-wieder-anschliessen/`: `11-wieder-anschliessen-schritt-stichtag.png`, `07-getrennte-quelle-mit-wieder-anschliessen.png`, `09-abstimmung-mit-getrennter-quelle.png`, `10-abstimmung-urteil-mit-getrennter-quelle.png`.

## Merge mit main (2)
Status: FERTIG
Commits: 562bedfa Merge main into factory/finanzen-f8-ii-d-quelle-trennen-3441 (main mit Finanzen 2026.11.70, `approval_pending`)
Geändert:
- Konflikte nur in `docs/finanzen-verfahren.md`, `modules/finanzen/README.md`, `modules/finanzen/module.json`; beide Seiten behalten. Version dieses Jobs jetzt **2026.11.71** (`module.json`, README-Kopf: F8-ii-d vorn, danach der .70-Eintrag von main, dann F8-iv-b …; Änderungsverzeichnis .67, .70 (main), .71 (dieser Job, vorher .68)). Keine Nennung von .68/.69 mehr. Migration bleibt `0029_ledger_sources_disconnect.sql`.
- `api/inboxdecide(_test).go`, `store/inboxdecide.go`, `lib/inbox.ts`, `types.ts`, `test/inbox-fake.ts`, `inbox-link.test.tsx`, `inbox.test.tsx`: automatisch zusammengeführt, ohne Nacharbeit. Der Fake liefert `approval_pending` immer und `approval_id` nur mit Freigabe-Recht (`mayDecide(REVERSE)`) und behält Trennen/Wiederanschließen der Quellen; beide Testdateien von main laufen dagegen grün. Keine weiteren inhaltlichen Änderungen.
Prüfungen: `module.json` gültig (`vos module validate`). ./scripts/check auf 562bedfa – grün („✓ all checks passed“, `# skipped 0`, finanzen vitest 1397 bestanden, kein wackliger Test aufgetreten). ./scripts/browsercheck --module finanzen auf 562bedfa – Exit 0, `.cache/browsercheck/20261202T092732Z`, 104/104 grün, 231 Tests bestanden, Vorjahr grün.
Review-Punkte: keine offen (alle Reviews OK).
Hinweise für Reviewer: nur Versionsumtrag und Reihenfolge im README-Kopf/Änderungsverzeichnis von Hand; Rest automatischer Merge.
