# Spenden S1a: Modul-Gerüst, Einstellungen, Bescheide mit Fristregel

## Ziel
Bisher merkt niemand rechtzeitig, wenn der Freistellungsbescheid des Vereins zu alt ist. Wer dann eine Zuwendungsbestätigung ausstellt, haftet nach § 10b Abs. 4 EStG. Mit diesem Job gibt es das Modul `spenden` als eigenen Container (Konzept `docs/konzept-spenden.md`, Zeile S1a): Vereinsdaten, Bescheide, die taggenaue Fristregel nach § 63 Abs. 5 AO mit Benachrichtigung, die Fristen für alle späteren Belege an einer Stelle und die Pflicht-Endpunkte. Spender und Zuwendungen kommen mit S1b dazu.

## Umfang
- **`modules/spenden/`** nach dem Muster `modules/beitraege` (B1a): `module.json`, `Dockerfile` (Go-Build, `scratch`, Nutzer 65532, `/data`, SBOM/LICENSE-3RD-PARTY), `Dockerfile.inputs`, `Dockerfile.dockerignore`, `NOTICE`, `README.md` („noch ohne Oberfläche“). Dazu `cmd/spenden` (`SPENDEN_ADDR`/`SPENDEN_DATA`, `VOS_CORE_URL`, OIDC, Zeitlimits, SIGTERM). `internal/session` und `internal/notify` werden aus beitraege/chat kopiert, weil Module einander nicht importieren. Außerdem `internal/coredir` (nur Rollen) und `internal/fakecore`.
- **`packaging/unreleased-modules`:** Eintrag `spenden`. `module-images.json` bleibt unverändert.
- **Manifest:** `version` 2026.11.1, Name „Spenden“/„Donations“, `image` `codeberg.org/oerm/vereinos-spenden`, `ingress` 8080 `/`, `database` sqlite, 64 MB, CPU 0.5, `egress` false, `data_key` true.
  - `permissions`: `core.roles.read`, `core.notifications.send`
  - `rights` mit `right_names` (de/en): `spenden.lesen`, `.verwalten`, `.bestaetigen`, `.einrichten`. Alle setzen `.lesen` voraus (`right_requires`).
  - `role_hints`: `kassenwart` (alle vier), `vorstand` (`lesen`, `einrichten`), `spenden-lesen` (nur `lesen`)
  - `notifications`: genau eine Art, `spenden.exemption` mit dem Namen „Freistellungsbescheid läuft ab“/„Tax exemption notice expires“
  - **Annahme:** `core.register.read` kommt erst mit S1b, wenn Spender erfasst werden (Datensparsamkeit, wie B1a). `provides.setup` kommt mit S4b. `spenden.verwalten` und `.bestaetigen` haben noch keine Route.
- **Datenschlüssel:** `codeberg.org/oerm/vereinos/sdk/vosdatakey` (X1a) mit `Load(path) (*Key, error)` für `VOS_DATA_KEY_FILE` und `(*Key).Check(info, text string) string` mit eigener Info `"spenden key check v1"` (Konstante). `Derive`/`Seal`/`Open` braucht S1a noch nicht. `sdk/vosdatakey` gehört in `Dockerfile` und `Dockerfile.inputs`, wie bei beitraege. Beim ersten Start wird `settings.key_check` geschrieben. Danach ist der Zustand `ok`, `key_unavailable` oder `key_changed`, wie `beitraege/internal/store/keys.go`, und `GET /api/settings` liefert ihn als `key_state` mit. `restored_at` wird gelesen und mit `restore_ack` (Spalte, noch NULL) verglichen; das Ergebnis steht als `restore_pending` in derselben Antwort. Sperren gibt es erst ab S2a. Ist X1a noch nicht gemergt, wird gegen genau diese Schnittstelle programmiert (`factory/jobs/sdk-x1a-vosdatakey-3450/spec.md`), beim Merge mit main gegebenenfalls angepasst.
- **`internal/store`:** SQLite mit eigener Migrationstabelle, Migration 0001. Alle Tabellen sind `STRICT`, IDs UUIDv4, Datum ISO.
  - `settings` (id=1): `club_name` 1–200, `club_address` JSON (`street`, `postcode`, `city`, je 1–100), `tax_office` 1–100, `tax_number?` ≤ 30, `signer_name?` 1–100, `notify_role?` (Vorgabe `vorstand`), `notice_key?` (zuletzt gesendete Benachrichtigung), `key_check`, `restore_ack?`, `updated_by_sub?`
  - `exemptions`: `id`, `kind` FREISTELLUNG|ANLAGE_KST|FESTSTELLUNG_60A, `office` 1–100, `issued_on`, `period_to?` (Jahr, nicht nach dem Jahr von `issued_on`), `purposes` JSON (1–20 Texte, je 1–200 Zeichen), `created_by_sub?`, `created_at`
  - `audit`: `id`, `at`, `sub?`, `action` (jetzt nur `EXEMPTION_CHANGED`, `SETTINGS_CHANGED`), `object_id`, `detail` (CREATED|DELETED|…, ohne Inhalte). Trigger verhindern UPDATE und ein DELETE vor Ablauf von 2 Jahren.
- **`internal/exemption`** (reine Funktionen, Zeitzone Europe/Berlin über `time/tzdata`): `ValidUntil(list) (date, basisID, ok)` und `Status(list, today)` mit den Zuständen `missing`, `ok`, `expiring`, `expired`. Dazu `Allow(list, today) error`, das `ErrExemptionExpired` liefert. S2a ruft es auf und antwortet dann `409 exemption_expired`. Regeln siehe „Prüfpunkte R3/R13“.
- **`internal/retention`:** Konstanten und reine Funktionen für alle Fristen des Konzepts (Abschnitt 6/10), schon jetzt mit Tests, damit R13 an einer Stelle geprüft wird. S1b und S2a nutzen sie.
- **API** (JSON, Fehler `{"error":"<code>"}`, Body ≤ 64 KiB, gleiche Origin für schreibende Anfragen):
  - `GET /api/settings` braucht `.lesen`, `PUT` braucht `.einrichten`. `notify_role` wird gegen `GET /api/v1/module/roles` geprüft.
  - `GET /api/exemptions` (neueste zuerst) und `GET /api/exemptions/status` mit `.lesen`
  - `POST /api/exemptions` und `DELETE /api/exemptions/{id}` mit `.einrichten`. DELETE ist für Erfassungsfehler gedacht; ab S2a gibt es `409 in_use`, wenn eine Bestätigung den Bescheid nutzt.
- **Täglicher Lauf** (beim Start und dann alle 24 h):
  - Er prüft den Bescheid-Status. Bei `expiring` oder `expired` sendet er `spenden.exemption` an `{"role": notify_role}` mit dem Schlüssel `spenden-exemption-<status>-<valid_until>`. Gesendet wird nur, wenn sich der Schlüssel von `notice_key` unterscheidet; nach `202` wird `notice_key` gespeichert.
  - Er löscht `audit`-Einträge, die älter als 2 Jahre sind.
  - Im Log stehen nur Anzahlen und Statuscodes.
- **Pflicht-Endpunkte** `/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`).
  - `member`: Es gibt noch keine Daten, `export` ist leer und `erase` hat nichts zu löschen.
  - `account`: `export` liefert die angelegten Bescheide (ID, Art, Datum), `updated_by_sub` der Einstellungen und die eigenen `audit`-Zeilen. `erase` leert `created_by_sub` und `updated_by_sub`. `audit.sub` bleibt bis zum Ablauf der 2 Jahre, dann ist `retained` `["audit"]`, wie in beitraege.
  - `records` nennt alle Datenarten aus S1a sowie die Fristen aus `internal/retention` für die angekündigten Datenarten. Empfänger: Finanzamt (auf Anforderung). Keine Drittlandübermittlung. Maßnahme: Verschlüsselung.
- **Doku:** `docs/datenschutz/spenden.md` (Datenarten, Zweck, Rechtsgrundlage, Frist, Fristregel des Bescheids) und die README des Moduls.

## Nicht im Umfang
Spender, Zuwendungen, Fristlauf für Belege (S1b), CSV-Import (S1c), Bestätigungen, Nummernkreis, Doppel, Restore-Sperre, `machine_receipts`, `next_number_floor`, `backup_confirmed_at` (S2a), Kopplungsschlüssel (S6), Oberfläche, Einrichtungs-Assistent, i18n-Dateien der Oberfläche (S4a/S4b), Mail.

## Prüfpunkte R3/R13 (Mensch hakt vor dem Merge ab)
- [ ] **R3-a:** Gibt es mindestens einen Bescheid `FREISTELLUNG` oder `ANLAGE_KST`, gilt nur der neueste davon (nach `issued_on`, bei Gleichstand nach `created_at`). Er gilt bis einschließlich `issued_on` + 5 Jahre am selben Kalendertag. Beispiele: 2021-03-15 → letzter gültiger Tag 2026-03-15, ab 2026-03-16 abgelaufen.
- [ ] **R3-b:** Fehlt dieser Tag (29.02.), zählt der letzte Tag des Monats (§ 188 Abs. 3 BGB analog, die vorsichtige Lesart): 2024-02-29 → 2029-02-28.
- [ ] **R3-c:** Ein `FESTSTELLUNG_60A` gilt **nur**, wenn es keinen Bescheid `FREISTELLUNG` oder `ANLAGE_KST` gibt, auch keinen abgelaufenen. Er gilt bis zum 31.12. des dritten Kalenderjahres nach dem Jahr von `issued_on`: 2023-05-10 → 2026-12-31. Gibt es mehrere, gilt der neueste.
- [ ] **R3-d:** Eine abgelaufene Freistellung neben einer jüngeren Feststellung ergibt `expired`; die Feststellung lebt dann nicht wieder auf.
- [ ] **R3-e:** `expiring` gilt ab `valid_until` − 6 Monate (gleiche Monatsende-Regel) bis einschließlich `valid_until`. Ohne Bescheid ist der Zustand `missing`, und Bestätigen ist ebenfalls gesperrt.
- [ ] **R3-f:** „Heute“ ist das Datum in Europe/Berlin. `issued_on` in der Zukunft wird abgelehnt (`400 invalid`).
- [ ] **R13-a:** `retain_until` ist inklusiv. Der Fristlauf löscht erst, wenn `retain_until` < heute.
- [ ] **R13-b:** Doppel und vereinfachter Nachweis: 31.12. des Ausstellungsjahres + 10 Jahre (E3). Ausgestellt 2026-12-31 → 2036-12-31.
- [ ] **R13-c:** Zuwendung ohne Bestätigung: 31.12. des Eingangsjahres + 8 Jahre (2027-01-02 → 2035-12-31). Eine bestätigte Zuwendung bekommt das Maximum aus diesem Wert und dem Wert ihres Doppels.
- [ ] **R13-d:** Externer Spender ohne Zuwendung: Erfassung + 1 Jahr, taggenau (2028-02-29 → 2029-02-28). Mit Zuwendungen gilt das Maximum über seine Zuwendungen.
- [ ] **R13-e:** `audit`: 2 Jahre ab Eintrag. Ändert die Prüfung eine Frist, wird nur die jeweilige Konstante in `internal/retention` geändert; `/vos/records` liest sie von dort.

## Akzeptanzkriterien
1. `./scripts/check` ist grün: Manifest gültig (Felder wie oben), `spenden` steht in `packaging/unreleased-modules`, die Packaging-Tests laufen durch, ebenso gofmt und vet. Ein Test in `cmd/spenden` prüft, dass nur die Standardbibliothek, `modernc.org/sqlite`, `sdk/vosauth` und `sdk/vosdatakey` importiert werden.
2. Image-Test (nur mit `VOS_SPENDEN_IMAGE_TEST=1`): Das Image baut, startet read-only als 65532, und `/vos/health` antwortet.
3. Store-Test: Eine leere Datenbank bekommt das Schema, ein zweiter Start ändert nichts, alle Tabellen sind `STRICT`. UPDATE oder DELETE auf `audit` vor 2 Jahren scheitert; der Lauf löscht ältere Einträge.
4. Datenschlüssel (Tabellentest, Schlüssel über `vosdatakey.New`): Ohne Datei oder bei `ErrKey` ist der Zustand `key_unavailable`. Beim ersten Start mit Schlüssel wird `key_check` = `Check("spenden key check v1", …)` geschrieben und der Zustand ist `ok`. Ein anderer Schlüssel ergibt `key_changed`. Ist `restored_at` gesetzt oder unlesbar und neuer als `restore_ack`, ergibt das `restore_pending: true`.
5. Rollen-Tabellentest über jede `/api`-Route: ohne Sitzung 401, ohne Recht 403, mit Recht 2xx. Fremde `Origin` ergibt 403, ein Body über 64 KiB 413.
6. `GET /api/settings` liefert ohne Einträge die Vorgaben (`notify_role` = `vorstand`). Ein ungültiger `PUT` (Tabellentest je Feld) ergibt `400 invalid` und ändert nichts. Eine unbekannte Rolle ergibt `422 unknown_role`. Ist der Kern nicht erreichbar, ergibt das `503 core_unavailable`. Jede Änderung schreibt `SETTINGS_CHANGED`.
7. Bescheide: Für ungültige Felder gilt ein Tabellentest (Art, Amt, Datum in der Zukunft, `period_to`, `purposes`), Ergebnis `400 invalid`. `POST` und `DELETE` schreiben `EXEMPTION_CHANGED` ohne Inhalte. Eine unbekannte ID beim `DELETE` ergibt 404.
8. Fristregel: Tabellentests in `internal/exemption` decken R3-a bis R3-f ab, jeweils mit Vortag, Stichtag und Folgetag, Schaltjahr, Feststellung neben Freistellung, nur Feststellung, mehrere Freistellungen und ohne Bescheid. `Allow` liefert für `expired` und `missing` `ErrExemptionExpired`.
9. `GET /api/exemptions/status` liefert `state`, `valid_until`, `basis_id` und `warn_from` für ein festes „heute“ (injizierbare Uhr), passend zu den Fällen aus AK 8.
10. Benachrichtigung (gegen fakecore):
    - Bei `expiring` geht genau ein Aufruf mit `kind` `spenden.exemption`, `to.role` = `notify_role` und dem Schlüssel ohne Personendaten raus.
    - Ein zweiter Lauf sendet nichts. Der Wechsel zu `expired` sendet einmal mit `importance` `high`.
    - Antwortet der Kern mit 5xx, wird `notice_key` nicht gesetzt.
11. `internal/retention`: Tabellentests decken R13-a bis R13-e ab, darunter Jahresgrenzen und der 29.02.
12. `conformtest.Run` ist grün mit `RequireRecordsV2`. Export und Erase für `account` verhalten sich wie im Umfang beschrieben. `/vos/records` nennt jede Datenart, und `docs/datenschutz/spenden.md` führt dieselben Datenarten mit Zweck und Frist. Ein Log-Test bei Schreiben, Lauf, Export und Löschung findet keine Subjects, Rollennamen, Steuernummer, Unterzeichner und keinen Vereinsnamen.

## Sicherheit & Datenschutz
- **Rechte:** Die Rechte kommen nur aus dem ID-Token des Kerns, nichts steht in `guest_rights`. Das Modul spricht nur über die Kern-API (Basic-Auth); es gibt keinen Import aus `core/internal` oder anderen Modulen.
- **Personenbezug in S1a:** Nur `signer_name` (lit. c, Pflichtangabe der Bestätigung; gilt bis zur Änderung) und die Subjects in `created_by_sub`, `updated_by_sub` und `audit` (lit. f, 2 Jahre). Vereinsname, Anschrift, Steuernummer und Bescheide gehören dem Verein. Gespeichert werden keine Steuer-ID, keine E-Mail-Adressen und keine Mitgliedsnamen.
- **Rollenverzeichnis:** Das Modul liest es nur zur Prüfung von `notify_role`. Die Pseudonyme der Inhaber werden nicht gespeichert und nicht geloggt.
- **Benachrichtigungen** sind nur ein Hinweis. Die Sperre kommt aus `Allow` (ab S2a).
- **Härtung:** read-only, rootless, kein Egress. `data_key` wird nur über den Kern installiert.

## Vorbild
Technisch `modules/beitraege` (B1a-Gerüst, `keys.go`, Audit-Trigger, conformtest), `modules/chat/internal/notify`. Fachlich übernimmt das Modul aus OpenJVerein (Spendenbescheinigungen) die Trennung von Vereinsdaten bzw. Bescheid und Bestätigung: Die Bestätigung verweist auf den Bescheid.

## Später
S1b: Spender, Geldspenden, `core.register.read`, Fristlauf für Belege. S2a: `409 exemption_expired` beim Ausstellen, `409 in_use` beim Löschen eines Bescheids, Restore-Sperre, Häkchen Kern-Backup. S4a/S4b: Oberfläche mit Hinweis „Bescheid läuft ab“ und Einrichtungs-Assistent. K-B: Vereinsdaten aus dem Kern.
