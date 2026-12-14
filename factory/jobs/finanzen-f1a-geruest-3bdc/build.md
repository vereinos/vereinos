## Runde 1
Status: FERTIG
Commits: c25712e3 finanzen: module skeleton with years, accounts, openings (F1a)
Geändert:
- `modules/finanzen/module.json` – Manifest 2026.11.1 „Vereinskasse“/„Club treasury“, nur `core.roles.read`, sechs Rechte mit `right_requires` auf `finanzen.lesen`, Rollenvorschläge kassenwart/kassenpruefer/vorstand, ohne group/ledger/setup/notifications.
- `modules/finanzen/Dockerfile`, `Dockerfile.inputs`, `Dockerfile.dockerignore`, `NOTICE` – wie spenden (scratch, 65532, /data, SBOM, LICENSE-3RD-PARTY, sdk/vosauth + sdk/vosdatakey).
- `modules/finanzen/cmd/finanzen/` – `main.go` (FINANZEN_ADDR/DATA, VOS_CORE_URL, VOS_DATA_KEY_FILE, VOS_RESTORED_AT_FILE, OIDC, Zeitlimits, SIGTERM; kein Tageslauf, der kommt mit F1b-ii), `main_test.go` (Konfiguration, Secret, Import-Test), `image_test.go` (nur mit `VOS_FINANZEN_IMAGE_TEST=1`).
- `internal/session` – Kopie aus spenden, Cookie `__Host-finanzen`.
- `internal/coredir` – nur Rollen (`RoleKnown`) mit Test; `internal/fakecore` – JWKS, Token, Rollen (ohne Benachrichtigungen).
- `internal/retention` – Konstanten RecordYears 10, AuditYears 10, BankFieldsDays 90, BankFieldsMonths 12, ApprovalYears 1, IgnoredYears 1, DraftDays 10; `Today` (Europe/Berlin, time/tzdata), `Expired`, `AddMonths` und je Frist eine reine Funktion; Tabellentests (29.02., Jahresgrenzen, Mitternacht Winter/Sommer).
- `internal/store` – Migration 0001 (alle Tabellen STRICT, CHECKs für kind/cash_mode/default_area/code/iban_last4, Trigger: audit_log unveränderlich und 10 Jahre nicht löschbar, Konto-`id/code/kind` fest, Konten und Jahre nie löschbar), `keys.go` (key_check „finanzen key check v1“, restore_pending), `settings.go`, `years.go`, `accounts.go` (inkl. Anfangsbestand), `subjects.go` (Export/Erase), `audit.go`.
- `internal/api` – Routen wie spezifiziert, PATCH mit Body-/Content-Type-Prüfung wie POST/PUT, Pflicht-Endpunkte, `records.go` (vos-records.v2 mit F1a-Datenarten und angekündigten Datenarten samt Fristen aus `retention`).
- `docs/datenschutz/finanzen.md` – Verarbeitungsverzeichnis, Prüfpunkt R1 zum Abhaken; `modules/finanzen/README.md` – „noch ohne Oberfläche“, § 63 Abs. 3 AO, § 141 AO-Hinweis.
- `packaging/unreleased-modules` – Eintrag `finanzen` (module-images.json unverändert).
Prüfungen: ./scripts/check – grün (`# skipped 0`, web mit pnpm). Image-Test zusätzlich ausgeführt: `go test -c` über scripts/go-run, dann `VOS_FINANZEN_IMAGE_TEST=1 … -test.run TestImage` auf dem Host – PASS (Image baut, läuft read-only als 65532, /vos/health 200, SBOM und Lizenztexte nennen modernc.org/sqlite).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Fehlercodes, die die Spec offenlässt: Jahr außerhalb des Bereichs (vor 2000, erstes Jahr in der Zukunft, über laufendes Jahr + 1) → `400 invalid`; Lücke oder Jahr vor dem ersten vorhandenen → `409 year_not_next`; doppelt → `409 year_exists` (wie spezifiziert). Ein nicht als Jahr lesbarer Pfadteil bei `PUT …/opening/{year}` → `404 year_not_found`; ein ungültiges `?year=` bei GET → `400 invalid`, ein unbekanntes → `404 year_not_found`.
- `GET /api/accounts` ohne `year` ist erlaubt (für die Einrichtung vor dem ersten Jahr) und liefert `year: null` und `opening_cents: null`.
- Zusätzlich zur Spec: `iban_last4` nur bei `BANK` (Go und CHECK), Datensparsamkeit; in R1-c der Doku vermerkt.
- `SETTINGS_CHANGED` hat Detail `UPDATED` (die Zeile entsteht beim ersten Start mit `created_at`). PATCH ohne tatsächliche Änderung und derselbe Anfangsbestand noch einmal schreiben kein Prüfprotokoll (Idempotenz); `object_id` von `OPENING_SET` ist `<account_id>:<year>`.
- `audit_log.action` und `.detail` sind in der Datenbank nur als `[A-Z_]{1,32}` geprüft (spätere Jobs fügen Werte hinzu, ohne die Tabelle neu zu bauen); die erlaubten Listen prüft Go.
- `/vos/erase` meldet `retained: ["audit_log"]` nur, wenn das Konto Zeilen im Prüfprotokoll hat (sonst `[]`, wie spenden).
- Export nennt Anfangsbestände ohne Betrag und Konten nur mit Kennung und Kürzel: Beträge, Namen und IBAN-Ziffern gehören dem Verein.
- Die 50-Konten-Grenze prüft Go in derselben Transaktion (`_txlock=immediate`), nicht per Trigger.
