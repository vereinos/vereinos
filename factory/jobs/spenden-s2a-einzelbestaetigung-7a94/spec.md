# Spenden S2a: Einzelbestätigung über Geldzuwendungen mit Nummernkreis, verschlüsseltem Doppel und Hash-Kette

## Ziel
Die Kassenwartin kann bisher Geldspenden erfassen (S1b/S1c), aber keine Zuwendungsbestätigung ausstellen. Danach stellt sie je Geldspende eine Einzelbestätigung nach dem amtlichen Muster aus: fortlaufende Nummer `JJJJ-NNNN`, druckbare Seite (PDF über den Browser), unveränderliches, verschlüsseltes Doppel mit Hash-Kette, wie es § 50 Abs. 7 EStDV verlangt. Nur Backend und Druckseite; die Oberfläche folgt mit S4b.

## Umfang
- **Migration `0004_receipts.sql`** (`modules/spenden/internal/store/migrations`):
  - `receipts`: `id`, `year`, `seq` (1–999 999, `UNIQUE(year, seq)`), `number` (`printf('%04d-%04d')`, UNIQUE), `kind` (`SINGLE_MONEY|COLLECTIVE|SINGLE_IN_KIND`; S2a schreibt nur `SINGLE_MONEY`), `donor_id`, `total_cents`, `issued_on`, `exemption_id` (Bescheid der Fristregel), `html_enc` (≤ 64 KiB), `html_sha256` (hex über den Klartext ohne Fußzeile), `prev_sha256`, `recipient_enc`, `address_source` (`MANUAL|DONOR|CORE`), `state` (`ISSUED|REVOKED`), `revoked_reason?`, `replaces_id?` (Ersatz für, wird beim Einfügen gesetzt; statt `replaced_by` am alten, damit nichts Altes geändert wird), `issued_by_sub?`, `created_at`, `retain_until`.
  - `receipt_items(receipt_id, donation_id, active)`, PK beider IDs, `UNIQUE(donation_id) WHERE active = 1`.
  - `number_floors(id, year, floor, prev_next, restored_at, set_by_sub?, set_at)`: Untergrenzen nach Restore (je Jahr gilt `MAX(floor)`). Nur Einfügen, kein Ändern; die Zeilen sind der Nachweis für die Nummernliste (S2b).
  - Spalten in `settings`: `backup_confirmed_at`, `fee_clause` (0/1, NULL = nicht beantwortet).
  - Trigger: `receipts` nur `state` ISSUED→REVOKED mit `revoked_reason`, Leeren von `issued_by_sub`, Verlängern von `retain_until`. `receipt_items` nur `active` 1→0. `DELETE` erst nach `retain_until`, wie bei `donations`.
- **Nummer, Doppel, Kette** (`internal/store/receipts.go`): alles in einer Transaktion (`_txlock=immediate`, wie der Import mit `503 busy`). Jahr = Ausstellungstag Europe/Berlin. `seq = max(MAX(seq)+1, MAX(floor))`. `prev_sha256` = `html_sha256` der Bestätigung mit nächstkleinerem `seq` im Jahr; erste im Jahr: SHA-256 von `"vereinos spenden receipt chain v1 <JJJJ>"`. Verschlüsselt mit HKDF-Zweck `spenden receipt enc v1`, AD `receipts.html:<id>` bzw. `receipts.recipient:<id>`. `retain_until` = `retention.ReceiptRetainUntil`; die Zuwendung bekommt `ReceiptedDonationRetainUntil`, der Spender `setDonorRetention`. `VerifyChain(year)` prüft Verkettung, Lücken (außer erklärt durch `number_floors`) und, wenn der Schlüssel `ok` ist, den Hash jedes entschlüsselten Doppels.
- **Betrag in Worten** `internal/words`: `Euro(cents int64) (string, error)`, 1 bis 999 999 999 Cent. Beispiele: „ein Euro“, „einhunderteins Euro“, „eintausenddreihundertzweiundzwanzig Euro“, „zwölf Euro und fünfzig Cent“, „eine Million zweihunderttausend Euro“, „zwei Millionen Euro“.
- **Druckseite** `internal/printout` (Kopie des Musters aus `beitraege/internal/printout`): `html/template`, eingebettetes CSS mit Hash in der CSP `default-src 'none'; style-src 'sha256-…'`, kein Skript, A4. Immer Deutsch. Inhalt nach dem Mustertext unten. `Footer(number, sha256, kind)` hängt beim Ausliefern an: „Nr. 2026-0007 · Prüfwert 1a2b3c4d5e6f“. Die Vorschau bekommt stattdessen die Fußzeile „Vorschau – keine Zuwendungsbestätigung“.
- **API** (JSON, Fehler `{"error"}`, `Origin`-Prüfung):
  - `POST /api/receipts/preview {donation_id, recipient?}` (`spenden.bestaetigen`): Druckseite ohne Nummer, speichert nichts. Es gelten dieselben Prüfungen wie beim Ausstellen, ohne `confirm` und `liability_ack`.
  - `POST /api/receipts {donation_id, recipient?, confirm: true, liability_ack: true}` (`spenden.bestaetigen`): `201`, `text/html` mit Fußzeile, `no-store`, `nosniff`, Header `X-Receipt-Id` und `X-Receipt-Number`. Schreibt `RECEIPT_ISSUED`. Scheitert die Seite, wird nichts gespeichert.
  - `GET /api/receipts?year=&donor_id=` (`spenden.lesen`): `id`, `number`, `kind`, `donor_id`, `total_cents`, `issued_on`, `state`, `address_source`, `sha256_prefix` (12 Zeichen). Ohne Inhalt, Namen und Anschrift.
  - `POST /api/receipts/restore-ack {restored_at, next_numbers: {"2026": 15, …}, confirm: true}` (`spenden.bestaetigen`): `restored_at` muss der Markierung entsprechen. Anzugeben sind genau die Jahre vom Jahr der Markierung bis heute, jeder Wert ≥ `MAX(seq)+1`. Schreibt `number_floors`, `restore_ack` und `RESTORE_ACK` (alter/neuer Stand stehen in `number_floors`, nicht im `audit`).
  - `PUT /api/settings`: neues freies Feld `fee_clause` (bool). `POST /api/settings/backup-confirmed {confirm: true}` (`spenden.einrichten`) setzt `backup_confirmed_at` und schreibt `SETTINGS_CHANGED`/`BACKUP_CONFIRMED`. `GET /api/settings` liefert zusätzlich `fee_clause`, `backup_confirmed_at`, `restored_at`, `next_numbers` (je Jahr mit Bestätigungen).
- **Empfänger (Annahme):** Externe: Name aus `ext_name`, Anschrift aus `ext_address_enc` (`DONOR`). Ein mitgesendetes `recipient` ist dann `400 invalid`, fehlt die Anschrift: `409 address_missing`. Mitglieder: Name aus dem Register (`core.register.read`, Vor- und Familienname), Anschrift von Hand `recipient {street, postcode, city, country}` (`MANUAL`, Prüfung wie bei der Spender-Anschrift). Beides läuft nur durch `api.recipientFor` (siehe Schnittstelle).
- **Sperren beim Ausstellen (Reihenfolge):** `403` ohne Recht → `400 invalid`/`400 unconfirmed` (fehlt `confirm` oder `liability_ack`) → `409 restore_unconfirmed` → `503 key_unavailable`/`409 key_changed` → `409 backup_unconfirmed` → `409 settings_incomplete` (Vereinsname, Anschrift, Finanzamt, `tax_number`, `fee_clause`) → `409 exemption_expired` (`exemption.Allow`) → `409 exemption_incomplete` (Freistellung oder Anlage KSt ohne `period_to`) → `404` → `409 donor_blocked` → `409 not_receiptable` → `409 donation_receipted`.
- **Folgeänderungen:** `CancelDonation` einer Zuwendung in einer gültigen Bestätigung: `409 donation_receipted`. `DELETE /api/exemptions/{id}`: `409 in_use`. Die Restore-Sperre gilt nur für Bestätigungen. Täglicher Lauf: abgelaufene `receipts` mit Items und `number_floors` löschen, **vor** den Zuwendungen. `/vos/export` (Mitglied): Bestätigungen mit entschlüsseltem Doppel-HTML (ohne Schlüssel `html: null`). `/vos/erase`: Bestätigungen bleiben (`retained` + `receipts`). `/vos/records`: neue Datenart Doppel (lit. c, 10 Jahre, verschlüsselt, Hash-Kette).
- **Doku:** README (API, Codes mit Texten de/en als Quelle für S4b, R14-Hinweistext), `docs/datenschutz/spenden.md` (Abschnitt „Prüfpunkte R8/R14“, siehe unten), `docs/backup.md`: `spenden` ausdrücklich nennen, ohne `core.key` sind die Doppel verloren (E13). Modulversion **2026.11.4**.

## Nicht im Umfang
Oberfläche und Einrichtungs-Assistent (S4b); Anschrift aus dem Kern über K-A, Sammelbestätigung, Widerruf/Ersatz, Zweitschrift, Nummernliste mit Endpunkt zur Kettenprüfung, vereinfachter Nachweis (S2b); Sachspenden (S3); Aufwandsspende/Verzicht „Ja“ (S6); maschinelle Bestätigung ohne Unterschrift (`machine_receipts`); Mail an Spender.

## Akzeptanzkriterien
1. Migration 0004 läuft auf einer S1c-Datenbank. Tabellentest der Trigger: `UPDATE` von `html_enc`, `number`, `seq`, `html_sha256`, `prev_sha256` bricht ab; `active` 0→1 bricht ab; zweites aktives Item derselben Zuwendung bricht ab; `DELETE` vor `retain_until` bricht ab.
2. Ausstellen für ein Mitglied mit Hand-Anschrift ergibt `201` mit Nummer `2026-0001` und Fußzeile. Das Doppel in der DB enthält weder Name noch Straße im Klartext. Entschlüsselt ist es bytegleich zur Seite ohne Fußzeile, `html_sha256` passt. `RECEIPT_ISSUED` steht im `audit`, `retain_until` von Zuwendung und Spender sind verlängert.
3. Nummernkreis: Folgenummern ohne Lücke, neues Jahr (feste Uhr) beginnt bei `0001` mit dem Startwert der Kette. 20 parallele Ausstellungen auf verschiedene Zuwendungen ergeben 20 verschiedene, lückenlose Nummern und eine durchgehende Kette.
4. `VerifyChain`: intakt → `complete`. Gelöschte letzte Bestätigung (Trigger im Test entfernt), verändertes `html_enc` und veränderte `prev_sha256` → `broken` mit der Nummer der Bruchstelle. Eine Lücke mit passender `number_floors`-Zeile ist kein Bruch.
5. Tabellentest der Sperren in der Reihenfolge aus „Umfang“, je Code ein Fall. Dazu: Bescheid abgelaufen, Bescheid fehlt, Storno, Gegenleistung und Pflichtzahlung → keine Bestätigung. Eine zweite Bestätigung derselben Zuwendung ergibt `409 donation_receipted`. Rollen-Tabellentest je neuer Route.
6. Restore: Markierung neuer als `restore_ack` oder unlesbar → Ausstellen `409 restore_unconfirmed`, Erfassen weiter möglich. `restore-ack` mit falschem `restored_at`, fehlendem Jahr oder Wert < `MAX+1` → `400 invalid`. Gültig → nächste Nummer = gesetzter Wert, Zeile in `number_floors`, `RESTORE_ACK`.
7. `words.Euro` als Tabellentest: 1, 16, 17, 21, 100, 101, 1 000, 1 001, 1 322, 100 000, 1 000 000, 1 200 000, 2 000 000, 9 999 999,99 €; 0,01 € und 0,50 €; 0 und > 999 999 999 Cent ergeben einen Fehler.
8. Golden-Files der Druckseite für Freistellung + `fee_clause` an und für § 60a + `fee_clause` aus: Sie enthalten jede Zeile des Mustertexts (unten) in Reihenfolge, „Nein“ angekreuzt, Betrag in Ziffern und Worten, Tag der Zuwendung, keinen Dank und keine Werbung. Ein Name `<script>` erscheint escaped. Antwort-Header: CSP, `no-store`, `nosniff`.
9. Vorschau: gleiche Seite mit Vorschau-Fußzeile und ohne Nummer. Danach sind `receipts`, `audit` und die nächste Nummer unverändert.
10. Storno einer bestätigten Zuwendung → `409 donation_receipted`. Löschen des Bescheids einer Bestätigung → `409 in_use`. Fristlauf (feste Uhr nach `retain_until`) löscht Bestätigung, Items, Zuwendung und Spender in dieser Reihenfolge ohne Triggerfehler.
11. `/vos/export` (Mitglied) liefert das Doppel entschlüsselt. `/vos/erase` lässt es stehen und meldet `receipts` als `retained`. `/vos/records` nennt die Datenart Doppel. `sdk/vosconform` ist grün.
12. README, `docs/datenschutz/spenden.md` (Prüfpunkte R8/R14 zum Abhaken), `docs/backup.md` und Version 2026.11.4 sind aktualisiert; `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Ausstellen, Vorschau und Restore-Bestätigung nur mit `spenden.bestaetigen`; Liste mit `spenden.lesen` ohne Namen und Anschriften; Häkchen „Kern-Backup“ nur mit `spenden.einrichten`.
- Mitglieder-Anschrift von Hand wird **nur** im verschlüsselten Doppel und in `recipient_enc` gespeichert, nicht am Spender (E5). Frist: Ausstellungsjahr + 10 Jahre (E3, R13). Danach löscht der Fristlauf.
- Logs: nur Status, Anzahl, Laufzeit; keine Nummern, Beträge, Namen, Pseudonyme. `audit` ohne Inhalte.
- Hash über den Klartext ohne Fußzeile; der Prüfwert in der Fußzeile ist ein Präfix, kein Geheimnis. Konstante Kette je Jahr, damit auch eine direkt in der Datei gelöschte letzte Bestätigung auffällt, solange eine spätere existiert oder die Nummer auf Papier vorliegt.
- VM- oder Volume-Schnappschüsse am Supervisor vorbei erkennt die Sperre nicht (README, wie `beitraege`).

## Bedienung
Keine Oberfläche in diesem Job. README nennt die Texte (de/en) für S4b: Fehlercodes, den Haftungshinweis R14 vor jedem Ausstellen („Wer vorsätzlich oder grob fahrlässig eine unrichtige Bestätigung ausstellt oder Zuwendungen zweckwidrig verwendet, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, pauschal 30 % der Zuwendung).“ / en), das Häkchen „Kern-Backup mit `core.key` eingerichtet“ und den Restore-Dialog („Höchste Nummer auf Papier je Jahr“).

## Prüfpunkte R8/R14
Für `docs/datenschutz/spenden.md`. Ein Mensch hakt sie vor dem Merge ab, anhand der Golden-Files aus AK 8 als HTML/PDF. Regel: Ein Haken heißt „Wortlaut und Reihenfolge stimmen mit dem Muster überein (BMF 07.11.2013, Formular 034122 ‚Bestätigung über Geldzuwendung/steuerbegünstigte Einrichtung/Verein (2013)‘, laut Konzept weiter maßgeblich)“. Eine Abweichung führt zu einer Änderung im Template, nicht zu einem Haken mit Vermerk. Text, den das Template ausgibt (`…` = Wert):
- [ ] **R8-a Kopf:** „Aussteller (Bezeichnung und Anschrift der steuerbegünstigten Einrichtung)“ + Vereinsname/Anschrift; „Bestätigung über Geldzuwendungen“ (ohne „/Mitgliedsbeitrag“, weil nur Spenden bestätigt werden – zulässig nach Tz. 1?); „im Sinne des § 10b des Einkommensteuergesetzes an eine der in § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes bezeichneten Körperschaften, Personenvereinigungen oder Vermögensmassen“.
- [ ] **R8-b Felder:** „Name und Anschrift des Zuwendenden“, „Betrag der Zuwendung – in Ziffern –“, „– in Buchstaben –“, „Tag der Zuwendung“; Zeile „Es handelt sich um den Verzicht auf Erstattung von Aufwendungen Ja ☐ Nein ☒“ (Tz. 7: immer vorhanden).
- [ ] **R8-c Bescheid, genau eine Variante:** „Wir sind wegen Förderung … nach dem Freistellungsbescheid bzw. nach der Anlage zum Körperschaftsteuerbescheid des Finanzamtes … StNr. … vom … für den letzten Veranlagungszeitraum … nach § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes von der Körperschaftsteuer und nach § 3 Nr. 6 des Gewerbesteuergesetzes von der Gewerbesteuer befreit.“ **oder** „Die Einhaltung der satzungsmäßigen Voraussetzungen nach den §§ 51, 59, 60 und 61 AO wurde vom Finanzamt … StNr. … mit Bescheid vom … nach § 60a AO gesondert festgestellt. Wir fördern nach unserer Satzung …“. Annahme: StNr. kommt aus `settings.tax_number` – richtig?
- [ ] **R8-d Verwendung:** „Es wird bestätigt, dass die Zuwendung nur zur Förderung … verwendet wird.“ mit allen Zwecken des Bescheids (Tz. 4); Zweckbindung `earmark` wird nicht gedruckt – richtig? Bei `fee_clause`: „Es wird bestätigt, dass es sich nicht um einen Mitgliedsbeitrag handelt, dessen Abzug nach § 10b Abs. 1 des Einkommensteuergesetzes ausgeschlossen ist.“ (Wortlaut aus Sekundärquelle, gegen das BMF-Original prüfen).
- [ ] **R8-e Schluss:** Ort, Datum, leere Unterschriftszeile, „(Ort, Datum und Unterschrift des Zuwendungsempfängers)“, darunter `signer_name`. „Hinweis: Wer vorsätzlich oder grob fahrlässig eine unrichtige Zuwendungsbestätigung erstellt oder veranlasst, dass Zuwendungen nicht zu den in der Zuwendungsbestätigung angegebenen steuerbegünstigten Zwecken verwendet werden, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, § 9 Abs. 3 KStG, § 9 Nr. 5 GewStG). Diese Bestätigung wird nicht als Nachweis für die steuerliche Berücksichtigung der Zuwendung anerkannt, wenn das Datum des Freistellungsbescheides länger als 5 Jahre bzw. das Datum der Feststellung der Einhaltung der satzungsmäßigen Voraussetzungen nach § 60a Abs. 1 AO länger als 3 Jahre seit Ausstellung des Bescheides zurückliegt (§ 63 Abs. 5 AO).“
- [ ] **R8-f Form:** höchstens eine A4-Seite, kein Dank, keine Werbung (Tz. 2). Fußzeile mit Nummer und Prüfwert ist als „fortlaufendes alphanumerisches Zeichen“ zulässig (Tz. 3). Betrag in Worten als ein Wort ohne Entwertung mit „X“ (Tz. 5). PDF aus dem Browser genügt als „schreibgeschützt“ (BMF 06.02.2017) – oder Hinweis nötig? Unterschrift von Hand bleibt Pflicht (R 10b.1 Abs. 4 EStR).
- [ ] **R8-g Offen:** Spende vor Beginn der Steuerbefreiung bei § 60a (Tz. 14) – braucht es eine Sperre `received_on` ≥ Beginn? (Wenn ja: Folgejob, nicht S2a.)
- [ ] **R14:** Hinweistext (Bedienung) ist sachlich richtig; Pflicht-Häkchen `liability_ack` vor jedem Ausstellen genügt.

## Schnittstelle für S2b
```go
// store
type Recipient struct{ Name string; Address Address }            // Address aus donors.go
type AddressSource string                                         // "MANUAL" | "DONOR" | "CORE"
type ReceiptKind string                                           // SingleMoney, Collective, SingleInKind
type ReceiptDraft struct{ Kind ReceiptKind; Donor Donor; Donations []Donation; Exemption Exemption; Settings Settings; TotalCents int64 }
type IssueInput struct{ Kind ReceiptKind; DonorID string; DonationIDs []string; Recipient Recipient; Source AddressSource; ReplacesID string }
type Numbered struct{ Draft ReceiptDraft; Number string; IssuedOn time.Time; Recipient Recipient; ReplacesNumber string }
func (s *Store) PrepareReceipt(ctx context.Context, kind ReceiptKind, donorID string, donationIDs []string) (ReceiptDraft, error) // alle Sperren außer Restore/Key
func (s *Store) IssueReceipt(ctx context.Context, in IssueInput, render func(Numbered) ([]byte, error), sub string) (Receipt, []byte, error) // eine Tx: Nummer, Render, Seal, Kette, Items, Fristen, audit
func (s *Store) OpenReceipt(ctx context.Context, id string) (Receipt, []byte /*html ohne Fußzeile*/, Recipient, error)
func (s *Store) Receipts(ctx context.Context, f ReceiptFilter) ([]Receipt, error)
func (s *Store) VerifyChain(ctx context.Context, year int) (ChainResult, error) // {State: complete|broken, BrokenAt string, Gaps []Gap}
func (s *Store) RestoreLocked(ctx context.Context) (bool, error)
func (s *Store) AckRestore(ctx context.Context, restoredAt string, next map[int]int, sub string) error
// printout:  MoneyReceipt(Numbered) ([]byte, error)  ·  Footer(number, sha256 string, kind FooterKind /*Original|Preview|Duplicate*/) []byte
// words:     Euro(cents int64) (string, error)
// api:       recipientFor(ctx, donor store.Donor, manual *store.Address) (store.Recipient, store.AddressSource, error) – einzige Stelle, an der S2b K-A einhängt (zuerst CORE, sonst MANUAL)
```
S2b nutzt `IssueReceipt` mit `Collective` und mehreren `DonationIDs` (eine Tx je Spender im Massenlauf). Widerruf als `RevokeReceipt(ctx, id, reason, sub)` (setzt `REVOKED`, Items `active = 0`; die Trigger erlauben das schon), Ersatz über `ReplacesID`, Zweitschrift über `OpenReceipt` + `Footer(…, Duplicate)`.

## Vorbild
`modules/beitraege`: `internal/printout` (Template, CSS-Hash in der CSP, kein Skript), `internal/store/restore.go` und `restore-ack` mit Echo von `restored_at`, `confirm: true` als frische Bestätigung bei Downloads.

## Später
Zweitschrift und Nachdruck (S2b; bis dahin gibt es die Seite nur einmal beim Ausstellen), maschinelle Bestätigung nach Anzeige beim Finanzamt, Wirtschafts-Identifikationsnummer im Kopf, Sperre nach R8-g.
