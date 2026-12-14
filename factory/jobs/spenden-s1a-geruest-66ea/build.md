## Runde 1
Status: FERTIG (mit Hinweis: Merge mit main nach X1a nötig, siehe unten)
Commits: 912176cf spenden: module skeleton with settings and exemption notices (S1a)
Geändert:
- `modules/spenden/module.json` – Manifest wie in der Spec (2026.11.1, Rechte, `right_requires`, `role_hints` kassenwart/vorstand/spenden-lesen, eine Benachrichtigungsart `spenden.exemption`, `data_key`, egress false).
- `modules/spenden/{Dockerfile,Dockerfile.inputs,Dockerfile.dockerignore,NOTICE,README.md}` – Image nach dem B1a-Muster (ohne Web-Stufe), README mit API, Lauf, Datenschlüssel, Betrieb.
- `modules/spenden/cmd/spenden` – Start (`SPENDEN_ADDR`/`SPENDEN_DATA`, OIDC, Zeitlimits, SIGTERM, täglicher Lauf), Tests für Konfiguration, Secret, Import-Regel (Std-Lib, sqlite, vosauth, vosdatakey) und Image-Test (`VOS_SPENDEN_IMAGE_TEST=1`).
- `internal/session` – Kopie aus beitraege, Cookie `__Host-spenden`.
- `internal/notify` – nach chat/notify, aber synchron mit Rückgabe des Status (nötig, damit `notice_key` nur nach 2xx gesetzt wird), Empfänger `{"role": …}`, fester Schlüssel.
- `internal/coredir` – nur `RoleKnown` über `GET /api/v1/module/roles`, bei Bedarf, ohne Zwischenspeicher; Namen/Inhaber werden beim Dekodieren verworfen.
- `internal/fakecore` – JWKS, Token, Rollenverzeichnis, Benachrichtigungs-Endpunkt (zeichnet auf, Status einstellbar).
- `internal/exemption` – reine Funktionen `ValidUntil`, `Status`, `Allow`/`ErrExemptionExpired`, `Today` (Europe/Berlin mit `time/tzdata`), `AddMonths` (Monatsende-Regel); Konstanten `NoticeYears`, `FeststellungYears`, `WarnMonths`.
- `internal/retention` – Konstanten und Funktionen für R13-a…e inkl. `AuditPurgeBefore`.
- `internal/store` – Migration 0001 (`settings`, `exemptions`, `audit`, alle STRICT), Audit-Trigger (UPDATE nie, DELETE nicht vor 2 Jahren, aus `retention.AuditYears` erzeugt), Schlüsselzustand, Restore-Markierung, Einstellungen, Bescheide, Auskunft/Löschung Konto, `PurgeAudit`, `notice_key`.
- `internal/daily` – täglicher Lauf (Bescheid-Status → Benachrichtigung, Audit-Fristlauf), Log nur Zustand/Status/Anzahl.
- `internal/api` – `/api/settings`, `/api/exemptions[/status|/{id}]`, Pflicht-Endpunkte, `/vos/records` (v2) mit angekündigten Datenarten.
- `internal/datakey` – **Platzhalter für `sdk/vosdatakey`** (siehe Hinweise).
- `docs/datenschutz/spenden.md` – Datenarten, Zweck, Rechtsgrundlage, Frist, Fristregel, Prüfpunkte R3/R13 zum Abhaken.
- `packaging/unreleased-modules` – Eintrag `spenden` (`module-images.json` unverändert).

Prüfungen: `./scripts/check` – grün (gofmt, vet, Tests, Fuzz, Manifeste, i18n, shellcheck, web; `# skipped 0`). Der Image-Test lief zusätzlich grün (Testbinary im Go-Image gebaut, auf dem Host mit Docker ausgeführt: Image < 25 MiB, User 65532, read-only, `/vos/health` 200, Lizenztexte/SBOM mit modernc.org/sqlite).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **X1a noch nicht auf main.** Statt `sdk/vosdatakey` importiert das Modul `internal/datakey` mit genau der Schnittstelle aus der X1a-Spec (`KeySize`, `ErrKey`, `Load`, `New`, `(*Key).Check(info, text)`), gleiche Ableitung (HKDF-SHA256 ohne Salt, HMAC-SHA256, hex). Der Testvektor (`Check("spenden key check v1", "vereinos spenden key check v1")` mit Schlüssel 32×0x01 = `c1f88d1d…42b6`) ist gegen den aktuellen Stand von `sdk/vosdatakey` im X1a-Worktree nachgerechnet und identisch; ein jetzt geschriebener `key_check` bleibt also nach dem Wechsel gültig. **Nach dem Merge von X1a nötig:** Import in `cmd/spenden/main.go`, `internal/store/{store,keys,store_test}.go`, `internal/api/env_test.go` auf `codeberg.org/oerm/vereinos/sdk/vosdatakey` umstellen, `internal/datakey` löschen (Vektor in einen Store-Test übernehmen), `COPY sdk/vosdatakey ./sdk/vosdatakey` in `Dockerfile`, `sdk/vosdatakey` in `Dockerfile.inputs` und `!sdk/vosdatakey` in `Dockerfile.dockerignore` ergänzen. Das ging vorher nicht, weil `packaging/epoch_test.go` jeden Eintrag in `Dockerfile.inputs` auf der Platte erwartet.
- **R3/R13 (Prüfpunkte für den Maintainer):** Regeln in `internal/exemption/exemption.go` und `internal/retention/retention.go`, Tabellentests daneben; dieselbe Liste zum Abhaken in `docs/datenschutz/spenden.md`. Gleichstand bei `issued_on` und `created_at` entscheidet zusätzlich die ID (nur für Determinismus). `warn_from` = `valid_until` − 6 Monate mit Monatsende-Regel (2029-02-28 → 2028-08-28; 2026-12-31 → 2026-06-30).
- **Audit-Fristlauf:** löscht `date(at) < min(AuditPurgeBefore(heute Berlin), date('now','-2 years'))`, damit der Trigger (UTC-Uhr der DB) nie die Transaktion abbricht; `AuditPurgeBefore` ist per Brute-Force-Test über 8 Jahre gegen `AuditRetainUntil` geprüft (29.02.: SQLite und Go ergeben beide den 01.03.).
- **Annahmen, die die Spec offen ließ:** `club_name`, `club_address`, `tax_office` sind in der DB nullbar (die Zeile entsteht schon beim Schlüssel-Check), beim `PUT` aber Pflicht. `notify_role: null` heißt Vorgabe `vorstand`; geprüft gegen den Kern wird nur eine gesetzte Rolle. Untere Grenze für `issued_on`/`period_to`: Jahr 1900. Texte werden getrimmt; Steuerzeichen sind ungültig. `subject_kind=member` wird angenommen (leere Auskunft, nichts zu löschen), obwohl das Manifest noch kein `core.register.read` hat.
- `/vos/records` nennt die angekündigten Datenarten `donors`, `donations`, `receipts`, `simple_proofs` mit dem Zusatz „noch nicht erhoben“ und Fristen aus `internal/retention`; Empfängerkategorie `authority` (Finanzamt auf Anforderung) dort und bei `signer_name`. Dazu `role_directory` (nur Arbeitsspeicher).
- Benachrichtigungstexte (de/en) stehen im Go-Code (`internal/daily`), wie bei chat; die Oberfläche (S4a) hat noch keine i18n-Dateien.

## Nach X1a-Merge
Status: FERTIG
Commits: 7f6eb231 Merge branch 'main' into factory/spenden-s1a-geruest-66ea (ohne Konflikte); 79659245 spenden: use sdk/vosdatakey instead of the local stand-in
Geändert:
- `cmd/spenden/main.go`, `internal/store/{store,keys,store_test}.go`, `internal/api/env_test.go` – Import `codeberg.org/oerm/vereinos/sdk/vosdatakey` statt `internal/datakey`.
- `internal/datakey` gelöscht; Testvektor (`c1f88d1d…42b6`, Schlüssel 32×0x01) jetzt in `internal/store/store_test.go` (`TestKeyCheckVector`), auch gegen den beim Start geschriebenen `key_check`.
- `Dockerfile` (`COPY sdk/vosdatakey`), `Dockerfile.inputs` (`sdk/vosdatakey`), `Dockerfile.dockerignore` (`!sdk/vosdatakey`) wie bei beitraege.
- `README.md` – Hinweis auf den Platzhalter entfernt.
- Import-Allowlist-Test (`cmd/spenden/main_test.go`) erlaubte `sdk/vosdatakey` schon; unverändert.
Prüfungen: `./scripts/check` – grün (`# skipped 0`); Image-Test (AK 2) erneut grün.
Hinweise für Reviewer: keine weiteren Änderungen am Verhalten; `key_check` bleibt bitgleich.

## Runde 2
Status: FERTIG
Commits: 183fca1b spenden: refuse format characters, state encryption as future TOM
Geändert:
- `internal/api/records.go` – TOM zur Verschlüsselung nicht mehr im Präsens: erst Schlüsselprüfung beim Start (gibt es), dann „sobald es Anschriften externer Spender (ab S1b) und Doppel (ab S2a) erhebt, verschlüsselt es sie“.
- `docs/datenschutz/spenden.md` – gleiche Klarstellung („ab ihrer Erhebung … – S1a verschlüsselt noch nichts –“).
- `internal/store/settings.go` – `text()` lehnt neben Steuerzeichen auch Formatzeichen (Cf: Bidi-Overrides/-Isolates, Zero-Width, BOM, weiches Trennzeichen) ab; gilt für alle Texte von Einstellungen und Bescheiden.
- `internal/api/api_test.go`, `exemptions_test.go` – Tabellenfälle U+202E, U+200B, U+FEFF, U+2066, U+00AD, U+200D → `400 invalid`.
- `internal/exemption/exemption_test.go` – TestToday: Jahreswechsel und beide Zeitumstellungen 2026; TestStatus: `valid_until` 2026-08-31 mit Warnbeginn 2026-02-28 (Vortag ok, Stichtag und Folgetag expiring).
- `README.md` – erneuter Versuch nach Fehler erst nach 24 h oder beim nächsten Start; Formatzeichen erwähnt.
Prüfungen: ./scripts/check – grün (`# skipped 0`).
Review-Punkte:
- security 1 (TOM im Präsens) – behoben.
- security 2 (Cf-Zeichen) – behoben, mit Tabellentest.
- code 1 (TestToday Jahreswechsel/Zeitumstellung) – behoben.
- code 2 (Status-Fall Warnbeginn am Monatsende) – behoben.
- code 3 (Wiederholung erst nach 24 h) – hingenommen wie empfohlen, im README erwähnt.
- code 4 (DonorRetainUntil ignoriert createdOn mit Zuwendungen) – kein Handlungsbedarf, entspricht R13-d.
Hinweise für Reviewer: kein geändertes Verhalten außer den zusätzlich abgelehnten Formatzeichen.
