## Runde 1
Status: FERTIG
Commits: 4f8270b9 finanzen: audit page, audit note and audit report (F4b)
Geändert:
- `modules/finanzen/internal/store/migrations/0009_audits.sql` – Tabellen `audit_drafts`, `audit_signatures`, `audits` mit Triggern (Entwurf nur `state` weg von `OPEN` und `created_by_sub` → NULL; Unterschriften und Vermerk unveränderlich; DELETE erst nach `retain_until`; Entwurf nur auf `CLOSED` ohne Vermerk; Unterschrift nur auf `OPEN`), Unique-Index für einen `OPEN`-Entwurf je Jahr, `audits.year UNIQUE`.
- `store/audits.go` (neu) – Prüfseite (`AuditPage`, `AuditFacts`, `facts_sha256`), `AuditorConflict`, `Audited`, `CreateAuditDraft` (Stichprobe `SampleSize`/`drawSample` mit `crypto/rand`), `SignAuditDraft` (Vermerk mit der letzten Unterschrift in derselben Immediate-Transaktion), `DiscardAuditDraft`, Berichtsdaten, `AuditsBy`.
- `store/audit.go` – Aktionen `AUDIT_DRAFT`, `AUDIT_SIGNED`, Details `DISCARDED`, `SIGNED`, `COMPLETED`.
- `store/overview.go` – `Overview.Audit` (`audited_on`, `result`) für den Kassenbericht.
- `store/purge.go`, `daily/daily.go` – Fristlauf löscht Vermerk, Unterschriften, Entwürfe mit dem Jahr (vor dem Abschluss), Log nur Anzahlen.
- `store/subjects.go` – Export eigener Unterschriften (Jahr, Zeit, Name) und Entwürfe; Erase leert `audit_drafts.created_by_sub`.
- `retention/retention.go` – `YearStart`, `Local` (Europe/Berlin) für das Fenster ab 1.1. und den Druck.
- `api/audit.go` (neu), `api/server.go` – sechs Routen ohne `partial`, Store-Interface, Fehlercodes; `api/vos.go` – `retained` nennt `audit_signatures` und `audits`; `api/records.go` – Datenarten `audits` (Prüfvermerk), `audit_signatures`, `audit_drafts` statt des angekündigten Eintrags.
- `printout/audit.go` (neu) – Prüfbericht, Wortlaut R13-g und Kassenbericht-Hinweis R13-h als Konstanten an einer Stelle; `printout/report.go` – „Entwurf“ nur ohne Vermerk.
- Tests: `store/audits_test.go`, `api/audit_test.go`, `printout/audit_test.go` mit Golden-Files `testdata/audit_note.html`, `audit_draft.html`, `report_audited.html`; angepasst: `store_test.go` (Schema, 19 Tabellen), `closing_test.go` (Version ≥ 8), `overview_test.go` (Schlüssel `audit`), `retention_test.go`.
- `module.json` – nur Version 2026.11.18.
- Doku: `docs/finanzen-verfahren.md` Abschnitt 13 „Kassenprüfung“, Abschnitt 10 (Entwurf bis Vermerk), Rollen, Änderungsverzeichnis; `docs/datenschutz/finanzen.md` Zeilen `audits`, `audit_signatures`, `audit_drafts`, Export/Erase, Logs, Abschnitt „Prüfpunkt R13“ (a–h mit [Annahme]/[Verein]); `modules/finanzen/README.md` Routen und Teilkassen-Tabelle.
Prüfungen: ./scripts/check – grün (Go-Tests ohne Fehler, `# skipped 0`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Zeuge:** Das Modul erfasst keinen Zeugen einer Zählung (F3a hat `witness_sub` aus dem Konzept nicht gebaut; `cash_counts` hat keine Spalte). `differences[].witness` ist deshalb immer `false`, und die Regel „Zeuge darf prüfen“ ist trivial erfüllt (nur `counted_by_sub` zählt). AK 2/4 „mit und ohne Zeuge“ kann so nur die Seite ohne Zeuge testen; einen Zeugen nachzurüsten wäre eine Änderung an Zählung und API von F3a und liegt außerhalb dieses Jobs – Vorschlag für den Backlog.
- **Differenzen nur `LEDGER`:** Bei der offenen Ladenkasse ist `diff_cents` die Tageslosung (jeder Thekentag hätte einen Eintrag); `differences` listet deshalb nur Zählungen von Barkassen mit Einzelaufzeichnung. In der Verfahrensdoku so beschrieben.
- **Fenster des Prüfprotokolls:** `at >= 1.1. 00:00 Europe/Berlin` und `at < closed_at` des letzten Abschlusses (ohne Abschluss offen). Die Zeilen, die der Abschluss selbst schreibt (`YEAR_CLOSED`, `OPENING_SET/CARRIED` des Folgejahres), liegen damit außerhalb – unabhängig davon, ob die Uhr zwischen `closed_at` und Prüfprotokoll weiterläuft. Den Abschließenden erkennt die Regel über `year_closings.closed_by_sub`.
- **Erase:** `retained` nennt `audit_signatures` und `audits`, wenn das Konto unterschrieben hat; die Entwürfe verlieren nur `created_by_sub` und werden deshalb nicht als `retained` gemeldet (danach hängt an ihnen keine Kennung des Kontos mehr).
- **Konflikt beim Unterschreiben und bei GET:** `me.conflict` rechnet für jedes Jahr, auch offen. Verwerfen prüft keinen Konflikt (Spec verlangt es nicht).
- **Snapshot:** Facts-JSON bis 4 MiB (CHECK), enthält Gründe von Stornos und Begründungen von Differenzen; der Bericht druckt nur Zahlen und Belegnummern der Stichprobe, keine Gründe, keine Buchungstexte, keine `sub` (Golden-Tests).
- **Feststellungen:** 1–2000 Zeichen, Zeilenumbrüche erlaubt (`\r\n` → `\n`), andere Steuer-/Formatzeichen abgelehnt; bei `CLEAN` müssen sie leer sein. Name beim Unterschreiben über den vorhandenen `text()`-Check (1–80, keine Steuer-/Bidi-Zeichen).
- `GET …/overview` hat das additive Feld `audit` (`null` ohne Vermerk); web/ ist unverändert.
- R13 (a–h) liegt als Checkliste in `docs/datenschutz/finanzen.md`, Wortlaut nur in `printout/audit.go`, Stichproben-Regel nur in `store.SampleSize`, Prüfer-Regel nur in `store.AuditorConflict`/`bookkeeperActions`.

## Runde 2
Status: FERTIG
Commits: ec203861 Merge branch 'main' into factory/finanzen-f4b-kassenpruefung-8b52; 13f25090 finanzen: bar opening setters and discards by the audited (F4b)
Geändert:
- modules/finanzen/internal/store/audits.go – `auditorConflict` erkennt von Hand gesetzte Anfangsbestände des Jahres ohne Zeitfenster (opening_balances `source = MANUAL`, nach erase `audit_log` OPENING_SET mit `object_id` `…:<year>` und `detail <> CARRIED`); `DiscardAuditDraft` prüft die Regel; Witness-Kommentar (bis F3a-ii immer false).
- modules/finanzen/internal/store/audits_test.go – neuer Tabellentest `TestAuditorConflictOpening` (Anfangsbestand im Dezember fürs Folgejahr, nach erase, CARRIED, anderes Jahr, Jahr eröffnet); `TestDiscardAudit` mit drei Buchführenden → `ErrAuditorIsBookkeeper`.
- modules/finanzen/internal/api/audit_test.go – `TestAuditDiscard`: Kassenwart verwirft → 409 `auditor_is_bookkeeper`.
- modules/finanzen/internal/printout/report.go – Leerzeile vor `</header>` entfernt; ohne Vermerk byte-gleich zu main.
- modules/finanzen/internal/printout/audit_test.go, testdata/report_draft.html (neu), testdata/report_audited.html – Literal-Tests für R13-g (Feststellungen, Keine Beanstandungen, Entlastung JA und NEIN, Fußzeile), Golden-File für den Kassenbericht ohne Vermerk.
- docs/finanzen-verfahren.md, docs/datenschutz/finanzen.md – Anfangsbestand-Regel, Verwerfen-Sperre, Zeuge bis F3a-ii immer false, Entwürfe nach erase ohne Kennung und deshalb nicht `retained`.
- JOB/spec.md – „Nachtrag Runde 2“ (Wortlaut NO, Regel-Ergänzungen).
Prüfungen: ./scripts/check – grün (all checks passed, skipped 0)
Review-Punkte:
- Security 1 (Anfangsbestände vor dem 1.1.): behoben. Weitere jahresbezogene Handlungen geprüft: Buchungen, Zählungen und Abschluss werden bereits über `entries.year`, `cash_counts.year`, `year_closings.year` ohne Zeitfenster erkannt. `YEAR_OPENED` (Jahr eröffnen, auch vor dem 1.1. möglich) bleibt bewusst außen vor: Es legt nur das Jahr an, bestimmt keinen Betrag und steht nicht in R13-c; zudem eröffnet der Abschluss des Vorjahres das Folgejahr automatisch, das würde den Abschließenden des Vorjahres sonst für das Folgejahr sperren. Konten- und Teilkassen-Änderungen sind nicht jahresbezogen, dort bleibt das Fenster ab 1.1. (R13-c „im Jahr“). Übernommene Anfangsbestände (`CARRIED`) schließen nicht aus, sie sind der Abschluss des Vorjahres.
- Security 2 (Verwerfen ohne Konflikt-Prüfung): behoben (Store + API-Test, 409 `auditor_is_bookkeeper`).
- Code 1 (Wortlaut NO): Satz bleibt „Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands nicht.“ – Entscheidung Orchestrator (ausgeschriebene Form des freigegebenen Satzes, parallel zum Ja-Satz), im Spec-Nachtrag vermerkt; Test prüft ihn jetzt als Literal.
- Code 2 (Literal-Tests): behoben; R13-h-Sätze waren in `TestReportAudited` schon Literale.
- Code 3 (Leerzeile, Golden ohne Vermerk): behoben (`report_draft.html`).
- Code 4 (Witness): Kommentar und Verfahrensdoku ergänzt; der Zeuge steht im Backlog bereits unter F3a-ii („Zeuge der Zählung“), kein neuer Eintrag nötig.
- Code 5 (Entwürfe nicht `retained`): Satz in docs/datenschutz/finanzen.md ergänzt.
- Code 6: nur zur Kenntnis, keine Änderung.
Hinweise für Reviewer: Die zusätzliche `audit_log`-Abfrage nutzt `object_id LIKE '%:' || year` (Format `openingObject` = `<account>:<year>`); sie läuft über den Index `audit_log_sub`. Beim Verwerfen ist die Konflikt-Prüfung hinter die Zustandsprüfung gesetzt, damit `draft_closed`/`audited` wie bisher Vorrang haben.
