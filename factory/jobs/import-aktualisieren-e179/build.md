## Runde 1
Status: FERTIG
Commits: 88e071b import: update members recognized by their id
Geändert:
- `core/internal/members/import.go` – `ImportUpdate`, `ImportResult`, `ImportSummary(ImportResult)`; `DiffImport` (Regeln für Namen, Eintritt, Austritt: `cancel_leave`, `already_left`, `after_left`, `before_joined`), `ImportRegister` (ersetzt `ImportKeys`), `ValidID`; `Import(ctx, by, ms, us, summary)`: Prüfung, `leaveGuard` je Austritt vor der Transaktion, in einer Transaktion Neuanlagen → `member.update` → `member.leave` (`source=import`, `replaced=true`) → Summary, `duplicate_member` gegen andere Mitglieder und neue Zeilen, Trigger 0036 → `ErrLastAdmin`, `afterLeave` je Austritt nach dem Commit (Fehler nur geloggt, ohne ID).
- `core/internal/clubimport/clubimport.go` – Feld `id` (Synonyme id, mitgliedsid, memberid); Analyze erkennt Mitglieder nur über die ID, zählt `updated`/`unchanged`/`unknown_id`, liefert `changes` (max. 100, je Wert max. 200 Zeichen, `changes_truncated`), `invalid_id`, `duplicate_in_file` für doppelte ID, `duplicate_member` (`matchKeys`), Status gegen das sich ergebende `left_on`; Digest V2 mit ID und Registerwerten der zugeordneten Felder (bei `status` auch `left_on`) je erkanntem Mitglied; Import gibt `ImportResult` zurück, `count_updated` im Prüfprotokoll.
- `core/internal/clubimport/http.go` – Antwort `{"created","updated","skipped"}`, `409 last_admin`, `members.ErrNotFound` (Mitglied zwischen Digest und Transaktion gelöscht) → `409 digest_mismatch`; Log mit `updated`.
- `core/internal/ai/tasks.go` – Bedeutung des neuen Zielfelds `id` für den KI-Vorschlag (nur Form der Werte geht hinaus).
- `core/cmd/vos/import.go`, `main.go` – Zusammenfassung mit changed/unchanged/unknown id, Hinweis zu unbekannten IDs, Änderungen als „line N: field1, field2“ ohne Werte, Import auch bei nur Änderungen, „Imported: N created, U updated, M skipped …“, Meldungen für 403 (Austritt) und 409 last_admin; `--map id=…`.
- `web/app/src/lib/club-import.ts`, `pages/admin-import.tsx`, `components/reauth-dialog.tsx`, `locales/de.json`, `en.json` – Feld „ID (aus VereinOS-Export)“ mit Hinweis, Zusammenfassung „120 Zeilen: 10 neu (davon 2 mit unbekannter ID), 25 geändert, 83 unverändert, 2 mit Fehlern“, Hinweis zu unbekannten IDs, Änderungstabelle (Zeile, Feld, Bisher, Neu), „Importieren“ auch bei nur Änderungen, Zahlen im Bestätigungsdialog (`useReauth(totp, detail)`), Ergebnis mit „geändert“, Texte für die neuen Codes und für `last_admin`/abgelehnten Austritt.
- Tests: `members/import_update_test.go` (DiffImport-Tabelle, Updates mit Prüfprotokoll/Guard/afterLeave/`updated_at`, Ablehnungen-Tabelle inkl. invalid_id, doppelte ID, unbekannte ID, already_left, duplicate_member, Guard; Rollback nach erstem Update; Trigger last_admin), `clubimport/update_test.go` (Export CSV+XLSX → unverändert/geänderter Vorname, Analyze-Tabelle mit 20 Fällen, unbekannte ID neu angelegt, digest_mismatch nach Namens-/Austritts-Änderung und Löschung, Guard 403/409/OK, Rollback, Kappung der Änderungen, Logs ohne Werte/Namen/IDs), `vos-core/clubimport_leave_wiring_test.go` (echter leaveGuard: 403, 409 last_admin, erlaubter Austritt sperrt Konto), CLI-Test `TestImportUpdates`, vitest „updates in the import wizard“ (5 Fälle), e2e `core/import` um die Vorschau einer Datei mit ID erweitert.
- Doku: `docs/import.md` (neuer Abschnitt „Vorhandene Mitglieder aktualisieren“, Felder, Vorschau, Digest, Transaktion, API, CLI, Prüfprotokoll, Später), `docs/datenschutz/import.md` (Datenart ID/Altwerte, Datensparsamkeit ersetzt, Zugriff, Prüfprotokoll, Logs), `docs/datenschutz/pruefprotokoll.md`, `docs/datenschutz/ki.md`, `docs/mitglieder.md`, `docs/cli.md`.
Prüfungen: ./scripts/check – grün; ./scripts/browsercheck --core – grün (44/44, Bericht `.cache/browsercheck/20261110T100416Z`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Erkennung nur über die ID (Empfehlung der Spec, keine Migration). Eine unbekannte ID wird wie eine Zeile ohne ID behandelt: neu (mit neuer ID, gezählt unter `unknown_id`) oder, wenn Name+Eintritt nach den Updates einem Mitglied gleichen, „bereits vorhanden“. Groß-/Kleinschreibung der ID wird nicht normalisiert (Großbuchstaben → `invalid_id`).
- `skipped` in Antwort und `count_skipped` = vorhandene + unveränderte Zeilen (+ Updates, die in der Transaktion nichts mehr ändern).
- `duplicate_member` steht an der Update-Zeile, nicht an der neuen Zeile; ein Namenstausch zweier Mitglieder ist erlaubt. Analyze und `members.Import` rechnen mit denselben Schlüsseln nach den Updates.
- Der Digest nimmt zusätzlich die Registerwerte nur der zugeordneten Felder je erkanntem Mitglied auf, bei zugeordnetem `status` auch `left_on` (weil der Status dann gegen den Registerwert geprüft wird). Änderungen an nicht erkannten Mitgliedern ändern den Digest weiterhin nicht (wie bisher).
- `retention_expired` gilt auch für unveränderte Zeilen erkannter Mitglieder, deren Frist schon abgelaufen ist (die Bereinigung löscht sie ohnehin).
- `useReauth` hat einen optionalen zweiten Parameter `detail`; andere Aufrufer unverändert.
- Der e2e-Ablauf importiert weiterhin nicht (nur Vorschau), wählt für die zweite Datei die ID-Spalte von Hand, weil die gespeicherte Zuordnung der ersten Datei passt (sonst 400 im Konsolenlog durch den Rückfall auf den Vorschlag).

## Merge mit main
Commit: 324ce1b Merge branch 'main' into factory/import-aktualisieren-e179
Konflikt nur in `docs/cli.md`: Zeile `vos export` von main (Modul-Arten `<modul>.<art>`), Zeile `vos import members` aus diesem Branch (geänderte Felder je Zeile, Zeilen mit ID ändern Mitglieder). Übrige Dateien (`core/cmd/vos/main.go`, Locales, Prüfprotokoll, clubexport/modcall/manifest) automatisch gemergt.
Prüfungen: ./scripts/check – grün

## Runde 2 (Kleinkram)
Status: FERTIG
Commits: 04eee87 import: refuse updates of members changed after the digest check
Geändert:
- `core/internal/members/import.go` – `ImportUpdate.Expect` (`ImportExpect`, Zeiger je Feld, nil = nicht vergleichen) mit den Registerwerten der Vorschau; `DiffImport` füllt es für die zugeordneten Felder (bei zugeordnetem `status` auch `left_on`, wie der Digest); `Import` vergleicht in der Transaktion mit dem frisch gelesenen Mitglied und gibt `ErrImportStale` zurück (Rollback); Kommentar, dass `clubimport.matchKeys` dieselbe Schlüsselprüfung für die Vorschau macht.
- `core/internal/clubimport/http.go` – `ErrImportStale` → `409 digest_mismatch`.
- `core/internal/clubimport/clubimport.go` – Kommentar, warum `retention_expired` auch unveränderte erkannte Zeilen trifft; Kommentar an `matchKeys`, warum die Logik zweimal steht.
- Tests: `members/import_update_test.go` (Fälle „changed since the preview“, „left since the preview“ → `ErrImportStale` ohne Änderung; `DiffImport` setzt `Expect` genau für die zugeordneten Felder; `status` erwartet `left_on`; passende Erwartung läuft durch), `clubimport/update_test.go` `TestRegisterChangedAfterDigest` (Änderung per `members.Update` im Leave-Guard-Hook zwischen Analyze und Transaktion → 409 `digest_mismatch`, Store unverändert, kein `import.members`; schlägt ohne den Vergleich fehl, geprüft).
- `docs/import.md` – Satz zum Vergleich in der Transaktion.
Prüfungen: ./scripts/check – grün (Protokoll `.cache/check-runde2.log`)
Review-Punkte:
- Security 1 [niedrig] Digest nur bis Analyze – behoben (Altwerte in `ImportUpdate.Expect`, Vergleich in der Transaktion, 409 + Rollback).
- Code-Anmerkung `retention_expired` bei unveränderten Zeilen – Kommentar ergänzt.
- Code-Anmerkung doppelte Swap-/duplicate_member-Logik – Kommentare an beiden Stellen ergänzt.
Hinweise für Reviewer: Verglichen werden nur die Felder, die auch in den Digest eingehen; eine Änderung an einem nicht zugeordneten Feld lässt den Import weiterhin durch (wie beim Digest). Unveränderte erkannte Zeilen erzeugen kein Update und werden daher nicht verglichen – sie schreiben nichts. Als Hook im Test dient der Leave-Guard, der genau im kritischen Zeitfenster läuft; ein eigener Test-Hook war nicht nötig.
