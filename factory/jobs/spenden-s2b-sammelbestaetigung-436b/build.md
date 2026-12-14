## Runde 1
Status: FERTIG (mit einem offenen Punkt, der auf K-A wartet: `core.register.address` im Manifest, siehe unten)
Commits: c7c05fc8 spenden: collective receipts, runs, prints, revocation, simple proofs
(Vorher `git merge main`: Fast-Forward auf 200d28d4, S2a ist drin.)

Geändert:
- `internal/store/migrations/0005_s2b.sql` – neu: `simple_proofs` (Trigger: keine Änderung außer `issued_by_sub` leeren und `retain_until` verlängern, kein frühes DELETE), `receipt_prints` (nur INSERT, DELETE erst nach der Frist der Bestätigung; Rückfüllung aller vorhandenen Bestätigungen mit `created_at`), `UNIQUE INDEX receipts_replaces_id`, Trigger `simple_proofs_receipted`/`receipt_items_proven` (gegenseitiger Ausschluss auch in der DB). Zusätzlich: `audit` wird kopiert, damit `detail` Ziffern erlaubt (für die Anzahl bei `ADDRESS_READ_CORE`; der alte CHECK `[A-Z_]` ließ keine Zahl zu); `audit_immutable` wird neu angelegt, `audit_retained` legt `ensureAuditTrigger` beim Start wieder an.
- `internal/store/receipts.go` – `prepare` mit Auswahl nach Spender und Jahr (`PrepareCollective`, `IssueInput.Year`, `Kind ""` = Einzel bei genau einer, sonst Sammel), `issuer` als eigene Prüfung (`CheckIssuer` für den Lauf), `ErrAlreadyProven`, Sammel nur innerhalb eines Jahres, Ersatz-Prüfung (`CheckReplacement`: `ErrReplaceInvalid`, `ErrAlreadyReplaced`), `IssueInput.Printed` → `receipt_prints`, `Numbered.ReplacesIssuedOn`/`Nonce`, `readFloors`, Purge löscht `receipt_prints` vor den Bestätigungen.
- `internal/store/revoke.go` (neu) – `RevokeReceipt`, `PrintReceipts` (1–50, alles oder nichts, Original/Zweitschrift aus `receipt_prints`), `AddressesRead`.
- `internal/store/proofs.go` (neu) – `CheckProof`, `PrepareProof`, `IssueProof`, `ReprintProof`, `SimpleProofs`, `PurgeSimpleProofs`; `SimpleProofLimitCents = 30000`.
- `internal/store/numbers.go` (neu) – `Numbers`: Bestätigungen mit `replaces`/`replaced_by`, erklärte/unerklärte Lücken inkl. Lücke nach der letzten Nummer, Kettenstatus.
- `internal/store/runs.go` (neu) – `RunDonors` (offene Zuwendungen je Spender, ohne Anschrift zu öffnen).
- `internal/store/subjects.go`, `audit.go` – Export/Erase für Nachweise (`simple_proofs`, `simple_proofs_issued`, `retained` `simple_proofs`), neue Aktionen.
- `internal/coredir/addresses.go` (neu) – `Addresses(ctx, pseudonyms)`: dedupliziert, Blöcke zu 100, strikte Prüfung der Antwort nach `vos-address.v1` (Reihenfolge, Felder, Längen), `ErrForbidden` bei 403, sonst `ErrUnavailable`; kein Cache.
- `internal/fakecore/fakecore.go` – `POST /api/v1/module/addresses` mit Validierung wie im Vertrag, `SetAddress`, `SetAddressStatus`, `AddressRequests`.
- `internal/printout/collective.go` (neu), `sheets.css` (neu), `printout.go` – `CollectiveReceipt`, `SimpleProof`, `Sheets` (mehrere gespeicherte Seiten ab `<body>` mit Seitenumbruch), `Numbers` (Druckfassung der Nummernliste), `FooterLine` (Fußzeile ohne Nummer für Nachweise), Ersatzvermerk und Nonce auch in `MoneyReceipt`; CSP nennt jetzt zwei Style-Hashes. Die S2a-Golden-Files sind unverändert.
- `internal/api/receipts.go` – `recipientFor` mit K-A (CORE vor MANUAL, `address_ignored`, Fallback bei unavailable/403/Ausfall), `coreAddresses` (Audit je Abruf), gemeinsame `planReceipt` für Einzel und Sammel, `X-Address-Source`/`X-Receipt-Hints`, `replaces_id`, Druck, Widerruf, Nummernliste.
- `internal/api/runs.go`, `proofs.go` (neu) – Lauf-Vorschau, Lauf, vereinfachter Nachweis.
- `internal/api/server.go` – Routen, Interfaces, Fehlercodes als Tabelle `errorCode` (vom Lauf für `skipped` genutzt); neue Codes `nothing_to_receipt`, `already_proven`, `replace_invalid`, `already_replaced`, `already_revoked`, `revoked`, `method_not_allowed`, `over_limit`, `copy_mismatch`.
- `internal/api/records.go`, `vos.go` – Datenart `simple_proofs` nicht mehr „angekündigt“ (toter Helfer `announced` entfernt), neuer Eintrag `member_address` (Arbeitsspeicher), Prüfprotokoll- und `receipts`-Texte ergänzt; Erase meldet `simple_proofs`.
- `internal/daily/daily.go` – Fristlauf löscht Nachweise vor den Zuwendungen.
- Tests: `store/s2b_test.go` (Migration von S2a, Trigger, Sammel, Widerruf/Ersatz, Restore-Sperre, Druck, `CheckProof`-Tabelle, Nachweis, 20 parallele gemischte Aufrufe, Nummernliste inkl. gebrochener Kette, Lauf-Kandidaten, Export/Erase/Purge), `coredir/addresses_test.go` (250 → 3 Abrufe, 403/500/kein Kern, Antwortprüfung), `printout/collective_test.go` (Golden-Files mit R9-Zeilen in Reihenfolge, Escaping, Nonce, Sheets, Nummernliste), `api/s2b_test.go` (recipientFor-Tabelle, Sammel-API, Lauf AK 5/6, Restore-Sperre beim Lauf, Druck AK 9, Widerruf/Ersatz, Nachweis, Nummernliste, Rollen je Route); angepasst: Versionsprüfungen 4 → 5, Tabellenzahl, CSP-Test, Vorschau-Test (ohne `ADDRESS_READ_CORE`, ohne Nonce), Member-Export, Daily-Purge.
- Golden-Files neu: `testdata/collective-freistellung-fee.html`, `testdata/collective-feststellung60a-nofee-replaces.html`, `testdata/simple-proof.html`.
- `README.md` (Routen, Sperren, Codes und Hinweise mit Texten de/en, Prüfprotokoll, Fristlauf, Pflicht-Endpunkte), `docs/datenschutz/spenden.md` (Stand S2b, K-A als Quelle der Anschrift, `simple_proofs`, `member_address`, Restrisiko Prüfwert aktualisiert, Abschnitt „Prüfpunkt R9“ wörtlich aus der Spec mit Lesehinweisen), `module.json` 2026.11.5.

Prüfungen: ./scripts/check – grün (`# skipped 0`, „✓ all checks passed“)

Review-Punkte: – (Runde 1). Aus S2a übernommen:
- `ReplacesNumber` wird von `MoneyReceipt` nicht mehr abgelehnt; der Vermerk „Diese Bestätigung ersetzt die Bestätigung Nr. … vom …, die hiermit ungültig ist.“ steht bei Einzel- und Sammelbestätigung.
- `Footer(Duplicate)` ist jetzt im Einsatz (Druck, Nachweis) und getestet.
- `PrepareReceipt` mit `donorID ""` bleibt; `IssueReceipt` prüft alles in der Transaktion erneut (der Lauf ruft nur `IssueReceipt`).
- `html_sha256` als Restrisiko: umgesetzt als **Nonce in der Seite** (`<meta name="vos-nonce" content="<128 Bit hex>">` im Kopf, zufällig je Bestätigung/Nachweis, nur im verschlüsselten Doppel). Die S2a-Kette bleibt unverändert (SHA-256 über die Seite, ohne Schlüssel prüfbar); S2a-Bestätigungen behalten das Restrisiko (in `docs/datenschutz/spenden.md` vermerkt). HMAC habe ich nicht gewählt, weil es die Bedeutung von `html_sha256` für alte und neue Einträge auseinanderziehen und die Kettenprüfung ohne Schlüssel brechen würde. Vorschauen haben keine Nonce; deshalb vergleicht der S2a-Test „Vorschau = Bestätigung“ jetzt ohne die Nonce-Zeile.

**Offen wegen K-A (bitte nach dem Merge von K-A erledigen oder mir Bescheid geben):**
- `core.register.address` steht **noch nicht** in `modules/spenden/module.json`: `vos module validate` lehnt es auf main ab („unknown core permission“), `./scripts/check` wäre rot. Nach dem Merge von K-A ist es eine Zeile (`"permissions": ["core.roles.read", "core.register.read", "core.register.address", "core.notifications.send"]`); README nennt das als „Offen“. AK 2 (Manifest besteht `validate`) ist damit erst nach K-A erfüllt.
- `sdk/contracts/vos-address.v1.json` fehlt auf main. `coredir` prüft die Antwort deshalb von Hand streng nach dem Vertrag aus der K-A-Spec (unbekannte Felder, Reihenfolge, Status, Längen); `fakecore` validiert die Anfrage wie im Vertrag. Nach K-A sollte ein Test die fakecore-Antworten zusätzlich mit `vosconform.Validate("vos-address.v1", …)` prüfen.

Hinweise für Reviewer:
- **Prüfpunkt R9** (Maintainer vor dem Merge): Golden-Files `collective-freistellung-fee.html`, `collective-feststellung60a-nofee-replaces.html`, `simple-proof.html`. Nicht vom Muster vorgegebene Entscheidungen (in der Doku unter „Hinweise zum Lesen“): Zeitraum „TT.MM.JJJJ – TT.MM.JJJJ“; Anlage auf neuer Druckseite mit Zeile „Name · Nr. …“; Ersatzvermerk unter dem Haftungshinweis vor der Anlage; Feldnamen im Nachweis „Zuwendungsempfänger“, „Zuwendender“, „Betrag der Zuwendung“, „Tag der Zuwendung“; Nachweis ohne Unterschrift und ohne Mitgliedsbeitrags-Satz; Mitgliedsbeitrags-Satz in der Sammelbestätigung direkt nach dem Verwendungssatz.
- **Sammel über die API** hat immer `kind = COLLECTIVE`, auch bei nur einer Zuwendung; nur der Lauf wählt `SINGLE_MONEY` bei genau einer.
- **Lauf:** Wahl der offenen Zuwendungen und der Art passiert in der Transaktion von `IssueReceipt` (`renderReceipt` wählt das Template nach `Draft.Kind`). Je Spender eigene Transaktion; Fehler eines Spenders → `skipped` mit Code, andere Fehler (etwa `busy`) halten den Lauf an (`stopped`), bereits Ausgestelltes bleibt und steht in `issued`. Mehr als 500 Spender: die ersten 500 nach `donor_id`, Rest in `remaining`. Ein Lauf schreibt keine `receipt_prints`; der erste Druck ist das Original. Einzel- und Sammelbestätigung über die API zählen dagegen sofort als gedruckt.
- **Lauf-Vorschau** braucht für Mitglieder auch das Register (Namen der Nachtragsliste): Kern weg → `503 core_unavailable`. Ein `manual` für Externe oder für Mitglieder mit `CORE`-Anschrift ergibt `warnings: address_ignored`.
- **Audit `ADDRESS_READ_CORE`**: eine Zeile je vom Kern beantworteter Anfrage (Objekt `core`, Detail Anzahl). Abgelehnte/fehlgeschlagene Anfragen (403, Ausfall) schreiben keine Zeile, weil keine Anschrift geflossen ist; geloggt wird nur `reason` (`forbidden`/`unavailable`) und die Zahl der Anfragen.
- **Druck mehrerer Bestätigungen:** jede Seite ab `<body>` unverändert in `<div class="sheet">`; bei genau einer ID ist die Antwort die gespeicherte Seite plus Fußzeile (bytegleich prüfbar gegen `html_sha256`).
- **`GET /api/simple-proofs?year=`** filtert nach Ausstellungsjahr (wie Bestätigungen nach Nummernjahr).
- **`copy_mismatch`** ist ein neuer Code (vorher 500), u. a. beim Druck.
- Seitengröße: Eine Sammelbestätigung bleibt bei ~400 Zuwendungen unter `MaxPageBytes` (64 KiB); darüber scheitert das Ausstellen ohne Speichern (Fehler 500). Für Vereine realistisch nicht erreichbar, aber bei Bedarf eigene Grenze/Code.

## Nach K-A-Merge
Status: FERTIG
Commits: 6f9ad69b Merge branch 'main' into factory/spenden-s2b-sammelbestaetigung-436b (ohne Konflikte), 
0464aea1 spenden: request core.register.address, check vos-address.v1
Geändert:
- `modules/spenden/module.json` – `core.register.address` in `permissions` (besteht jetzt `vos module validate`, AK 2 erfüllt).
- `internal/coredir/addresses_test.go` – `TestAddressesConform`: Antwort des fakecore (ok, unavailable, ok mit Land) gegen `vosconform.Validate("vos-address.v1", …)`, `decodeAddresses` nimmt sie an; ein unbekanntes Feld lehnt auch der Vertrag ab.
- `README.md` – Vermerk „Offen“ zu `core.register.address` entfernt.
Prüfungen: ./scripts/check – grün (`# skipped 0`, „✓ all checks passed“)
Hinweise für Reviewer: Beide offenen Punkte aus Runde 1 sind damit erledigt. Die Installation braucht jetzt die Zustimmung zur Anschrift (`address_consent`, K-A); ohne sie antwortet der Kern `403`, und das Modul nimmt die Anschrift von Hand.

## Runde 2
Status: FERTIG
Commits: 470041b7 spenden: lock cancellation of proven donations, bank deposit
Geändert:
- `internal/store/donations.go` – `CancelDonation` prüft in derselben Transaktion `donationProven` → `ErrAlreadyProven`; Zahlart `BANK_DEPOSIT` in `methods`.
- `internal/store/migrations/0005_s2b.sql` – Trigger `donations_proven` (BEFORE INSERT einer Stornozeile auf eine nachgewiesene Zuwendung); Kommentar zur neuen Zahlart.
- `internal/store/store.go` – `migrationSteps` mit `allowBankDeposit` für Migration 5: erweitert den CHECK von `donations.method` um `BANK_DEPOSIT` über `sqlite_schema` (`writable_schema`, `schema_version + 1`, Verfahren der SQLite-Doku für Änderungen ohne neues Dateiformat). Ein Umkopieren von `donations` geht in der Migrations-Transaktion nicht: Die Fremdschlüssel auf `donations` brechen beim Commit (ausprobiert, auch mit `defer_foreign_keys`), und `PRAGMA foreign_keys` wirkt in einer Transaktion nicht. Ein IN-Liste zu erweitern lässt alle Zeilen gültig; der Test prüft `integrity_check`, dass `BANK_DEPOSIT` geht und anderes nicht.
- `internal/store/proofs.go` – `CheckProof` erlaubt `BANK_DEPOSIT`; `ErrPageTooLarge` statt Fehler 500.
- `internal/store/receipts.go` – `ErrPageTooLarge` bei Seiten über `MaxPageBytes`.
- `internal/api/server.go`, `runs.go` – Code `409 too_many_donations` (auch als `skipped` im Lauf); Lauf prüft Spender in Blöcken zu 100 (`runSelect`) bis 500 ausstellbar sind, Warnungen nur für bearbeitete Spender; `remaining` = nicht geprüfte.
- `internal/importcsv/formats.go` – `Bareinzahlung`/`bank deposit` → `BANK_DEPOSIT`.
- `internal/printout/collective.go` – Zeitraum = Kalenderjahr („01.01.JJJJ – 31.12.JJJJ“), Sammelbestätigung über zwei Jahre wird abgelehnt; Golden-Files neu geschrieben (nur die Zeitraum-Zeile ändert sich).
- Tests: Storno eines Nachweises (Store, API, Trigger), `BANK_DEPOSIT` nach Migration von S2a und im Nachweis (Store-Tabelle, API), Import-Zuordnung, `TestPageTooLarge`, `TestRunSkipsMissing` (Grenze im Test auf 1: drei Mitglieder, eins ohne Anschrift, zwei Läufe stellen beide anderen aus), Zeitraum in Golden-/API-Tests, zwei Jahre in `CollectiveReceipt`.
- `README.md` (Zahlart, Storno-Code, Zeitraum, Lauf-Begrenzung, Codes `too_many_donations`/`method_not_allowed`/`already_proven` de/en, Import), `docs/datenschutz/spenden.md` (R9-a und R9-e mit den Entscheidungen vom 24.11.2026, Lesehinweis), `docs/konzept-spenden.md` (Zahlart und Storno-Sperre).
Prüfungen: ./scripts/check – grün (`# skipped 0`, „✓ all checks passed“)
Review-Punkte:
- security 1 [mittel] Storno nach Nachweis – behoben (Transaktion + Trigger `donations_proven`, Test, README).
- code 1 [niedrig] Lauf-Kürzung – behoben (`runSelect`).
- code 2 [niedrig] Zeitlimit des Laufs – nicht als Zeitlimit umgesetzt: Ein festes Limit würde einen langen Lauf mitten in den Transaktionen abbrechen und genauso einen zweiten Lauf brauchen; stattdessen im README vermerkt, dass Ausgestelltes erhalten bleibt und ein zweiter Lauf den Rest nachholt. Die Kern-Abfragen haben weiter `coreCheckLimit`.
- code 3 [niedrig] eigener Code für zu große Seite – behoben (`409 too_many_donations`).
- code 4 [niedrig] Vorschau ohne Nonce – keine Änderung nötig (Review: keine Abweichung).
- Maintainer R9: Zeitraum Kalenderjahr – umgesetzt; Bareinzahlung bei der Bank – keine bestehende Zahlart passte (`OTHER` ist zu weit, `CASH` ist die Vereinskasse), daher neue Zahlart `BANK_DEPOSIT`, additiv; S1b-Daten bleiben gültig.
Hinweise für Reviewer: `allowBankDeposit` schreibt `sqlite_schema` direkt; bitte das Vorgehen prüfen (bricht ab, wenn der CHECK nicht genau der erwartete ist). Die R9-Kästchen bleiben unangehakt für den Maintainer; der Text nennt die Entscheidungen. Der Lauf liest für einen angebrochenen Block bis zu 99 Anschriften mehr, als er in diesem Aufruf ausstellt (je Block ein `ADDRESS_READ_CORE`).

### Nachtrag Runde 2: ohne writable_schema
Commit: b538d729 spenden: BANK_DEPOSIT in migration 0002, drop writable_schema step
Migrationen von spenden vor der ersten Veröffentlichung angepasst: Das Modul ist unveröffentlicht (packaging/unreleased-modules), deshalb steht `BANK_DEPOSIT` jetzt direkt im CHECK von `donations.method` in `0002_donors_donations.sql`. `migrationSteps`/`allowBankDeposit` (Änderung über `sqlite_schema`) sind entfernt, 0005 ändert die Zahlart nicht mehr. Der Test in `TestMigrationFromS2a` prüft weiter, dass `BANK_DEPOSIT` angenommen und eine unbekannte Zahlart abgelehnt wird, und `integrity_check`. README vermerkt die Anpassung. ./scripts/check – grün (`# skipped 0`).
Hinweis: Eine Datenbank, die schon mit der alten 0002 angelegt ist (nur Entwicklung, keine Installation), kennt `BANK_DEPOSIT` nicht; sie ist neu anzulegen.
