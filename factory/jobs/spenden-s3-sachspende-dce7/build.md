## Runde 1
Status: FERTIG
Commits: 81607cc3 spenden: gifts in kind from private assets and their receipt (S3-i)
Geändert:
- `modules/spenden/internal/store/migrations/0007_in_kind.sql` (neu) – Tabelle `in_kind_details` (STRICT, `details_enc` 29–8192 Byte, `not_service = 1`, CHECK Kaufpreis bei Besitz < 1 Jahr) und Trigger: `in_kind_details_donation` (nur Original `IN_KIND`, gleiche Frist, Wert ≤ Kaufpreis bei `held_under_year`), `in_kind_details_immutable` (nur Frist verlängern), `in_kind_details_retained`, `donations_in_use`, `in_kind_details_period` (Frist folgt der Zuwendung, wenn eine Bestätigung sie verlängert), `simple_proofs_money`, `receipt_items_kind` (Sachbestätigung nur über Sachspende, alle anderen nur ohne). 0001–0006 unverändert.
- `store/in_kind.go` (neu) – `InKindInput`, `NewInKindDonation`, `InKind`, Prüfung mit Feld, Versiegeln/Öffnen (AD `in_kind_details.details:<donation_id>`, JSON ohne HTML-Escaping), `AddInKindDonation`, `ErrValueAboveCost`.
- `store/donations.go` – `KindInKind`, Notices `in_kind_business_assets`/`in_kind_valuation_missing`, `Donation.InKind`, `receiptable` für Sachspenden, Spalten der Details per Unterabfrage; Zeilen-Logik aus `addDonationsTx` nach `insertDonation` herausgezogen (Geld und Sache teilen sie); `PurgeDonations` löscht Details vor ihrer Zuwendung.
- `store/receipts.go` – `prepare` kennt `SINGLE_IN_KIND` (genau eine Zuwendung), Art der Zuwendung muss zur Art der Bestätigung passen (sonst `invalid`), Details für die Seite entschlüsselt.
- `store/proofs.go` – `ErrNotMoney` als erste Regel von `CheckProof`.
- `store/subjects.go` – Export entschlüsselt `in_kind`; `EraseMember` meldet `InKind`.
- `store/keys.go`, `store/store.go` – HKDF-Zweck `spenden in kind enc v1`.
- `printout/inkind.go` (neu) + Golden-Files `in-kind-freistellung.html`, `in-kind-feststellung60a.html` – Muster „Bestätigung über Sachzuwendungen“; der gemeinsame Bescheid-, Verwendungs-, Mitgliedsbeitrags- und Schlussteil liegt jetzt als Konstanten (`noticeBlock`, `usageLine`, `feeClause`, `closing`) in `collective.go` und wird von Geld-, Sammel- und Sachmuster genutzt (bestehende Golden-Files unverändert, Byte für Byte).
- `api/donors.go` – `POST /api/donations` mit `kind`/`in_kind`; `api/receipts.go` – `kind` in Vorschau/Ausstellen, `renderReceipt` verzweigt; `api/server.go` – Codes `value_above_cost` (400) und `not_money` (409), `field` im 400 bei `*store.RowError`, Store-Interface; `api/vos.go` – `retained` nennt `in_kind_details`; `api/records.go` – neuer Eintrag `in_kind_details`, TOM-Text.
- Tests: `store/in_kind_test.go`, `api/in_kind_test.go`, `printout/inkind_test.go` (neu); Schema-/Versionsprüfungen in bestehenden Store-Tests auf 0007/14 Tabellen angepasst.
- Doku: `docs/datenschutz/spenden.md` (Tabellenzeile `in_kind_details`, Abschnitt „Prüfpunkt R7“ a–g, Export/Löschung/Fristlauf), `modules/spenden/README.md` (Abschnitt „Sachspende (S3-i)“ mit [Annahme]-Markierungen und eigener Code-Tabelle), `docs/konzept-spenden.md` R7 „S3 (umgesetzt in S3-i, Prüfung offen)“, `module.json` 2026.11.10.

Prüfungen: ./scripts/check – grün („all checks passed“). `web` übersprungen (kein pnpm/node_modules in dieser Umgebung; `web/` nicht angefasst). Einziger übersprungener Go-Test in `modules/spenden` ist der bestehende `TestImage` (nur mit `VOS_SPENDEN_IMAGE_TEST=1`/Docker). `git diff main -- modules/spenden/internal/store/migrations/000[1-6]*` ist leer.

Review-Punkte: – (Runde 1)

Zuordnung der AK zu Tests:
1. `TestMigration0007` (Stand 0006 mit zwei Geldspenden und Bestätigung → 0007, Zeilen und `integrity_check`).
2. `TestAddInKindInvalid` (Store, 22 Fälle), `TestInKindDonationAPI` (HTTP mit `field`; Wert = Kaufpreis → 201).
3. `TestInKindNotReceiptable`, `TestInKindNotReceiptableAPI` (Vorschau und Ausstellen `409 not_receiptable`).
4. `TestInKindSealed` (Datei inkl. WAL ohne Freitexte; fremde `donation_id` öffnet nicht; ohne/anderer Schlüssel), auch `TestInKindDonationAPI`.
5. `TestInKindTriggers` (UPDATE/DELETE, Details zu Geld, Storno → Gegenbuchung, danach nicht bestätigungsfähig).
6. `TestInKindReceiptGolden`, `TestInKindReceiptFields`, `TestInKindReceiptRefuses`; Seite über HTTP in `TestInKindReceiptAPI`.
7. `TestInKindReceipt` (Store) und `TestInKindReceiptAPI` (Geld 0001, Sache 0002, Geld 0003, `numbers` → `complete`).
8. Widerruf + Ersatz mit Vermerk in beiden.
9. `TestInKindMoneyOnly` (Sammel mit expliziter Sachspende → `ErrInvalid`/400, Massenlauf, `not_money`, Trigger), API: Sammelvorschau `nothing_to_receipt`, Lauf-Vorschau zählt 0, `/api/simple-proofs` `409 not_money`.
10. `TestInKindExemptionExpired`, `TestInKindLocksAndRights` (Rollen-Tabelle für Erfassen und Ausstellen, `exemption_expired`).
11. `TestInKindPurgeAndExport`, `TestInKindVosAndLogs` (Export, Records, `retained`, täglicher Lauf mit Uhr).
12. `TestInKindVosAndLogs` (Log-Puffer ohne Freitexte, Beträge, Pseudonyme, IDs).

Hinweise für Reviewer:
- **Abweichungen vom Wortlaut der Spec:** (a) Ohne Datenschlüssel antwortet Erfassen `503 key_unavailable` – das ist der vorhandene Code „wie Anschrift Externer“; ein neuer Code `data_key_unavailable` hätte dieselbe Lage doppelt benannt. (b) Feldnamen tragen das Präfix `in_kind.` (etwa `in_kind.not_service`), analog zu `donor.member`; der Wert heißt in der API wie bei Geld `amount_cents` (Store: `ValueCents`), `value_above_cost` nennt `field: amount_cents`. (c) `field` steht ab jetzt in jedem 400 aus `*store.RowError`, auch bei Geld (nur zusätzlich, `error` bleibt).
- **Eigene Festlegungen [Annahme] (README/R7):** `valuation_note` frei, Pflicht nur bei `valuation_basis = OTHER`; `held_under_year` und `valuation_present` sind Pflichtfragen (`question_unanswered`), `not_service` fehlt oder `false` → `invalid`; Reihenfolge der Notices: R11 vor Betriebsvermögen vor fehlenden Unterlagen; Kaufpreis ohne Angabe „unbekannt“; Notiz und Wertgrundlage nicht auf der Bestätigung; Ankreuzzeilen mit „☒“.
- `POST /api/receipts` ohne `kind` bleibt `SINGLE_MONEY` (rückwärtskompatibel); Sachspende ohne `kind: SINGLE_IN_KIND` → `400 invalid`.
- Wortlaut des Sachmusters steht nur in `printout/inkind.go` (Kopf, Felder, Ankreuzzeilen) plus den geteilten Konstanten und den Golden-Files; bei Änderungen durch R7: `go test ./modules/spenden/internal/printout -run TestInKindReceiptGolden -update` und `mustertextR7` anpassen.
- `donationColumns` holt die Details mit sechs korrelierten Unterabfragen auf den Primärschlüssel (kein JOIN, weil die Spalten unqualifiziert in mehreren Abfragen genutzt werden).
- Prüfpunkt R7 a–g steht als Checkliste in `docs/datenschutz/spenden.md` (vor R9); der Maintainer gibt ihn parallel frei.

## Runde 2
Status: FERTIG
Commits: 0e84e811 spenden: export clear in-kind details without data key (S3-i review)
Geändert:
- modules/spenden/internal/store/subjects.go – neue Typen `MemberInKind`/`MemberDonation`; `/vos/export` eines Mitglieds gibt die Klartext-Angaben einer Sachspende (Herkunft, Besitz unter einem Jahr, Kaufpreis, Wertgrundlage, Unterlagen) auch ohne nutzbaren Datenschlüssel aus, die vier verschlüsselten Felder sind dann `null`, `details_unavailable: true`.
- modules/spenden/internal/store/donations.go – Kommentar an `PurgeDonations` neu umbrochen.
- modules/spenden/internal/store/in_kind_test.go – `TestInKindExportWithoutKey` (Export mit Schlüssel, ohne Schlüssel, mit anderem Schlüssel); bestehender Test an Zeigerfelder angepasst.
- modules/spenden/internal/api/in_kind_test.go – Export prüft zusätzlich `details_unavailable == false` mit Schlüssel.
- modules/spenden/README.md, docs/datenschutz/spenden.md – Verhalten ohne Datenschlüssel beschrieben.
Prüfungen: ./scripts/check – grün (# skipped 0)
Review-Punkte:
- security-1 [niedrig] Export ohne Schlüssel unvollständig: behoben (s. o.).
- code-1 [niedrig] 3 Kommentar `PurgeDonations`: behoben.
- code-1 [niedrig] 1 (i18n-Texte `value_above_cost`/`not_money`) gehört laut Review zu S3-ii, nicht übernommen; code-1 [niedrig] 2 (LEFT JOIN statt Unterabfragen) ist keine Text-/Doku-Sache und laut Auftrag nicht Teil dieser Runde.
Hinweise für Reviewer: Nur der Mitglieder-Export nutzt `MemberDonation` (eingebettetes `Donation`, äußeres `in_kind` überdeckt das innere im JSON). `GET /api/donations` bleibt unverändert (`in_kind: null` ohne Schlüssel). `details_unavailable` steht immer im Objekt (auch `false`), damit die Auskunft eindeutig ist; ein anderer Schlüssel (`key_changed`) zählt ebenfalls als „nicht verfügbar“.
