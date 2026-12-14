# Spenden S1b: Spender und Geldspenden erfassen, Storno, Fristlauf

## Ziel
Die Kassenwartin kann bisher im Modul `spenden` nur Vereinsdaten und Bescheide pflegen. Spenden stehen in Tabellen außerhalb, ohne Frist und ohne Prüfung, ob überhaupt eine Bestätigung zulässig ist. Mit S1b erfasst sie Spender (Mitglied als Pseudonym oder extern mit verschlüsselter Anschrift) und Geldspenden mit den Pflichtfragen zu Gegenleistung und Pflichtzahlung (R11). Korrekturen laufen über Storno. Auskunft, Löschung, Verzeichnis und Fristlauf decken die neuen Daten ab. Das Datenmodell und die Store-Funktion zum Anlegen sind so geschnitten, dass S1c (CSV-Import) sie unverändert nutzt.

## Umfang
- **Manifest** `modules/spenden/module.json`: `version` 2026.11.2. In `permissions` kommt `core.register.read` dazu. Begründung (README, Verzeichnis): Das Modul prüft, ob ein Pseudonym zu einem Mitglied gehört, und zeigt Namen und Mitgliedsnummer zur Auswahl an. S1c ordnet über die Mitgliedsnummer zu. Gespeichert wird nur das Pseudonym, die Namen liegen nur im Arbeitsspeicher. Erst S1b braucht das Recht, weil erst jetzt Spender erfasst werden.
- **`internal/coredir`**: zusätzlich zum Rollenverzeichnis das Register `GET /api/v1/module/register` mit Seiten, ETag und Cache wie in `beitraege/internal/coredir` (FreshFor 30 s, StaleFor 15 min). Behalten werden nur `member`, `given_name`, `family_name` und `member_number`. Ein- und Austritt sowie `sub` werden beim Dekodieren verworfen. Funktionen: `Members(ctx) ([]Member, error)` und `MemberKnown(ctx, member string) (bool, error)`.
- **Migration `0002_donors_donations.sql`** (STRICT, IDs UUIDv4, Tage ISO, Zeiten RFC 3339 UTC):
  - `donors`:
    - Spalten `id`, `member?` (43 Zeichen base64url, `UNIQUE WHERE NOT NULL`), `ext_name?` (1–100), `ext_address_enc?` (BLOB), `match_hmac?` (64 hex), `blocked_at?`, `created_by_sub?`, `created_at`, `retain_until` (Tag).
    - CHECK: genau eines von `member` oder `ext_name` ist gesetzt. `ext_address_enc` und `match_hmac` gibt es nur bei Externen, und dort ist `match_hmac` Pflicht.
  - `donations`:
    - Spalten `id`, `donor_id` (FK), `kind` (`MONEY`|`IN_KIND`|`WAIVER`; S1b nimmt nur `MONEY` an), `received_on`, `amount_cents`, `method` (`TRANSFER`|`DEBIT`|`CASH`|`OTHER`), `earmark?` (1–100), `consideration` (0/1, NOT NULL), `member_obligation?` (0/1), `cancels_id?` (FK, `UNIQUE WHERE NOT NULL`), `cancel_reason?` (`ENTRY_ERROR`|`RETURNED`|`OTHER`), `source` (`MANUAL`|`IMPORT`), `import_id?` (UUID, für S1c), `created_by_sub?`, `created_at`, `retain_until`.
    - CHECK: Ohne `cancels_id` liegt `amount_cents` zwischen 1 und 999 999 999; ein Storno hat genau den negierten Betrag.
    - Trigger: UPDATE ist verboten, außer `created_by_sub` → NULL und `retain_until` (S2a). DELETE ist verboten, solange `retain_until` ≥ `date('now')` gilt. Bei `donors` ist DELETE verboten, solange es noch Zuwendungen gibt. Sach- und Verzichtsfelder bringen S3 und S6 per `ALTER TABLE ADD COLUMN`.
- **Verschlüsselung** über `sdk/vosdatakey`:
  - Die Anschrift Externer ist JSON `{street, postcode, city, country?}` (je 1–100, `postcode` 1–10, `country` ISO-3166-alpha-2, null = DE). Sie wird mit `Derive("spenden donor address enc v1")` verschlüsselt, AD = `"donors.ext_address:" + id`.
  - `match_hmac` = `HMAC("spenden donor match v1", NormalizeMatch(name, postcode))` in hex. `NormalizeMatch`: Kleinbuchstaben; ä→ae, ö→oe, ü→ue, ß→ss; nur Buchstaben und Ziffern, Leerraum zu einem Leerzeichen zusammengefasst; Postleitzahl ohne Leerzeichen, in Großbuchstaben; getrennt durch `\x00`. Ohne Anschrift ist die Postleitzahl leer.
  - Externe anlegen, ändern oder die Anschrift zeigen geht nur mit Schlüsselzustand `ok`. Sonst antwortet das Modul `503 key_unavailable` bzw. `409 key_changed`; Muster `beitraege/internal/store/keys.go`, `CheckKey`.
- **API**: JSON, Regeln wie in S1a (64 KiB, Origin, Steuer- und Formatzeichen → `400 invalid`, unbekannte Felder → `400 invalid`):
  - `GET /api/members` (`.verwalten`): `member`, `given_name`, `family_name`, `member_number` live aus dem Register. Ist der Kern nicht erreichbar, kommt `503 core_unavailable`.
  - `GET /api/donors` und `GET /api/donors/{id}` (`.lesen`): `id`, `kind` (`member`|`external`), `member`, `name` (nur bei Externen), `address` maskiert (`postcode`, `city`, `street: null`), `blocked`, `created_at`, `donation_count`.
  - `POST /api/donors` (`.verwalten`): Body `{member}` oder `{name, address?}`.
    - Bei einem Mitglied ist der Aufruf idempotent: 201 neu oder 200 vorhanden. Unbekanntes Pseudonym → `422 unknown_member`, Kern weg → `503 core_unavailable`, gesperrter Spender → `409 donor_blocked`.
    - Bei Externen enthält die Antwort `possible_duplicates` (IDs mit gleichem `match_hmac`, ohne Entschlüsseln) und legt trotzdem an.
  - `PUT /api/donors/{id}` (`.verwalten`): nur für Externe. Bei einem Mitglied kommt `409 is_member`, bei gesperrten `409 donor_blocked`. `match_hmac` wird neu berechnet.
  - `DELETE /api/donors/{id}` (`.verwalten`): nur ohne Zuwendungen, sonst `409 in_use`.
  - `GET /api/donors/{id}/address` (`.bestaetigen`): volle Anschrift, `Cache-Control: no-store`, schreibt `ADDRESS_SHOWN`.
  - `GET /api/donations?year=&donor_id=` (`.lesen`): Zuwendungen mit `receiptable`, `cancelled` und `cancels_id`.
  - `POST /api/donations` (`.verwalten`): `donor_id`, `received_on`, `amount_cents`, `method`, `earmark?`, `consideration`, `member_obligation`.
    - `received_on` darf nicht in der Zukunft liegen (Europe/Berlin) und das Jahr ≥ heute − `DonationYears`.
    - Antwort 201 mit `receiptable` und `notice` (`null`|`sponsoring`|`member_obligation`).
  - `POST /api/donations/{id}/cancel` (`.verwalten`): `{reason}`. Das Ergebnis ist eine Storno-Zeile. Fehler: `409 already_cancelled`, `409 is_cancellation`. Ab S2a kommt `409 donation_receipted` dazu.
- **`receiptable`** = `kind = MONEY` und nicht storniert und `consideration = 0` und `member_obligation` ≠ 1. Der Wert wird berechnet, nicht gespeichert.
- **Prüfprotokoll** ohne Inhalte: `DONOR_CHANGED` (`CREATED`|`CHANGED`|`DELETED`|`BLOCKED`), `DONATION_CHANGED` (`CREATED`|`CANCELLED`), `ADDRESS_SHOWN`.
- **Fristen** aus `internal/retention`:
  - Zuwendung: `DonationRetainUntil(received_on)`. Ein Storno erbt die Frist des Originals.
  - Spender: `DonorRetainUntil(created_on, Fristen seiner Zuwendungen)`. Die Frist wird bei jeder neuen Zuwendung in derselben Transaktion neu gesetzt. Annahme: Diese Regel gilt auch für Spender, die Mitglieder sind; sie halten nur das Pseudonym.
- **Täglicher Lauf** (`internal/daily`): Er löscht Zuwendungen mit `retain_until` < heute. Ein Original und sein Storno gehen gemeinsam. Danach löscht er Spender ohne Zuwendungen mit `retain_until` < heute. Ins Log kommen nur Anzahlen.
- **Pflicht-Endpunkte**:
  - `member`, export: Spender-Zeile und Zuwendungen ohne `created_by_sub`.
  - `member`, erase: Ohne Zuwendungen wird der Spender gelöscht. Mit Zuwendungen wird er gesperrt (`blocked_at`, Art. 18), und `retained` ist `["donations","donors"]`.
  - `account`: Der Export enthält zusätzlich die IDs und Tage der angelegten Spender und Zuwendungen. Erase leert dort `created_by_sub`.
  - `/vos/records`: Die Einträge `donors` und `donations` gelten jetzt (das „ab S1b“ entfällt). Dazu kommt `member_register` (Speicher `memory`). Die Maßnahme „Anschriften verschlüsselt“ gilt jetzt.
- **Doku**: README (Routen, Fehlercodes, Abschnitt „Fragen R11“ mit den Texten unten, verbindlich für S4a-i18n) und `docs/datenschutz/spenden.md` (Stand S1b, Register-Eintrag, Auskunft/Löschung für Mitglieder).

## Schnittstelle für S1c
Im Paket `internal/store`:
```go
type Address struct{ Street, Postcode, City string; Country *string }
type DonorInput struct {           // genau eins gesetzt
    ID       string                // vorhandener Spender
    Member   string                // Pseudonym; get-or-create, nicht gegen den Kern geprüft (Aufrufer prüft)
    External *struct{ Name string; Address *Address } // immer neu anlegen
}
type NewDonation struct {
    Donor DonorInput; ReceivedOn time.Time; AmountCents int64; Method string
    Earmark *string; Consideration *bool; MemberObligation *bool   // nil = unbeantwortet
    Source string; ImportID *string                               // "MANUAL"|"IMPORT"
}
func NormalizeMatch(name, postcode string) string
func (s *Store) FindExternalDonors(ctx context.Context, name, postcode string) ([]string, error) // IDs, nur über match_hmac
func (s *Store) AddDonations(ctx context.Context, in []NewDonation, sub string) ([]Donation, error)
```
`AddDonations` schreibt alles in einer Transaktion oder gar nichts. Spender legt sie über die gleiche Transaktion an bzw. findet sie, setzt die Fristen und schreibt je Zeile `DONATION_CHANGED`/`CREATED`. Fehler: `ErrInvalid` (mit Feld und Index `i`), `ErrQuestionUnanswered`, `ErrNotFound`, `ErrDonorBlocked`, `ErrKeyUnavailable`, `ErrKeyChanged`. `POST /api/donations` ruft sie mit einer Zeile auf. Für die Zuordnung per Mitgliedsnummer nutzt S1c `coredir.Members`. Grenze: höchstens 5 000 Zeilen je Aufruf (`ErrInvalid`).

## Nicht im Umfang
Sach- und Aufwandsspenden (S3, S6), Bestätigungen, `donation_receipted`, Restore-Sperre (S2a), CSV-Import (S1c), Anschrift von Mitgliedern aus dem Kern (K-A), Oberfläche und i18n-Dateien (S4a), Druck „Auskunft Spender“ für Externe, CAMT-Abgleich.

## Prüfpunkt R11 (Mensch hakt vor dem Merge ab)
- [ ] **R11-a:** Jede Geldspende verlangt die Antwort auf „Erhält der Geber für die Zahlung eine Gegenleistung (z. B. Werbung, Logo, Banner, Eintritt, Ware)?“ / „Does the giver receive anything in return (e.g. advertising, logo, banner, admission, goods)?“. Eine Vorgabe gibt es nicht; fehlt die Antwort, kommt `400 question_unanswered`.
- [ ] **R11-b:** Lautet die Antwort „ja“, wird die Zahlung gespeichert, aber `receiptable = false` und `notice = sponsoring`. Hinweis: „Sponsoring oder Leistung gegen Entgelt – dafür gibt es keine Zuwendungsbestätigung. Bitte an die Buchhaltung geben.“ Auch eine teilweise Gegenleistung zählt als „ja“; aufgeteilt wird nicht.
- [ ] **R11-c:** Bei Spendern, die Mitglied sind, ist zusätzlich die Frage Pflicht: „Steht die Zahlung im Zusammenhang mit Aufnahme, Umlage, Beitrag oder einer anderen vom Verein erwarteten Zahlung?“ / „Is the payment connected to admission, a levy, a fee or any other payment the club expects?“. Fehlt die Antwort, kommt `400 question_unanswered`.
- [ ] **R11-d:** Lautet sie „ja“, gilt `receiptable = false` und `notice = member_obligation`. Hinweis: „Keine freiwillige Zuwendung – dafür gibt es keine Zuwendungsbestätigung.“
- [ ] **R11-e:** Bei Externen wird die Pflichtzahlungs-Frage nicht gestellt; ein gesetzter Wert ergibt `400 invalid`.
- [ ] **R11-f:** Die Antworten sind unveränderlich. Eine Korrektur geht nur über Storno und eine neue Erfassung.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Das Manifest hat Version 2026.11.2 und `core.register.read`. Der Import-Test in `cmd/spenden` ist unverändert grün.
2. Store-Test: Migration 0002 auf einer S1a-Datenbank ergibt STRICT-Tabellen. Jeder CHECK hat einen Tabellentest: Spender-Art, Betrag/Storno, Längen, `kind`, Doppel-Storno. UPDATE und frühes DELETE auf `donations` scheitern am Trigger.
3. Rollen-Tabellentest über alle neuen Routen: 401, 403 ohne Recht, 2xx mit Recht. `/address` gibt mit nur `.verwalten` 403.
4. Mitglied als Spender (fakecore): Ein unbekanntes Pseudonym ergibt 422. Kern weg ergibt 503. Ein zweiter POST liefert 200 mit derselben ID. In der Datenbankdatei kommen weder Vor- noch Familienname noch Mitgliedsnummer vor.
5. Externe: Name, Straße und Ort stehen nicht im Klartext in der Datenbankdatei. Getauschte `ext_address_enc` zweier Zeilen lassen sich nicht öffnen (AD). Ohne Schlüssel gibt es 503, mit anderem Schlüssel 409. `.lesen` sieht nur Postleitzahl und Ort. `/address` liefert alles, schreibt `ADDRESS_SHOWN` und setzt `no-store`.
6. `NormalizeMatch`: Tabellentest mit Umlauten, ß, Groß- und Kleinschreibung, Satzzeichen, Leerraum und PLZ mit Leerzeichen. `possible_duplicates` findet „Müller, Hans“/„mueller hans“ mit derselben PLZ und nicht mit einer anderen. Der Test zählt, dass dabei keine Anschrift entschlüsselt wird.
7. `POST /api/donations` Tabellentest: Betrag 0, negativ, > 999 999 999; Datum in der Zukunft und zu alt; `method` unbekannt; `earmark` 101 Zeichen und mit Steuerzeichen; unbekanntes Feld → `400 invalid`. Ein gesperrter Spender ergibt `409 donor_blocked`, eine unbekannte `donor_id` 404.
8. R11 als Tabellentest über alle Kombinationen (Mitglied/extern × Gegenleistung × Pflichtzahlung × unbeantwortet). Geprüft werden Status, `receiptable` und `notice` genau wie unter R11-a bis R11-e.
9. Storno: Es legt eine Zeile mit negiertem Betrag, gleicher Frist und `DONATION_CHANGED`/`CANCELLED` an. Danach ist das Original `cancelled` und nicht mehr `receiptable`. Ein zweites Storno ergibt `409 already_cancelled`, das Storno eines Stornos `409 is_cancellation`. `DELETE` eines Spenders mit Zuwendungen ergibt `409 in_use`.
10. Fristen und Lauf mit fester Uhr: `retain_until` von Zuwendung und Spender folgt R13-c und R13-d, auch nach einer zweiten Zuwendung. Der Lauf löscht am Tag nach `retain_until` Original und Storno gemeinsam und danach den Spender, am Stichtag selbst nichts. Ins Log kommen nur Anzahlen.
11. `AddDonations`: Ist bei drei Zeilen die dritte ungültig, wird nichts geschrieben (auch kein Spender, kein Audit), und der Fehler nennt den Index 2. Ein Mitglied zweimal im selben Aufruf ergibt einen einzigen Spender. Externe mit `Source = IMPORT` und `import_id` werden gespeichert.
12. `conformtest.Run` mit `RequireRecordsV2` ist grün. Für Mitglieder gilt Export/Erase wie im Umfang (mit und ohne Zuwendungen, `retained`), für Konten wird `created_by_sub` geleert. `/vos/records` und `docs/datenschutz/spenden.md` nennen dieselben Einträge. Ein Log-Test über Erfassen, Storno, Lauf, Export und Löschung findet keine Namen, Anschriften, Beträge, Pseudonyme und Subjects.

## Sicherheit & Datenschutz
- **Rechte:** Erfassen und Storno brauchen `.verwalten`, die volle Anschrift `.bestaetigen`, alles Übrige `.lesen`. Die Rechte kommen nur aus dem ID-Token. Gast-Rechte gibt es keine.
- **Datensparsamkeit:** Von Mitgliedern speichert das Modul nur das Pseudonym. Namen kommen live aus dem Register und bleiben nur im Arbeitsspeicher (höchstens 15 min). Es gibt keine E-Mail-Adresse, keine Steuer-ID und kein Geburtsdatum. `earmark` ist ein Freitext mit Längengrenze; den Hinweis „keine Namen Dritter“ bringt S4a.
- **Rechtsgrundlage und Fristen:** Spender und Zuwendungen nach lit. c (§ 50 Abs. 7 EStDV). Zuwendungen bis 31.12. des Eingangsjahres + 8 Jahre. Spender ohne Zuwendung 1 Jahr, mit Zuwendungen bis zur spätesten Frist ihrer Zuwendungen. Das Prüfprotokoll bleibt 2 Jahre.
- **Löschung:** Die Sperre nach Art. 18 und der Verbleib nach Art. 17 Abs. 3 lit. b gelten nur, solange Zuwendungen in der Frist sind. Danach löscht der Lauf alles.
- **Verschlüsselung:** Anschriften Externer liegen ab der Erfassung als AES-256-GCM mit AD vor. `match_hmac` ist an den Schlüssel gebunden und deshalb ohne `core.key` nicht nachrechenbar.
- **Modulgrenzen:** Das Modul nutzt nur die Kern-API (Register, Rollen). Es importiert nichts aus `core/internal` oder `modules/beitraege`; was es braucht, wird kopiert.

## Bedienung
Entfällt, nur Backend. Die R11-Texte oben sind die Quelle für die i18n in S4a.

## Vorbild
`modules/beitraege`: Mandate (IBAN verschlüsselt mit AD, `CheckKey`, `IBAN_SHOWN` → `ADDRESS_SHOWN`), Storno mit negiertem Betrag (`CancelCharge`), `EraseMember` mit Sperre und `retained`, `coredir`-Register mit Cache. Aus OpenJVerein stammt die Trennung von Spender und Buchung: Die Spende verweist auf den Spender, Mitglieder werden nicht doppelt erfasst.

## Später
Druck „Auskunft Spender“ für Externe (S4a/S2b), Zusammenführen von Dubletten, Suche und Seiten in `GET /api/donors`, Anschrift von Mitgliedern über K-A, Sach- und Aufwandsspende (S3/S6).

## Klarstellung Orchestrator (2026-11-24, nach Review Runde 1)
AK 5 gilt für Straße, PLZ, Ort und Land: Diese stehen nicht im Klartext in der Datenbank. Der Name externer Spender (`ext_name`) bleibt wie im freigegebenen Konzept (Abschnitt 6) im Klartext; Verzeichnis und Datenschutz-Doku sagen das ausdrücklich.
