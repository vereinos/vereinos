# Finanzen F1a: Modul-Gerüst, Einstellungen, Geschäftsjahre, Konten mit Anfangsbestand

## Ziel
Der Kassenwart führt das Kassenbuch heute in Excel. Für VereinOS fehlt dafür noch das Modul. Mit diesem Job gibt es `finanzen` („Vereinskasse“, Konzept `docs/konzept-finanzen.md`, Job F1a) als eigenen Container. Er enthält Einstellungen, Geschäftsjahre als Kalenderjahre, Konten (Girokonto, Barkasse mit Modus) mit Vorgabe-Bereich und Anfangsbestand zum 1.1. sowie die Pflicht-Endpunkte. Darauf bauen Kategorien (F1a-ii) und Buchen (F1b-i) auf. Eine Oberfläche gibt es erst mit F2a.

## Umfang
- **`modules/finanzen/`** nach dem Muster `modules/spenden` (S1a). Dazu gehören `module.json`, `Dockerfile` (Go-Build, `scratch`, Nutzer 65532, `/data`, SBOM/LICENSE-3RD-PARTY), `Dockerfile.inputs` und `Dockerfile.dockerignore` (mit `sdk/vosauth` und `sdk/vosdatakey`), `NOTICE` und `README.md` („noch ohne Oberfläche“).
  - `cmd/finanzen` liest `FINANZEN_ADDR`, `FINANZEN_DATA`, `VOS_CORE_URL` und `VOS_DATA_KEY_FILE`, meldet sich über OIDC an, setzt Zeitlimits und beendet sich sauber bei SIGTERM.
  - `internal/session` wird aus `spenden` kopiert, weil Module einander nicht importieren.
  - Dazu kommen `internal/coredir` (nur Rollen), `internal/fakecore`, `internal/store`, `internal/retention` und `internal/api`.
- **`packaging/unreleased-modules`:** Eintrag `finanzen`. `module-images.json` bleibt unverändert.
- **Manifest:**
  - Felder: `version` `2026.11.1`, Name „Vereinskasse“/„Club treasury“, `image` `codeberg.org/oerm/vereinos-finanzen`, `ingress` 8080 `/`, `database` sqlite, 64 MB, CPU 0.5, `egress` false, `data_key` true. Ohne `group`, `ledger`, `setup` und `notifications`.
  - **`permissions`: nur `core.roles.read`** (Prüfung von `notify_role`). Annahme zur Datensparsamkeit: Alle vier Kern-Berechtigungen gibt es im Kern. Was F1a nicht braucht, kommt mit dem Job, der es nutzt:
    - `core.notifications.send` mit F1b-ii (Monatsanker)
    - `core.departments.read` mit F1a-ii (Kostenstellen) bzw. F3b (Abteilungskasse)
    - die Personen-Berechtigung mit F3b (dort klären, ob `core.members.read` oder `core.register.read`)

    Das Modul ist unveröffentlicht, deshalb braucht eine spätere Ergänzung keine neue Zustimmung.
  - `rights` mit `right_names` (de/en): `finanzen.lesen`, `.buchen`, `.bestaetigen`, `.abschliessen`, `.pruefen`, `.einrichten`. Jedes setzt `finanzen.lesen` voraus (`right_requires`). `finanzen.teilkasse` kommt mit F3b. `guest_rights` bleibt leer.
  - `role_hints`:
    - `kassenwart`: `lesen`, `buchen`, `abschliessen`, `einrichten`
    - `kassenpruefer`: `lesen`, `pruefen`
    - `vorstand`: `lesen`, `bestaetigen`

    `lesen` steht in jedem Vorschlag, weil `right_requires` es verlangt.
- **Datenschlüssel** wie bei `spenden/internal/store/keys.go`. Beim ersten Start wird `settings.key_check` = `Check("finanzen key check v1", …)` geschrieben. Der Zustand ist danach `ok`, `key_unavailable` oder `key_changed`. Zusätzlich wird `restored_at` mit `restore_ack` verglichen (`restore_pending`). Sperren gibt es erst ab F1b-ii.
- **Store** (SQLite, eigene Migrationstabelle, Migration 0001). Alle Tabellen sind `STRICT`, IDs UUIDv4, Datum ISO, Beträge Cent `INTEGER`, nur EUR.
  - `settings` (id=1): `notify_role?` (Vorgabe `vorstand`), `small_business` (Vorgabe 1), `key_check`, `restore_ack?`, `created_at`, `updated_by_sub?`, `updated_at?`
  - `fiscal_years`: `year` PK, `state` (`OPEN`|`CLOSED`, in F1a nur `OPEN`), `opened_at`, `opened_by_sub?`
  - `accounts`: `id`, `code` UNIQUE, `name` 1–60, `kind` (`BANK`|`CASH`), `cash_mode` (`LEDGER`|`OPEN_TILL`, Pflicht bei `CASH`, NULL bei `BANK`, per CHECK), `default_area?` (`IDEELL`|`VV`|`ZB`|`WGB`), `iban_last4?` (4 Ziffern), `active`, `created_by_sub?`, `created_at`
  - `opening_balances`: `account_id`, `year`, `amount_cents`, `source` (`MANUAL`; `CARRIED`/`IMPORT` sind im CHECK schon erlaubt), `set_by_sub?`, `set_at`, PK(account_id, year)
  - `audit_log`: `id`, `at`, `sub?`, `action` (`SETTINGS_CHANGED`, `YEAR_OPENED`, `ACCOUNT_CHANGED`, `OPENING_SET`), `object_id`, `detail` (`CREATED`/`UPDATED`/`DEACTIVATED`/`REACTIVATED`, ohne Texte, Beträge und Namen). Trigger verhindern UPDATE und ein DELETE vor Ablauf von 10 Jahren.
  - Spalten späterer Jobs (`template`, `four_eyes`, `default_category_id`, `department_id`, `reopen_count` …) kommen mit deren Migrationen.
- **`internal/retention`:** Konstanten und reine Funktionen für alle Fristen aus Konzept Abschnitt 4 und 7:
  - Buchungen, Zählungen, Abschluss und Prüfvermerk: 31.12. + 10 Jahre
  - `audit_log`: 10 Jahre
  - Kontoauszugsfelder: 90 Tage nach Erledigung, höchstens 12 Monate nach Import
  - `approvals` und `ledger_inbox` `IGNORED`: 1 Jahr
  - Entwürfe: bar Tagesende, sonst 10 Tage

  `retain_until` ist inklusiv, Zeitzone Europe/Berlin (`time/tzdata`).
- **API** (JSON, Fehler `{"error":"<code>"}`, Body ≤ 64 KiB, gleiche Origin für schreibende Anfragen):
  - `GET /api/settings` braucht `.lesen`, `PUT` braucht `.einrichten`. Die Antwort enthält `key_state` und `restore_pending`. `notify_role` wird gegen `GET /api/v1/module/roles` geprüft.
  - `GET /api/years` braucht `.lesen`, `POST /api/years` `{year}` braucht `.einrichten`.
  - `GET /api/accounts?year=YYYY` braucht `.lesen` und liefert die Konten samt Anfangsbestand des Jahres. `POST /api/accounts` und `PATCH /api/accounts/{id}` brauchen `.einrichten`. Änderbar sind nur `name`, `default_area`, `cash_mode`, `iban_last4` und `active`.
  - `PUT /api/accounts/{id}/opening/{year}` `{amount_cents}` braucht `.einrichten`.
- **Pflicht-Endpunkte:** `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`).
  - `member`: Es gibt keine Daten.
  - `account`: `export` liefert die eigenen `*_by_sub`-Bezüge und `audit_log`-Zeilen. `erase` leert die `*_by_sub`-Spalten außerhalb von `audit_log`; `retained` ist `["audit_log"]`.
  - `records`: alle Datenarten aus F1a, die angekündigten Fristen aus `internal/retention`, Empfänger Finanzamt (auf Anforderung) und Mitgliederversammlung (Kassenbericht ohne Personen). Keine Drittlandübermittlung. Maßnahmen: Prüfprotokoll mit Unveränderlichkeits-Trigger und Datenschlüssel.
- **Doku:** `docs/datenschutz/finanzen.md` (Datenarten, Zweck, Rechtsgrundlage, Frist) und die README des Moduls.

## Nicht im Umfang
Kategorien, Vorlagen, Kostenstellen (F1a-ii), Buchungen und Belegnummern (F1b-i), Restore-Sperre und Fristlauf (F1b-ii), Benachrichtigungen, Einrichtungs-Assistent (`provides.setup`), Oberfläche und i18n-Dateien (F2a), Jahresabschluss (F4a), Teilkassen (F3b). Keine Änderung an `web/`, `modules/spenden`, `modules/beitraege` oder am Kern; parallel läuft S4a in `web/spenden`.

## Prüfpunkt R1 (Mensch hakt vor dem Merge ab)
- [ ] **R1-a:** Das Geschäftsjahr ist das Kalenderjahr (E9). Das erste Jahr liegt zwischen 2000 und dem laufenden Jahr. Jedes weitere ist genau `MAX(year)+1` und höchstens laufendes Jahr + 1, damit keine Lücken entstehen. Jahre werden nie gelöscht. „Heute“ ist das Datum in Europe/Berlin.
- [ ] **R1-b:** Es werden genau vier Bereiche erfasst: `IDEELL`, `VV`, `ZB`, `WGB`. Andere Werte ergeben `400 invalid`. Der Vorgabe-Bereich ist nur ein Vorschlag; Pflicht wird der Bereich je Position mit F1b-i (E8).
- [ ] **R1-c:** Ein Konto ist `BANK` oder `CASH`. Eine Barkasse hat immer einen Modus (`LEDGER` oder `OPEN_TILL`). `code` (`^[A-Z][A-Z0-9]{0,4}$`, Präfix der Belegnummer) und `kind` sind nach der Anlage unveränderlich. Konten werden nie gelöscht, nur deaktiviert. Höchstens 50 Konten.
- [ ] **R1-d:** Der Anfangsbestand gilt je Konto und offenem Jahr zum 1.1. (Bestand laut Kontoauszug bzw. Zählung vom 31.12.). Eine Barkasse darf nicht negativ sein, ein Girokonto schon. |Betrag| ≤ 100.000.000.000 Cent. Jede Änderung schreibt `OPENING_SET`.
- [ ] **R1-e:** Aufgezeichnet wird als Einnahmen-Überschuss-Rechnung, ohne Bilanz und ohne USt-Felder (Kleinunternehmer, `small_business` Vorgabe ja). Die README nennt § 63 Abs. 3 AO und den Hinweis „Buchführungspflicht nach § 141 AO erst über dessen Grenzen – Steuerberatung fragen“.
- [ ] **R1-f:** Die Aufbewahrung beträgt einheitlich 10 Jahre ab Jahresende (E4). Die Werte stehen nur als Konstante in `internal/retention`.

## Akzeptanzkriterien
1. `./scripts/check` ist grün: Das Manifest ist gültig (Felder wie oben), `finanzen` steht in `packaging/unreleased-modules`, die Packaging-Tests laufen durch. Ein Test in `cmd/finanzen` prüft, dass nur die Standardbibliothek, `modernc.org/sqlite`, `sdk/vosauth` und `sdk/vosdatakey` importiert werden. Es gibt keine neue Abhängigkeit in `go.mod`.
2. Image-Test (nur mit `VOS_FINANZEN_IMAGE_TEST=1`): Das Image baut, startet read-only als 65532, und `/vos/health` antwortet.
3. Store-Test: Eine leere Datenbank bekommt das Schema, ein zweiter Start ändert nichts, alle Tabellen sind `STRICT`. Die CHECKs für `kind`/`cash_mode`/`default_area` greifen. UPDATE oder DELETE auf `audit_log` vor 10 Jahren scheitert.
4. Datenschlüssel (Tabellentest mit `vosdatakey.New`): Ohne Datei ist der Zustand `key_unavailable`. Beim ersten Start wird `key_check` geschrieben und der Zustand ist `ok`. Ein anderer Schlüssel ergibt `key_changed`. Ist `restored_at` neuer als `restore_ack`, ergibt das `restore_pending: true`.
5. Rollen-Tabellentest über jede `/api`-Route: ohne Sitzung 401, ohne Recht 403, mit Recht 2xx (z. B. `kassenpruefer` darf lesen, aber nicht einrichten). Eine fremde `Origin` ergibt 403, ein Body über 64 KiB 413.
6. Einstellungen: Ohne Einträge liefern sie die Vorgaben (`vorstand`, `small_business` true). Ein ungültiger `PUT` ergibt `400 invalid` und ändert nichts. Eine unbekannte Rolle ergibt `422 unknown_role`. Ist der Kern nicht erreichbar, ergibt das `503 core_unavailable`. Jede Änderung schreibt `SETTINGS_CHANGED`.
7. Geschäftsjahre (Tabellentest mit injizierbarer Uhr) decken R1-a ab. Erlaubt sind erstes Jahr = Vorjahr und erstes Jahr = laufendes Jahr. Abgelehnt werden ein Jahr in der Zukunft, eine Lücke, ein doppeltes Jahr (`409 year_exists`) und ein Jahr vor 2000.
8. Konten (Tabellentest) decken R1-c ab:
   - `400 invalid` bei ungültigem `code`, bei `CASH` ohne Modus, bei `BANK` mit Modus, bei ungültigem Namen (Steuerzeichen, über 60 Zeichen) und bei ungültigem `iban_last4`.
   - `409 code_exists` bei doppeltem `code`, `409 too_many_accounts` ab Konto 51.
   - Ein `PATCH` auf `code` oder `kind` ergibt `400 invalid`. Deaktivieren und Reaktivieren schreiben `ACCOUNT_CHANGED`.
9. Anfangsbestand (Tabellentest) deckt R1-d ab:
   - Ein negativer Betrag bei `CASH` ergibt `400 invalid`.
   - Ein unbekanntes oder nicht geöffnetes Jahr ergibt `404 year_not_found`.
   - Das Setzen ist idempotent. `GET /api/accounts?year=` liefert den Betrag bzw. `null`.
10. `internal/retention`: Tabellentests decken alle Konstanten ab, `retain_until` inklusiv, Jahresgrenzen, den 29.02. und die Zeitzone Europe/Berlin um Mitternacht.
11. `conformtest.Run` ist grün mit `RequireRecordsV2`. Export und Erase für `account` verhalten sich wie im Umfang beschrieben. `/vos/records` nennt jede Datenart, und `docs/datenschutz/finanzen.md` führt dieselben Datenarten mit Zweck und Frist.
12. Log-Test über Schreiben, Export und Löschung: Die Logs enthalten keine Subjects, Rollennamen, Kontonamen, Beträge und keine `iban_last4`.

## Sicherheit & Datenschutz
- **Rechte:** Rechte kommen nur aus dem ID-Token des Kerns. Das Modul spricht nur über die Kern-API; es gibt keinen Import aus `core/internal` oder anderen Modulen.
- **Personenbezug in F1a:** nur Subjects in `*_by_sub` und `audit_log` (lit. f, Nachvollziehbarkeit, 10 Jahre). Konten, Bestände und `iban_last4` gehören dem Verein. Gespeichert werden keine Namen, keine vollständige IBAN und keine Mitgliedsdaten.
- **Rollenverzeichnis:** Das Modul liest es nur zur Prüfung von `notify_role` und speichert und loggt nichts daraus.
- **Härtung:** read-only, rootless, kein Egress. `data_key` wird nur über den Kern installiert.

## Vorbild
Technisch `modules/spenden` S1a (Gerüst, `keys.go`, Audit-Trigger, `retention`, conformtest) und `modules/beitraege` B1a. Fachlich OpenJVerein (Konten mit Anfangsbestand je Geschäftsjahr, Buchungsarten mit Steuerbereich).

## Später
- F1a-ii: Kategorien, Vorlagen, `default_category_id`, Kostenstellen, `core.departments.read`
- F1b-i: Anfangsbestand und `cash_mode` sperren, sobald das Jahr bzw. das Konto Buchungen hat
- F1b-ii: Restore-Sperre, Fristlauf, `core.notifications.send`
- F2a: `provides.setup` mit Assistent, Vorgabe für das erste Jahr (Vorjahr bis 31.03.)
- F3b: `finanzen.teilkasse`, Personen-Berechtigung
- F4a: `CLOSED`, `CARRIED`
