## Runde 1
Status: FERTIG
Commits: a5188c38 spenden: enter donors and money donations, cancel, purge (S1b)
Geändert:
- `modules/spenden/module.json`, `Dockerfile` – Version 2026.11.2, `core.register.read`.
- `internal/coredir/coredir.go` (+ Test) – Register mit Seiten, ETag, Cache (FreshFor 30 s, StaleFor 15 min) nach Vorbild `beitraege`, nur `member`/`given_name`/`family_name`/`member_number`; `Members`, `MemberKnown`, `ForgetMember`; ein Timer verwirft den Cache spätestens StaleFor nach der letzten Antwort („höchstens 15 min im Arbeitsspeicher“).
- `internal/fakecore/fakecore.go` – Register-Endpunkt mit ETag, `SetMembers`, `SetRegisterStatus`, `RegisterFetches`.
- `internal/store/migrations/0002_donors_donations.sql` – Tabellen, CHECKs, Trigger (Storno passt zum Original, UPDATE nur `created_by_sub`→NULL und `retain_until`, DELETE erst nach `retain_until` per `date('now')`, Spender nicht löschbar mit Zuwendungen).
- `internal/store/donors.go`, `donations.go` (+ `donors_test.go`) – Spender, `NormalizeMatch`, Versiegeln mit AD, `FindExternalDonors`, `AddDonations`/`addDonationsTx`, Storno, `PurgeDonations`.
- `internal/store/keys.go`, `store.go` – `CheckKey`, `ErrKeyUnavailable`/`ErrKeyChanged`, abgeleitete Schlüssel nur bei `ok`.
- `internal/store/subjects.go` – Konto-Export mit `donors_created`/`donations_created`, Erase leert `created_by_sub`; `ExportMember`/`EraseMember` (löschen oder sperren).
- `internal/store/audit.go` – `DONOR_CHANGED`, `DONATION_CHANGED`, `ADDRESS_SHOWN`; Detail optional.
- `internal/store/settings.go` – Vereinsanschrift heißt jetzt `ClubAddress`, weil die Schnittstelle für S1c den Namen `Address` (mit `Country`) verlangt; JSON unverändert.
- `internal/api/donors.go`, `server.go`, `vos.go`, `records.go` (+ Tests) – neue Routen und Fehlercodes, Pflicht-Endpunkte für Mitglieder, Verzeichnis.
- `internal/daily/daily.go` (+ Test) – Fristlauf, Log nur Anzahlen.
- `README.md`, `docs/datenschutz/spenden.md` – Stand S1b, Routen, Fehlercodes, „Fragen R11“, Register-Eintrag, Auskunft/Löschung, Fristlauf.

Prüfungen: `./scripts/check` – grün (`✓ all checks passed`, Node `# skipped 0`).

Review-Punkte: – (Runde 1)

Ergänzung des Orchestrators (aus der S1c-Spec), umgesetzt mit Tests:
1. `DonorInput.External` ist `*ExternalDonor`, ein **Typ-Alias** `type ExternalDonor = struct{ Name string; Address *Address; Group string }` – damit gehen sowohl `&store.ExternalDonor{…}` als auch ein anonymes Struct-Literal. Zeilen eines Aufrufs mit gleichem nicht-leerem `Group` teilen sich einen neu angelegten Spender; abweichende Anschrift (Straße, PLZ, Ort, Land; `nil` = DE) → `*RowError{Field: "donor.address", Err: ErrAddressConflict}` (`TestAddDonationsGroup`).
2. Zerlegung: `func (s *Store) AddDonations(ctx context.Context, in []NewDonation, sub string) ([]Donation, error)` öffnet nur die Transaktion und ruft
   `func (s *Store) addDonationsTx(ctx context.Context, tx *sql.Tx, in []NewDonation, sub string) ([]Donation, error)`.
   Bei einem Fehler muss der Aufrufer `tx` zurückrollen (`inTx` tut das). Die Schlüsselprüfung (bei Externen) steckt in `addDonationsTx`.

Schnittstelle für S1c (Paket `internal/store`), wie spezifiziert plus Ergänzung:
- `Address{Street, Postcode, City string; Country *string}` (JSON-Tags `street`, `postcode`, `city`, `country`), `DonorInput{ID, Member string; External *ExternalDonor}`, `NewDonation` wie in der Spec.
- `NormalizeMatch(name, postcode string) string`, `FindExternalDonors(ctx, name, postcode) ([]string, error)`, `AddDonations(ctx, []NewDonation, sub) ([]Donation, error)`.
- Zeilenfehler sind `*store.RowError{Index int; Field string; Err error}`; `Err` ist `ErrInvalid`, `ErrQuestionUnanswered`, `ErrNotFound`, `ErrDonorBlocked` oder `ErrAddressConflict` (`errors.Is` geht durch). Ohne Zeile: `ErrInvalid` (0 oder > `MaxDonations` = 5000 Zeilen), `ErrKeyUnavailable`, `ErrKeyChanged`.
- Weitere Hilfen: `ValidMember(string) bool`, `MaxDonations`, `SourceManual`/`SourceImport`, `KindMoney`.

Hinweise für Reviewer:
- **Abweichung AK 5 („Name nicht im Klartext“):** Die Spec legt `ext_name` als Text 1–100 mit CHECK an, das Konzept (Tabelle Abschnitt 6 und Fristen-Tabelle: „Name, Anschrift verschlüsselt“ nur für die Anschrift) ebenso; nur die Anschrift wird versiegelt. Der Name steht deshalb im Klartext in der Datei; `TestAddressSealed`/`TestExternalDonor` prüfen Straße, Ort und PLZ. Soll auch der Name versiegelt werden, braucht es eine Spec-Änderung (Spalte als BLOB, Liste für `.lesen` entschlüsselt dann jeden Namen).
- **UTC/Berlin:** Der Trigger `donations_retained` zählt nach `date('now')` (UTC). `PurgeDonations` löscht nur `retain_until < min(heute Berlin, date('now'))` – wie `PurgeAudit`; der Trigger bricht den Lauf also nie ab, in den ersten Stunden eines Berliner Tages löscht der Lauf einen Tag später. Ein Original und sein Storno werden in einem Statement gelöscht (beide müssen abgelaufen sein). `TestPurgeByDatabaseDay` prüft den Fall „Store-Tag vor DB-Tag“, `TestRetentionAndPurge` Stichtag/Folgetag mit fester Uhr in der Vergangenheit.
- **Zusätzliche Verzeichnis-Einträge** `donors_created_by` und `donations_created_by` (Konto-`sub` in `created_by_sub`), analog `exemptions_created_by`; ohne sie wäre eine gespeicherte Datenart ohne Zweck/Frist. Die Spec nennt nur `donors`, `donations`, `member_register`.
- R11: Bei einem Externen mit gesetzter Pflichtzahlungs-Antwort kommt `400 invalid` auch dann, wenn die Gegenleistungs-Frage fehlt (R11-e vor R11-a). Sind beide Antworten „ja“, ist `notice` `sponsoring`. Der Tabellentest `TestR11` deckt alle 32 Kombinationen (Mitglied/extern × ja/nein/null/fehlt × ja/nein/null/fehlt) ab.
- Masken-Anschrift in `GET /api/donors` braucht Entschlüsseln; ohne Schlüssel `ok` ist `address` `null`, die Liste geht weiter (Lesen bleibt möglich). `possible_duplicates` selbst entschlüsselt nichts (`TestDuplicates` zählt).
- Storno: `received_on` des Stornos ist der des Originals (Jahressummen gleichen sich aus), `created_at` der Zeitpunkt des Stornos; `DONATION_CHANGED/CANCELLED` trägt die ID des Originals. Storno ist auch bei gesperrten Spendern erlaubt (Korrektur der Aufzeichnung).
- `donation_count` zählt Zuwendungen ohne Stornozeilen.
- `ForgetMember` verwirft den ganzen Register-Cache (nicht nur einen Eintrag): sonst würde eine 304-Antwort die gekürzte Seite wiederverwenden.
- `GET /api/donors/{id}/address` liefert `{"id","name","address"}`; bei Mitgliedern `409 is_member`.

## Runde 2
Status: FERTIG
Commits: 37b548a2 spenden: keep retention, name the plain donor name, recheck erasure
Geändert:
- `internal/store/migrations/0002_donors_donations.sql`: `donations_immutable` verbietet jetzt `NEW.retain_until < OLD.retain_until`. Neuer CHECK `(source = 'IMPORT') = (import_id IS NOT NULL)`, weil 0002 noch nicht auf main ist.
- `internal/store/donations.go`: `Source = IMPORT` ohne `ImportID` ergibt `ErrInvalid` (Feld `import_id`).
- `internal/store/donors.go`, `store.go`: Der Testzähler `opened` ist entfernt. `ExternalDonor` ist jetzt ein benannter Typ `struct{ Name string; Address *Address; Group string }`.
- `internal/api/donors.go`: Nach dem Anlegen eines neuen Mitglied-Spenders fragt das Modul das Register noch einmal. Steht das Mitglied nicht mehr darin, wird die Zeile in derselben Anfrage wieder gelöscht und die Antwort ist `422 unknown_member`. Antwortet der Kern bei dieser zweiten Frage nicht, gilt die erste Prüfung.
- `internal/api/records.go` (`donors`), `docs/datenschutz/spenden.md`, `README.md`: Name im Klartext, Anschrift (Straße, PLZ, Ort, Land) verschlüsselt. Dazu ein Risikohinweis zu Art. 9 und Modul-Backups und der Erase-Wettlauf.
- Tests: `TestChecks` (Verkürzen von `retain_until` scheitert, Verlängern geht; IMPORT ohne `import_id`), `TestAddDonationsAtomic` (IMPORT ohne `import_id`), `TestDuplicates` ohne Zähler: Der Adress-Schlüssel wird auf `nil` gesetzt, sodass jedes Öffnen scheitern würde. `TestEraseRace` nutzt ein Verzeichnis, das erst bestätigt und dann verneint. `env.withDirectory` ist neu.

Prüfungen: `./scripts/check` – grün (`✓ all checks passed`, `# skipped 0`).

Review-Punkte:
- Code 1 (AK 5, Name): Entscheidung des Orchestrators (Klarstellung in der Spec). Der Name bleibt im Klartext, Verzeichnis und Doku sagen das ausdrücklich. Der Test zu AK 5 prüft weiter nur die Anschriftfelder. Behoben.
- Code 2 (Testzähler): behoben, der Zähler ist entfernt und der Test anders gelöst.
- Code 3 (Alias): behoben, jetzt ein benannter Typ.
- Code 4 (IMPORT ohne `import_id`): behoben in Go und im CHECK.
- Code 5 (Leistung bei 5 000 Zeilen): Hier gibt es nichts zu ändern; der Hinweis geht an S1c (Test mit 5 000 Zeilen).
- Security 1 (Verkürzen von `retain_until`): behoben für `donations`. Für `donors` nicht übernommen: `DonorRetainUntil` kann die Frist legitim verkürzen. Ein Spender ohne Zuwendung hat Erfassung + 1 Jahr; kommt dann eine alte Zuwendung dazu (zum Beispiel Eingang 2018, Frist 31.12.2026), gilt nach R13-d die Frist der Zuwendung, auch wenn sie früher endet. Ein Spender mit Zuwendungen ist ohnehin durch `donors_in_use` geschützt.
- Security 2 (Erase-Wettlauf): behoben mit erneuter Prüfung nach dem Anlegen und Test. Zusätzlich in der Doku genannt.
- Security 3 (AK 5 / Verzeichnis): behoben, siehe Code 1.

Hinweise für Reviewer: Die zweite Prüfung beim Anlegen trifft im Normalfall den frischen Cache, kostet also keinen weiteren Abruf beim Kern. `/vos/erase` leert den Cache vorher.
