# Konzept: Spenden und Ehrenamt (Module `ehrenamt` und `spenden`)

Stand: freigegeben 2026-11-24. Überarbeitet nach Review 1 (Abschnitt 16); alle Entscheidungen E1–E14 freigegeben vom Maintainer am 2026-11-24 (Abschnitt 13). Grundlage: Anforderung des Maintainers (der Verein bekommt regelmäßig Geld-, Sach- und Aufwandsspenden und zahlt Übungsleitern und Ehrenamtlichen Aufwandsentschädigungen), [Architektur](architektur.md), [Konzept Beiträge](konzept-beitraege.md) (Aufbau, Datenschlüssel, SEPA, Druckseiten, R10 „Zuwendungsbestätigung später“), [Kern erreichen](../sdk/kern-erreichen.md), [Benachrichtigungen](../sdk/notifications.md), [Mail für Module](../sdk/mail.md), [Datenschlüssel](../sdk/datenschluessel.md).

**Alle steuerlichen und rechtlichen Aussagen sind fachliche Annahmen, nicht geprüft.** Sie stammen aus Websuchen am 2026-11-24 (Quellen in Abschnitt 15) und werden zu Mensch-Prüfpunkten R1…R15 (Abschnitt 9). VereinOS leistet keine Steuerberatung; die Module rechnen, erinnern und drucken nach Mustern, die Verantwortung für Inhalt und Abzugsfähigkeit bleibt beim Verein.

## 1. Ziel

**`ehrenamt`:** Die Kassenwartin sieht für jede Person, die für den Verein tätig ist (Übungsleiterin, Trainer, Vorstand, Helfer – Mitglied oder nicht), **worauf** sie Anspruch hat (Satzung, Vereinsordnung, Vorstandsbeschluss, Vertrag), was sie **abgerechnet** hat (Fahrten, Auslagen, Stunden, Pauschale), was **freigegeben** und **ausgezahlt** ist und wie viel von der **Übungsleiterpauschale** (§ 3 Nr. 26 EStG) bzw. **Ehrenamtspauschale** (§ 3 Nr. 26a EStG) im Jahr schon verbraucht ist. Auszahlung zuerst per Überweisungsliste und „bezahlt“ von Hand, später auch als SEPA-Überweisungsdatei (pain.001, Job EA5, E4). Verzichtet die Person, wird daraus eine **Aufwandsspende** im Modul `spenden`.

**`spenden`:** Die Kassenwartin erfasst Geld-, Sach- und Aufwandsspenden von Mitgliedern und Externen, druckt **Zuwendungsbestätigungen nach amtlichem Muster** (Einzel- und Sammelbestätigung) mit fortlaufender Nummer, bewahrt das **Doppel unveränderbar** auf und wird gewarnt, wenn der Freistellungs- oder Feststellungsbescheid des Vereins zu alt ist.

**Nicht im Umfang:** Buchhaltung (Kontenrahmen, Kasse, Jahresabschluss; die Buchhaltung bekommt CSV wie bei `beitraege`), Lohn- und Minijob-Abrechnung (nur Hinweis), Sponsoring-Verträge und -Rechnungen, Bestätigungen über Mitgliedsbeiträge (Abschnitt 3), elektronische Übermittlung an das Finanzamt (Später), Bankverbindung (FinTS/EBICS) – Dateien lädt ein Mensch mit TAN hoch, E-Mail an Externe (Abschnitt 3.1).

## 2. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Tätige Person** (`persons`) | wer für den Verein tätig ist: Mitglied (Pseudonym `member`) oder extern (Name im Modul). Bekommt Abrechnungen und Auszahlungen. Erst nach **Stammdaten-Freigabe** auszahlbar (Abschnitt 11). |
| **Anspruchsgrundlage** (`entitlements`) | warum eine Person etwas bekommt: Satzung, Vereinsordnung auf Grundlage der Satzung (z. B. Reisekostenordnung), Vorstandsbeschluss, Vertrag; mit Art (Fahrtkosten, Auslagen, Stundensatz, Pauschale), Sätzen, Gültigkeit, Pauschalen-Zuordnung und „regelmäßig (gewöhnlich monatlich)“. Ohne Grundlage keine Abrechnung. |
| **Abrechnung** (`claims`) | Antrag einer Person für einen Zeitraum mit Positionen (Fahrt km, Auslage mit Belegnummer, Stunden, Pauschale). Zustände: Entwurf → eingereicht → freigegeben/abgelehnt → ausgezahlt bzw. verzichtet. |
| **Fälligkeit** (`claims.due_on`) | Tag, an dem der Anspruch fällig wird: Einreichung, frühestens Ende des Abrechnungszeitraums. Nicht das Freigabedatum. Maßgeblich für die Verzichtsfrist (R6). |
| **Freigabe** | Prüfung einer eingereichten Abrechnung durch eine zweite Person (Vier-Augen-Prinzip, E2); dazu die **Stammdaten-Freigabe** neuer Personen, IBAN- und Grundlagen-Änderungen. |
| **Pauschalen-Konto** | je Person, Jahr und Art (`UEL` § 3 Nr. 26, `EHR` § 3 Nr. 26a): Freibetrag − anderweitig genutzt (Erklärung der Person) − im Verein steuerfrei zugeflossen (ausgezahlt oder verzichtete Vergütung, nach `paid_on`/`waived_on`). |
| **Erklärung der Person** (`declarations`) | Selbstauskunft je Jahr und Art: „Freibetrag bei anderen Auftraggebern in Höhe von … in Anspruch genommen“, nebenberuflich ja, Datum, Unterschrift auf Papier (Druck). |
| **Auszahlungslauf** (`payouts`) | Auswahl freigegebener Abrechnungen → Überweisungsliste (zuerst) bzw. pain.001-Datei (Job EA5). |
| **Verzicht** | die Person verzichtet nach Freigabe auf die Auszahlung; `ehrenamt` erzeugt einen **Verzichtsbeleg** mit Nummer und Prüfcode, `spenden` prüft den Prüfcode über den **Kopplungsschlüssel** und erfasst daraus die Aufwandsspende. |
| **Spender** (`donors`) | Mitglied (Pseudonym; Anschrift aus dem Kern, K-A) oder extern (Name, Anschrift verschlüsselt im Modul). |
| **Zuwendung** (`donations`) | Geldspende, Sachspende oder Aufwandsspende mit Datum, Betrag/Wert, Zweck (frei oder zweckgebunden). Unveränderlich; Korrektur über Storno. |
| **Zuwendungsbestätigung** (`receipts`) | Einzel- oder Sammelbestätigung nach amtlichem Muster mit Nummer `JJJJ-NNNN`; das **Doppel** ist die gespeicherte, unveränderliche und verschlüsselte Fassung samt Prüfsumme und Hash-Kette. |
| **Bescheid** (`exemptions`) | Freistellungsbescheid bzw. Anlage zum Körperschaftsteuerbescheid oder Feststellungsbescheid nach § 60a AO mit Finanzamt, Steuernummer, Datum, Zeitraum, begünstigten Zwecken. |
| **Vereinfachter Nachweis** | bei Zuwendungen bis 300 € per Überweisung oder Lastschrift reicht dem Spender der Kontoauszug plus ein vom Verein vorbereiteter Beleg (§ 50 Abs. 4 S. 1 Nr. 2 b EStDV); das Modul druckt diesen Beleg. |

## 3. Abgrenzung

### 3.1 Kern ↔ Module

| Daten | Wo | Warum |
|---|---|---|
| Mitglieder, Namen, Ein-/Austritt, Mitgliedsnummer, Konto-`sub` | Kern, gelesen über `core.register.read` | wie `beitraege`; Module speichern keine Mitgliedsnamen |
| Anschrift von Mitgliedern | Kern (K4); Module lesen sie **neu über K-A** (`core.register.address`) einzeln beim Ausstellen | für Bestätigungen gebraucht; das Modul speichert sie nur im verschlüsselten Doppel (E5) |
| Rollen (für Benachrichtigungen) | Kern, `core.roles.read` | Benachrichtigungen gehen nur an `subject` oder `role`, nicht an Inhaber eines Rechts ([notifications.md](../sdk/notifications.md)) |
| Vereinsname, Anschrift, Steuernummer, Bescheide | Modul `spenden` (`settings`, `exemptions`) | der Name auf der Bestätigung muss zum Freistellungsbescheid passen und ist deshalb eine bewusste Eingabe im Modul; der Kern gibt nur den Namen heraus (`vos-club.v1`), der dient als Vorschlag (siehe unten), Anschrift und Steuerdaten gar nicht |
| Anspruchsgrundlagen, Abrechnungen, IBAN tätiger Personen, Auszahlungen, Pauschalen | Modul `ehrenamt` | eigener Zweck, eigene Fristen |
| Spender, Zuwendungen, Bestätigungen, Doppel | Modul `spenden` | eigener Zweck, eigene Fristen |
| Datenschlüssel je Modul, Restore-Markierung | Kern leitet ab, Supervisor legt ab (`data_key: true`) | wie `beitraege` (V3a): IBAN in `ehrenamt`; Anschriften und Doppel in `spenden`; `restored_at` für die Restore-Sperren |
| Benachrichtigungen („Abrechnung wartet“, „Stammdaten warten“, „Bescheid läuft ab“) | Kern, `core.notifications.send`, `provides.notifications` | an die in `settings` gewählte Rolle; **Hinweis, kein Sicherheitsmerkmal** – der Kern antwortet immer `202`, auch ohne Empfänger |
| E-Mail an Mitglieder („Abrechnung freigegeben/ausgezahlt“, „Bestätigung liegt bereit“) | Kern K5, `core.mail.send`, `provides.mail` | nur an Mitglieder (`to.member`), **nur Text, keine Anhänge**; Externe bekommen Briefe, `egress: false` |

### 3.2 `ehrenamt` ↔ `spenden`

Module sprechen nur über die Kern-API; Ereignisse zwischen Modulen gibt es noch nicht (`core.events.publish` steht nur im Manifest-Parser, ein Bus fehlt). Deshalb im ersten Schritt eine **Übergabe über den Menschen mit Kopplungsschlüssel** (E11):

- **Kopplung:** `ehrenamt` erzeugt in der Einrichtung (Job EA3) einmal einen zufälligen Schlüssel (32 Byte, angezeigt als 52 Zeichen Base32 in Vierergruppen) und zeigt ihn nur einmal mit frischer Bestätigung an. Jemand mit `spenden.einrichten` trägt ihn in `spenden` ein (Job S6). Beide speichern ihn verschlüsselt mit dem eigenen Datenschlüssel. Neu erzeugen macht alte Prüfcodes ungültig (Hinweis, `audit`).
- **Verzichtsbeleg:** Nummer (`EV-2027-0012`), Person (Name bzw. „Mitglied Nr. …“), Betrag, Art (Auslagen/Vergütung), Anspruchsgrundlage, Fälligkeit, Verzichtsdatum und **Prüfcode** = HMAC-SHA256 mit dem Kopplungsschlüssel über die kanonische Zeile dieser Felder, gekürzt auf 16 Zeichen Base32.
- **`spenden` rechnet den Prüfcode nach** (`400 waiver_code_invalid`) und nimmt ohne eingetragene Kopplung **keine** Aufwandsspende an (`409 coupling_missing`). Die Nummer ist eindeutig. Abgleichsliste in beiden Modulen (Ablauf `spenden` 9).
- **Später:** Kern-Vertrag `waiver.v1` mit Zustellung von Modul zu Modul (K-C); dann entfällt die Abschrift.

### 3.3 Fachliche Abgrenzung

- **Sponsoring** (Gegenleistung: Werbung, Logo, Banner, Eintritt, Ware) ist **keine Spende**; dafür gibt es keine Zuwendungsbestätigung (R11). `spenden` fragt bei jeder Zuwendung „Erhält der Geber eine Gegenleistung?“ – bei „ja“ keine Bestätigung, Hinweis „Sponsoring/Leistung – an die Buchhaltung“.
- **Pflichtzahlungen von Mitgliedern:** Bei Spendern, die Mitglied sind, zweite Pflichtfrage „Steht die Zahlung im Zusammenhang mit Aufnahme, Umlage, Beitrag oder einer vom Verein erwarteten Zahlung?“ – bei „ja“ keine Bestätigung (nicht freiwillig, R11). Das Muster für Sportvereine bestätigt ausdrücklich, dass es sich nicht um Mitgliedsbeiträge handelt.
- **Mitgliedsbeiträge** bleiben in `beitraege`. Bei Vereinen, die Sport, kulturelle Freizeitbetätigung, Heimatpflege oder Freizeitzwecke fördern, sind sie nicht abziehbar (§ 10b Abs. 1 S. 8 EStG). Eine Bestätigung über Mitgliedsbeiträge für andere Vereine ist „Später“ und braucht einen Kern-Vertrag zwischen Modulen.
- **Zeit und Nutzungen** (Arbeitszeit, Überlassung eines Raums oder Autos) sind keine Spende (§ 10b Abs. 3 S. 1 EStG); der Weg dafür ist der vereinbarte Aufwandsersatz mit Verzicht (Aufwandsspende).
- **Lohn, Minijob, Honorar über den Pauschalen:** `ehrenamt` zeigt, wenn eine Auszahlung den restlichen Freibetrag übersteigt, und markiert den übersteigenden Teil als „nicht steuerfrei – Lohn/Minijob prüfen“. Es rechnet keine Lohnsteuer, keine Sozialversicherung und meldet nichts (R10).
- **Spenden an Dritte, Durchlaufspenden, Online-Spendenformular, Erbschaften:** nicht im Umfang.

## 4. Wiederverwendung aus `beitraege`

Go-`internal`-Pakete eines Moduls sind für andere Module nicht importierbar. Der Konzept-Beiträge-Beschluss E8 sagt: gemeinsames Paket unter `sdk/` erst, wenn zwei Nutzer stabil sind. Mit `spenden` (Datenschlüssel) und `ehrenamt` (IBAN, SEPA) gibt es den zweiten Nutzer (E1). Weil `spenden` zuerst kommt (E10), wird nur gehoben, was `spenden` braucht (X1a: Datenschlüssel); die SEPA-Grundlagen folgen vor `ehrenamt` (X1b). **`sdk/vosprint` kommt erst mit dem dritten Nutzer** – die Fabrik zieht es nicht vor; bis dahin kopieren beide Module das Muster.

| Vorhanden in `modules/beitraege/internal/…` | Nutzen in `ehrenamt`/`spenden` | Vorschlag |
|---|---|---|
| `crypt` (AES-256-GCM, HKDF-abgeleitete Schlüssel je Zweck, `key_check`, Laden aus `VOS_DATA_KEY_FILE`) | IBAN, Kopplungsschlüssel; Anschriften externer Spender, Doppel | nach `sdk/vosdatakey` heben, **generisch**: `Load`, `Derive(info)`, `Seal/Open(ad)`, `HMAC(info)`, `Check(text)`, ohne IBAN-Begriffe, nur Standardbibliothek. `beitraege` übergibt seine Infos (`"beitraege iban enc v1"` …), AD-Werte (`mandates.iban`, `settings.creditor_iban`) und `checkText` unverändert als Parameter. |
| `store/iban.go` `ValidIBAN` (ISO 13616, Länge je Land, nur SEPA) | IBAN-Prüfung | mit nach `sdk/vossepa` (X1b) |
| `sepa/translit.go` (SEPA-Zeichensatz), `Amount`, `bankdays.go` (TARGET2, Osterformel) | Überweisungsliste, später pain.001 | nach `sdk/vossepa` (X1b); `pain008.go` bleibt im Modul |
| `sepa/ids.go` (deterministische `MsgId`/`EndToEndId` per HMAC) | pain.001 (EA5) | Muster übernehmen, Schlüssel je Modul |
| `printout` (Druckseiten mit `html/template`, eine Inline-Style per Hash in der CSP, kein Skript, PDF macht der Browser; CSV mit Formelschutz) | Zuwendungsbestätigung, Doppel, Verzichtsbeleg, Erklärung, Überweisungsliste, Nummernliste | Muster kopieren |
| Restore-Sperre (`restored_at`, `restore_ack`, `RESTORE_ACK`) | Nummernkreis in `spenden` (S2a), Auszahlungen in `ehrenamt` (EA2) | gleiche Regeln (Abschnitt 11) |
| `audit` mit `IBAN_SHOWN`, `FILE_DOWNLOADED`, `STATE_CHANGED` | beide Module | gleiche Tabelle und Aktionen |
| Unveränderlichkeit per Trigger, `retain_until`, täglicher Fristlauf | Zuwendungen, Doppel, Abrechnungen | gleiches Muster (Imkerei 3e-i, Beiträge B1b) |
| Einrichtungs-Assistent (`provides.setup`, `SetupWizard` aus `@vereinos/ui`) | beide Module | wie `beitraege` B4b |

**Neu, später (Job EA5, E4):** `pain.001.001.09` (SEPA-Überweisung, DFÜ-Abkommen Anlage 3) mit `encoding/xml`, Golden-Files und XSD-Test mit `xmllint` im Docker-Test wie pain.008 (R12).

## 5. Datenmodell `ehrenamt` (SQLite)

Wie `beitraege`: `STRICT`, UUIDv4 als `TEXT`, Datum ISO, Beträge in **Cent als INTEGER**, nur EUR; Kern-Kennungen ohne Fremdschlüssel, beim Schreiben gegen den Rückweg geprüft.

```
settings        id=1, km_rate_cents (Vorgabe 30, R4), km_rate_moto_cents (20),
                single_approval_below_cents? (NULL = immer zwei Personen, Vorgabe; E2), single_approval_pending_cents?,
                single_approval_requested_by_sub? (Erhöhung wartet auf zweite Person), approver_role?, board_role?
                (Rollen-Schlüssel für Benachrichtigungen, Vorgabe `vorstand`), debtor_name, debtor_iban_enc, debtor_bic?,
                coupling_key_enc?, key_check, restore_ack
persons         id, member? (Pseudonym) | ext_name (1–100), ext_address JSON? (nur Überweisung außerhalb EWR),
                sub? (Konto, für Selbstbedienung; aus dem Register, bei Externen leer), iban_enc?, iban_hmac?, iban_last4?,
                holder_name?, iban_changed_at?, iban_changed_by_sub?, created_by_sub,
                confirmed_by_sub?, confirmed_at? (Stammdaten-Freigabe; NULL = nicht auszahlbar), active, retain_until?
person_changes  id, person_id, kind (IBAN|HOLDER|EXT_NAME), new_value_enc, requested_by_sub, requested_at,
                state (PENDING|CONFIRMED|REJECTED), decided_by_sub?, decided_at?   (Änderungen durch Dritte)
entitlements    id, person_id, basis (STATUTE|CLUB_RULES|BOARD_RESOLUTION|CONTRACT), basis_ref (≤ 200, z. B. „§ 9 Satzung“,
                „Reisekostenordnung 2026 § 3“, „Beschluss 2027-03-01 TOP 4“), basis_date, announced_on? (Bekanntgabe),
                statute_authorization_ref? (Fundstelle der Satzungsermächtigung, bei BOARD_RESOLUTION),
                club_founded_before_2015? (bool, bei BOARD_RESOLUTION), kinds JSON (TRAVEL, EXPENSE, HOURLY rate_cents,
                FLAT amount_cents/period), allowance (UEL|EHR|NONE), activity (≤ 100), regular (bool: gewöhnlich monatlich),
                valid_from, valid_to?, waiver_allowed (berechnet, siehe unten), state (PENDING|ACTIVE|ENDED),
                created_by_sub, confirmed_by_sub?, retain_until
declarations    id, person_id, year, allowance (UEL|EHR), used_elsewhere_cents, side_job_confirmed, signed_on,
                created_by_sub; UNIQUE(person_id, year, allowance)
claims          id, number UNIQUE (EA-JJJJ-NNNN), person_id, entitlement_id, period_from, period_to, state (DRAFT|SUBMITTED|
                APPROVED|REJECTED|PAID|WAIVED|CANCELLED), total_cents, allowance_cents, taxable_cents, created_by_sub,
                submitted_by_sub, submitted_at, due_on (= max(Einreichung, period_to)), approved_by_sub?, approved_at?,
                single_approval (bool), reject_reason?, paid_on?, waived_on?, retain_until
claim_items     id, claim_id, kind (TRAVEL|EXPENSE|HOURS|FLAT), on_date, purpose (≤ 200, ohne Gesundheits- oder Fremddaten),
                km?, vehicle?, receipt_no? (Belegnummer des Papierbelegs), hours_x100?, amount_cents
payouts         id, execution_date?, count, total_cents, debtor_iban_last4, mode (LIST; PAIN001 ab EA5), msg_id?, file_sha256?,
                state (CREATED|BOOKED|DISCARDED; SUBMITTED|REJECTED ab EA5), created_by_sub, state_by_sub
payout_items    id, payout_id, claim_id UNIQUE, person_id, holder_name (Kopie), iban_last4, end_to_end_id?, amount_cents,
                holder_mismatch (bool), retain_until
waivers         id, number UNIQUE (EV-JJJJ-NNNN), claim_id UNIQUE, amount_cents, kind (EXPENSE_REFUND|REMUNERATION),
                waived_on, check_code, created_by_sub, retain_until
audit           id, at, sub, action (IBAN_SHOWN|IBAN_CHANGED|PERSON_CONFIRMED|FILE_DOWNLOADED|STATE_CHANGED|CLAIM_APPROVED|
                CLAIM_REJECTED|WAIVED|DEBTOR_CHANGED|THRESHOLD_CHANGED|COUPLING_CREATED|RESTORE_ACK), object_id,
                detail (ohne IBAN, Namen, Beträge)
```

- **`waiver_allowed`** ist wahr bei `STATUTE`, `CLUB_RULES` und `CONTRACT`; bei `BOARD_RESOLUTION` nur mit `statute_authorization_ref` **oder** `club_founded_before_2015` (BMF 25.11.2014 Tz. 2, R6). Sonst Warnung „nicht aufwandsspendenfähig“; Abrechnung und Auszahlung bleiben möglich.
- **Pauschalen-Konto** wird gerechnet, nicht gespeichert: Freibetrag des Jahres (Konstanten-Tabelle im Code ab 2025: 2025 `UEL` 300 000/`EHR` 84 000 Cent, ab 2026 330 000/96 000 Cent; unbekanntes Jahr → `409 allowance_year_unknown`, kein stiller Rückfall, R1/R2) − `used_elsewhere_cents` − Σ `allowance_cents` der Abrechnungen mit `paid_on` im Jahr − Σ `allowance_cents` verzichteter Vergütungen (`WAIVED`, `REMUNERATION`) mit `waived_on` im Jahr. Zuordnung nach **Zufluss** (R2); die Mitzählung des Vergütungsverzichts ist vorsichtig und Prüfpunkt R6.
- **Fahrten und Auslagen** laufen nicht gegen den Freibetrag (Aufwendungsersatz gegen Nachweis, R4); **Stunden und Pauschalen** schon, wenn die Anspruchsgrundlage `UEL` oder `EHR` trägt.
- **Unveränderlich** ab `SUBMITTED`: Positionen; nach `APPROVED` nur Zustandswechsel. Korrektur: ablehnen und neu einreichen.

## 6. Datenmodell `spenden` (SQLite)

```
settings        id=1, club_name, club_address JSON, tax_number?, tax_office, signer_name?, machine_receipts (bool, Vorgabe
                false = Unterschrift von Hand), machine_receipts_notified_on? (Anzeige beim Finanzamt, R8), purposes JSON,
                notify_role? (Vorgabe `vorstand`), coupling_key_enc?, next_number_floor JSON? (je Jahr, nach Restore),
                backup_confirmed_at? („Kern-Backup eingerichtet“), key_check, restore_ack
exemptions      id, kind (FREISTELLUNG|ANLAGE_KST|FESTSTELLUNG_60A), office, issued_on, period_to? (letzter Veranlagungszeitraum),
                purposes JSON, created_by_sub
donors          id, member? (Pseudonym) | ext_name (1–100), ext_address_enc? (nur Externe, verschlüsselt),
                match_hmac? (HMAC über normalisierten Namen und PLZ, nur Externe, für den Dubletten-Hinweis),
                blocked (Art. 18), created_by_sub, created_at, retain_until?
donations       id, donor_id, kind (MONEY|IN_KIND|WAIVER), received_on, amount_cents, earmark? (≤ 100, Zweckbindung),
                consideration (bool), member_obligation? (bool, nur Mitglieder) – je true → keine Bestätigung,
                method (TRANSFER|DEBIT|CASH|OTHER|BANK_DEPOSIT)?, in_kind JSON? (Bezeichnung, Alter, Zustand, Kaufpreis, Herkunft PRIVATE,
                weniger als 1 Jahr im Besitz?, Wertbasis MARKET, Grundlage der Wertermittlung), waiver JSON? (Nummer EV-…,
                Prüfcode, Anspruchsgrundlage, Fälligkeit, Verzichtsdatum, Art), cancels_id?, created_by_sub, created_at,
                retain_until; UNIQUE(cancels_id) WHERE cancels_id IS NOT NULL; UNIQUE(waiver_number) WHERE kind = 'WAIVER'
receipts        id, number UNIQUE (JJJJ-NNNN), kind (SINGLE_MONEY|SINGLE_IN_KIND|COLLECTIVE), donor_id, year, total_cents,
                issued_on, exemption_id, html_enc (Doppel ohne Fußzeile, verschlüsselt), html_sha256 (über den Klartext),
                prev_sha256 (html_sha256 der vorigen Bestätigung im Jahr; erste: fester Startwert je Jahr),
                recipient_enc (Name, Anschrift zur Zeit der Ausstellung), address_source (CORE|MANUAL),
                state (ISSUED|REVOKED), revoked_reason?, replaced_by?, issued_by_sub, retain_until
receipt_items   receipt_id, donation_id, active (1 → 0 nur durch Widerruf, Trigger), PK(receipt_id, donation_id),
                UNIQUE(donation_id) WHERE active = 1
simple_proofs   id, donation_id UNIQUE, issued_on, html_enc, html_sha256, retain_until   (vereinfachter Nachweis)
audit           id, at, sub, action (RECEIPT_ISSUED|RECEIPT_REVOKED|RECEIPT_REPRINTED|EXEMPTION_CHANGED|ADDRESS_SHOWN|
                ADDRESS_READ_CORE|COUPLING_SET|RESTORE_ACK|…), object_id, detail
```

- **Fortlaufende Nummer:** in derselben Transaktion wie das Doppel (`_txlock=immediate`): `max(MAX(number)+1, next_number_floor[Jahr])`. Nur ausgestellte Bestätigungen bekommen eine Nummer; eine widerrufene behält ihre Nummer (`REVOKED`). Eine Lücke entsteht nur gewollt nach Restore (Abschnitt 11) und steht in der Nummernliste als „Lücke nach Wiederherstellung“.
- **Doppel:** das gerenderte HTML der ausgegebenen Bestätigung wird gespeichert, nicht nur die Daten – so bleibt es gleich, auch wenn sich Vorlage, Vereinsanschrift oder Bescheid ändern. Gespeichert und gehasht wird das HTML **ohne Fußzeile**; beim Ausliefern hängt das Modul die Fußzeile mit Nummer, den ersten 12 Zeichen von `html_sha256` und ggf. „Zweitschrift“ an. Trigger gegen `UPDATE`/`DELETE` vor `retain_until`. **Hash-Kette** über `prev_sha256` je Jahr; die Kassenprüfung zeigt „Kette vollständig“ oder die Stelle des Bruchs.
- **Verschlüsselung der Doppel** (`html_enc`, `recipient_enc`, `simple_proofs.html_enc`): AES-256-GCM mit eigenem HKDF-Zweck (`"spenden receipt enc v1"`), AD = Beleg-ID. Aufwand gering (dasselbe `sdk/vosdatakey`, Doppel werden nie durchsucht, nur einzeln geöffnet). Grund: Name und Anschrift stehen sonst im Klartext in jedem Modul-Backup, und die Verschlüsselung der Spender-Anschrift brächte nichts. **Zielkonflikt:** Ohne `core.key` (Kern-Backup) sind die Doppel unlesbar – § 50 Abs. 7 EStDV verlangt sie aber. Deshalb verlangt der Einrichtungs-Assistent das Häkchen „Kern-Backup mit `core.key` eingerichtet“ (`backup_confirmed_at`), die Sperre `409 key_changed` gilt wie in `beitraege`, und [docs/backup.md](backup.md) nennt `spenden` ausdrücklich (E13).
- **Eine Zuwendung höchstens in einer gültigen Bestätigung** (`UNIQUE(donation_id) WHERE active = 1`). Widerruf setzt `active = 0` und erlaubt die Ersatzbestätigung; die alte Zeile bleibt. Storno einer Zuwendung in einer gültigen Bestätigung nur nach Widerruf (`409 donation_receipted`).
- **Vereinfachter Nachweis und Bestätigung schließen sich aus:** `simple_proofs` nur bei `method ∈ {TRANSFER, DEBIT, BANK_DEPOSIT}` (Bareinzahlung bei der Bank, Entscheidung R9-e) und ≤ 300 €; eine nachgewiesene Zuwendung wird nicht storniert; eine Zuwendung mit `simple_proof` kommt in keine Bestätigung, eine bestätigte bekommt keinen `simple_proof` (Prüfung in derselben Transaktion, `409 already_proven`).
- **Fristen:** `receipts` und `simple_proofs` bekommen `retain_until` = Ende des Ausstellungsjahres + **10 Jahre** (E3; R13 bleibt Prüfpunkt). Zuwendungen ohne Bestätigung: 8 Jahre; eine bestätigte Zuwendung bleibt so lange wie ihr Doppel. Externer Spender ohne Zuwendung: `retain_until` = Erfassung + 1 Jahr.

## 7. Abläufe

### `ehrenamt`

1. **Einrichtung** (Assistent mit „Später“/„Jetzt nicht“): Kilometersätze, Freigabe-Regel (Vorgabe zwei Personen; optional Betragsgrenze für Einzelfreigabe, E2), Rollen für Benachrichtigungen (Auswahl über `core.roles.read`, Vorgabe `vorstand`), Vereinskonto als Auftraggeber (IBAN, mit frischer Bestätigung; Änderung schreibt `DEBTOR_CHANGED` und benachrichtigt `board_role`), Hinweis „Pauschalen nur für gemeinnützige Tätigkeit; Vorstandsvergütung nur, wenn die Satzung sie erlaubt“ (R5). Gibt es nur eine Person mit `ehrenamt.freigeben`, sagt der Assistent das deutlich: „Freigaben brauchen eine zweite Person mit dem Recht ‚Abrechnungen freigeben‘.“
2. **Person anlegen:** Mitglied aus dem Register wählen oder extern (Name). IBAN und Kontoinhaber optional. Selbstbedienung, wenn die Person ein Konto hat (`sub` aus dem Register). **Stammdaten-Freigabe:** eine neue Person ist erst auszahlbar, wenn jemand mit `ehrenamt.freigeben`, der sie **nicht** angelegt hat, sie bestätigt (`PERSON_CONFIRMED`). Ebenso Änderungen an IBAN, Kontoinhaber oder Name durch Dritte (`person_changes`). Ändert die Person ihre eigene IBAN selbst, wird die Änderung sofort gültig, die Person aber 3 Tage nicht in einen Lauf aufgenommen – Ausnahme nur durch Bestätigung einer **anderen** Person mit `ehrenamt.freigeben`.
3. **Anspruchsgrundlage erfassen:** Art (Satzung, Vereinsordnung, Vorstandsbeschluss, Vertrag), Fundstelle, Datum, bei Beschluss Bekanntgabe und Satzungsermächtigung bzw. „Verein vor 2015 gegründet“, Sätze, Gültigkeit, Pauschale `UEL`/`EHR`/keine, Tätigkeit, „regelmäßig (gewöhnlich monatlich)“. Prüfungen: `UEL` nur bei begünstigter Tätigkeit (Auswahl mit Hinweis, R1); `UEL` und `EHR` nie für dieselbe Tätigkeit (R2). Die Grundlage muss **vor** dem Tätigkeitszeitraum liegen, sonst Warnung „kein Anspruch für Aufwandsspende“ (R6). Neue oder geänderte Grundlagen sind `PENDING` bis zur Bestätigung durch eine zweite Person.
4. **Erklärung zu den Pauschalen:** je Jahr und Art ein Formular zum Drucken und Unterschreiben (nebenberuflich, anderweitig genutzter Betrag); erfasst werden nur Betrag, Häkchen und Datum, das Papier bleibt beim Verein. Ohne Erklärung des Jahres: Hinweis bei Freigabe, Markierung „Erklärung fehlt“.
5. **Abrechnung:** Person (selbst, mit `ehrenamt.abrechnen`) oder Erfasser (`ehrenamt.verwalten`) legt Positionen an: Fahrt (Datum, Anlass, km, Fahrzeug → Betrag aus Satz), Auslage (Betrag, Belegnummer; Belege bleiben auf Papier, E6), Stunden × Satz, Pauschale je Zeitraum. Vorschau zeigt Rest-Freibetrag. Einreichen sperrt die Positionen und setzt `due_on`.
6. **Freigabe:** jemand mit `ehrenamt.freigeben`, **nie** die abrechnende Person, nie der Erfasser und nie, wer die Person oder ihre aktuelle IBAN angelegt bzw. geändert hat (`403 same_person`). **Einzelfreigabe** durch den Erfasser nur, wenn eine Grenze eingestellt ist, die Summe der Abrechnungen dieser Person im Kalendermonat (einschließlich dieser) darunter bleibt und die Person samt IBAN von jemand anderem angelegt bzw. bestätigt wurde; `single_approval` wird gesetzt und in der Kassenprüfung markiert (E2). Die Freigabe zeigt Kontoinhaber, `iban_last4` und den Hinweis „IBAN geändert am … von …“. Benachrichtigung an `approver_role`. Freigabe teilt den Betrag in steuerfreien Teil und `taxable_cents`; ist `taxable_cents` > 0, verlangt sie das Häkchen „Hinweis Lohn/Minijob gelesen“ (R10). Ablehnung mit Grund.
7. **Auszahlung (E4):** Lauf aus freigegebenen Abrechnungen bestätigter Personen mit IBAN → Vorschau (Anzahl, Summe, übersprungene mit Grund: ohne IBAN, nicht bestätigt, IBAN-Sperre) → **Überweisungsliste** (Druck/CSV mit Empfänger, IBAN, Betrag, Verwendungszweck `EA-…`; Warnung, wenn der Kontoinhaber nicht zum Namen der Person passt, `holder_mismatch`; Abruf mit `ehrenamt.auszahlen`, frischer Bestätigung und `FILE_DOWNLOADED`). Die Kassenwartin überweist im Online-Banking und setzt je Abrechnung oder für den Lauf **„bezahlt am“ von Hand** (`BOOKED`, Abrechnungen `PAID` mit `paid_on`); „verworfen“ gibt die Abrechnungen wieder frei. Barauszahlung: „bar ausgezahlt am“ mit Quittungsdruck. Restore-Sperre ab diesem Job (Abschnitt 11). **Später (EA5):** pain.001.
8. **Verzicht → Aufwandsspende:** an einer freigegebenen, noch nicht ausgezahlten Abrechnung, nur wenn die Grundlage `waiver_allowed` ist und die Frist eingehalten ist: einmalig ≤ 3 Monate nach `due_on`, bei `regular` ≤ 1 Jahr (BMF 24.08.2016, R6). Die Person erklärt den Verzicht schriftlich (Druck „Verzichtserklärung“); die Kassenwartin bestätigt zusätzlich „Der Verein hätte auszahlen können“ (Werthaltigkeit, R6). Ergebnis: `WAIVED` mit `waived_on`, Verzichtsbeleg `EV-…` mit Prüfcode (Abschnitt 3.2). Teilverzicht nur als eigene Abrechnung (vor Freigabe teilen).
9. **Jahresübersicht:** je Person Summe steuerfrei/nicht steuerfrei, Pauschalen-Konto, Verzichte; Druck „Bescheinigung über steuerfreie Zahlungen“ für die Person (R2, Text als Entwurf bis geprüft); Kassenprüfungsliste (Stammdaten-Bestätigungen, Grundlagen, Freigaben mit Kennzeichen Einzelfreigabe, Verzichte, IBAN-Änderungen, Grenz-Änderungen).

### `spenden`

1. **Einrichtung:** Vereinsdaten (Name, Anschrift), Finanzamt, Steuernummer, **Bescheid** mit Datum, Art und Zwecken, Unterzeichner, Rolle für Benachrichtigungen, Häkchen „Kern-Backup eingerichtet“ (Abschnitt 6). „Bestätigungen maschinell ohne Unterschrift?“ ist aus (Vorgabe: Unterschrift von Hand); einschalten nur mit Datum der Anzeige beim Finanzamt und Hinweis auf die weiteren Voraussetzungen (R8). Hinweis auf die Haftung (R14).
   *Vereinsname aus dem Kern:* Ist im Modul noch nie ein Name gespeichert und das Feld leer, füllt der Assistent es mit dem Namen aus der Vereinsverwaltung des Kerns (`GET /api/v1/module/club`, höchstens 2 s, sonst bleibt das Feld leer) und sagt am Feld, dass er übernommen ist und mit dem Freistellungsbescheid abgeglichen werden soll. Gespeichert wird erst mit „Weiter“. Was jemand schon getippt hat, überschreibt der Vorschlag nie. Weicht ein gespeicherter Name später vom Kern ab, zeigt das Feld in Einstellungen und Assistent einen dezenten Hinweis mit dem Kern-Namen; das Modul ändert seinen Namen nie von selbst. Den Kern-Namen speichert das Modul nicht und schreibt ihn nicht ins Log.
2. **Bescheid-Prüfung** (§ 63 Abs. 5 AO, R3): Gibt es einen Bescheid der Art `FREISTELLUNG` oder `ANLAGE_KST`, gilt nur der neueste davon: Bestätigungen bis **Datum des Bescheids + 5 Jahre** (taggenau). Nur wenn es keinen solchen gibt, gilt ein `FESTSTELLUNG_60A`: bis **Ende des 3. Kalenderjahres** nach dem Datum der Feststellung. Täglich und vor jeder Bestätigung; 6 Monate vorher Benachrichtigung an `notify_role` und Hinweis in der Oberfläche; danach **keine Bestätigung mehr** (`409 exemption_expired`), Erfassen bleibt möglich. Tabellentests mit Grenzdaten (Vortag, Stichtag, Folgetag, Schaltjahr; Feststellung neben Freistellung).
3. **Spender:** Mitglied aus dem Register oder extern (Name, Anschrift). Dubletten-Hinweis für Externe über `match_hmac` (Name normalisiert + PLZ), ohne alle Anschriften zu entschlüsseln. Keine E-Mail-Adresse: Externe bekommen Briefe.
4. **Geldspende erfassen:** Spender, Datum Eingang, Betrag, Zahlart, Zweckbindung, Frage nach Gegenleistung und bei Mitgliedern nach Pflichtzahlung (Abschnitt 3.3). **Import aus CSV** (Job S1c, E14): Vorschau, Fehlerliste je Zeile, Zuordnung zu vorhandenen Spendern über Mitgliedsnummer bzw. Name + PLZ, ohne KI; für den Altbestand des laufenden Jahres. Abgleich aus Kontoauszug (CAMT) später.
5. **Sachspende erfassen:** Bezeichnung, Alter, Zustand, historischer Kaufpreis, Pflichtfrage „Stammt die Sache aus einem Betriebsvermögen?“ – bei „ja“ keine bestätigungsfähige Sachspende im ersten Schritt, Hinweis „bitte Steuerberatung; Entnahmewert wird später unterstützt“ (E7). Frage „Weniger als 1 Jahr im Besitz?“ – bei „ja“ Warnung: höchstens fortgeführte Anschaffungskosten (§ 10b Abs. 3 S. 3 EStG, R7). Wertbasis: gemeiner Wert/Marktwert, Grundlage der Wertermittlung (Rechnung, Vergleichspreis, Gutachten – Nummer/Beschreibung, keine Datei im ersten Schritt, E6), Bestätigung „Grundlage liegt vor“. Hinweis „Zeit und Nutzungen sind keine Spende“. Gebrauchte Sachen ohne Wertnachweis: Warnung „Wert nicht belegbar – keine Bestätigung empfohlen“.
6. **Aufwandsspende erfassen** (Job S6, mit `ehrenamt`, E10/E11): nur mit Verzichtsbeleg und eingetragener Kopplung; `spenden` prüft Prüfcode, Eindeutigkeit der Nummer und Frist (Verzicht ≥ Fälligkeit, ≤ 3 Monate bzw. ≤ 1 Jahr bei regelmäßiger Tätigkeit, R6).
7. **Bestätigen:**
   - **Zwei Muster:** Geldzuwendung (auch Aufwandsspende, mit „Es handelt sich um den Verzicht auf Erstattung von Aufwendungen: ja/nein“) und Sachzuwendung (mit Wertangaben und Herkunft). Pflichtangaben je Muster als Tabellentest: Betrag in Ziffern und Buchstaben, Tag der Zuwendung, Zweck, Bescheid mit Datum und Finanzamt, Haftungshinweis.
   - *Einzelbestätigung* je Zuwendung (Job S2a).
   - *Sammelbestätigung* je Spender und Jahr über Geldzuwendungen (Job S2b): Pflichtsatz „keine weiteren Bestätigungen über die enthaltenen Zuwendungen ausgestellt“ und Anlage mit Datum, Art (Geldzuwendung/Verzicht), Betrag und „Verzicht ja/nein“ je Zeile. Sachspenden nur einzeln (R8).
   - **Anschrift:** für Mitglieder liest das Modul sie beim Ausstellen über K-A aus dem Kern (Vorschau zeigt sie, `ADDRESS_READ_CORE`); fehlt K-A, ist das Feld im Kern aus oder leer, trägt die Kassenwartin sie von Hand ein (`address_source = MANUAL`). Für Externe kommt sie aus `ext_address_enc`. Sie landet nur im verschlüsselten Doppel (E5).
   - Ablauf: Vorschau → Ausstellen mit frischer Bestätigung → Nummer, Doppel, Druckseite (PDF über den Browser). **Massenlauf** „Sammelbestätigungen 2027“ mit Vorschau (Anzahl, Spender ohne lesbare Anschrift einzeln aufgelistet zum Nachtragen) und einem Druck je Spender; mit K-A sind Mitglieder ohne Handarbeit dabei.
   - *Widerruf/Korrektur:* nur mit Grund; `REVOKED`, Zuordnungen `active = 0`, Ersatzbestätigung mit neuer Nummer und Vermerk „ersetzt Nr. …“; Hinweis „Original vom Spender zurückfordern“ (R8).
8. **Vereinfachter Nachweis bis 300 €:** nur für Überweisung oder Lastschrift (R9), auf Wunsch Druck des Belegs nach § 50 Abs. 4 S. 1 Nr. 2 b EStDV (Zweck, Freistellung, Spende oder Mitgliedsbeitrag) – ohne Nummernkreis, mit Doppel in `simple_proofs`; schließt eine Bestätigung aus (Abschnitt 6). Grenze als Konstante (30 000 Cent).
9. **Auswertungen:** Spenden je Jahr, Art, Zweckbindung (Nachweis der zweckentsprechenden Verwendung, § 50 Abs. 7 EStDV), offene Bestätigungen, **Nummernliste je Jahr** als Druck (ausgestellt, widerrufen, Lücken nach Restore) mit Prüfung der Hash-Kette, Abgleich Verzichtsbelege mit `ehrenamt` (CSV in beiden Modulen); CSV an die Buchhaltung.
10. **Meine Spenden** (Später): Mitglieder mit Konto sehen ihre Zuwendungen und laden ihre Bestätigungen; Mail „Bestätigung liegt bereit“ mit Link über `core.mail.send`.

Alle Texte über i18n (de, en). Die **Bestätigung selbst** ist immer Deutsch, weil das Muster amtlich ist; die Oberfläche bietet Englisch. Material-3-Tokens aus `web/ui`, Oberflächen unter `modules/ehrenamt/web` und `modules/spenden/web`, Listen am Handy lesbar.

## 8. Rechte

| Recht | Darf | Rollenvorschlag |
|---|---|---|
| `ehrenamt.abrechnen` | eigene Abrechnungen anlegen, einreichen, eigene Übersicht und Pauschalen-Konto sehen; eigene IBAN hinterlegen | Übungsleiter, Ehrenamtliche |
| `ehrenamt.lesen` | alle Abrechnungen, Pauschalen, Auswertungen; IBAN nur `…last4` | Vorstand, Kassenprüfung |
| `ehrenamt.verwalten` | Personen, Anspruchsgrundlagen, Erklärungen, Abrechnungen für andere erfassen | Kassenwart, Geschäftsstelle |
| `ehrenamt.freigeben` | Abrechnungen anderer freigeben/ablehnen; Stammdaten anderer bestätigen; Grenz-Erhöhung bestätigen | Vorstand |
| `ehrenamt.auszahlen` | volle IBAN, Auszahlungsläufe, Liste/Datei, „bezahlt“, Verzicht buchen | Kassenwart |
| `ehrenamt.einrichten` | Einrichtung, Vereinskonto, Sätze, Freigabe-Grenze (Erhöhung erst nach zweiter Person), Kopplungsschlüssel | Kassenwart |
| `spenden.lesen` | Spenden, Bestätigungen, Auswertungen, Nummernliste; Anschriften maskiert | Vorstand, Kassenprüfung |
| `spenden.verwalten` | Spender und Zuwendungen erfassen, importieren, stornieren | Kassenwart, Geschäftsstelle |
| `spenden.bestaetigen` | Bestätigungen ausstellen, widerrufen, Doppel drucken, Anschrift sehen, Restore bestätigen | Kassenwart |
| `spenden.einrichten` | Vereinsdaten, Bescheide, Unterzeichner, Kopplungsschlüssel | Kassenwart, Vorstand |

`right_requires` wie `beitraege` (alles außer `abrechnen` braucht `…lesen`). Rollenvorschlag `freigeben` bewusst beim Vorstand, nicht beim Kassenwart. Keines in `provides.guest_rights` – externe Übungsleiter als Gäste mit `ehrenamt.abrechnen` erst später (E9). Selbstbedienung nur auf eigene Person (`persons.sub` = `sub` des Tokens). Rollen-Tabellentest je Route, dazu der Tabellentest „Erfasser = Anleger der Person = Freigeber“ → `403 same_person`.

## 9. Rechtsrahmen (fachliche Annahmen, nicht geprüft) – Mensch-Prüfpunkte R1…R15

| # | Thema | Fachliche Annahme im Konzept | Mensch prüft | vor Job |
|---|---|---|---|---|
| R1 | Übungsleiterpauschale § 3 Nr. 26 EStG | 2025 3.000 €, ab 2026 **3.300 €** je Person und Jahr (Steueränderungsgesetz 2025, BGBl. I 2025 Nr. 363); nur nebenberuflich (≤ ⅓ einer Vollzeitstelle), begünstigte Tätigkeiten, Auftraggeber gemeinnützig oder öffentlich-rechtlich, nur ideeller Bereich/Zweckbetrieb | Tätigkeitsliste, Nebenberuflichkeit | EA1b |
| R2 | Ehrenamtspauschale § 3 Nr. 26a EStG | 2025 840 €, ab 2026 **960 €**; nicht zusätzlich zu Nr. 26 für dieselbe Tätigkeit; Freibetrag je Person über alle Auftraggeber, Zuordnung nach Zufluss; Erklärung der Person genügt als Nachweis | Kombination, Zuflussprinzip, Text der Erklärung und der Jahresbescheinigung | EA1b |
| R3 | Bescheid-Fristen § 63 Abs. 5 AO | Freistellungsbescheid/Anlage KSt: 5 Jahre ab Datum des Bescheids; § 60a-Feststellung: 3 Kalenderjahre, **nur** wenn noch kein Freistellungsbescheid bzw. keine Anlage erteilt wurde (Wortlaut gesetze-im-internet.de, im Review belegt) | Rechenregel und Grenzfälle | S1a |
| R4 | Fahrtkosten | 0,30 €/km Pkw, 0,20 €/km Motorrad (Dienstreise-Satz; 0,38 € ab 2026 gilt nur für die Entfernungspauschale); Aufwendungsersatz gegen Einzelnachweis läuft nicht gegen die Pauschalen; Verein darf weniger erstatten | Nachweis-Anforderungen, Trennung bei Pauschalen-Empfängern | EA1b |
| R5 | Vergütung des Vorstands | nur, wenn die Satzung sie zulässt (§ 27 Abs. 3 S. 2 BGB); Haftungsprivileg § 31a BGB ab 2026 bis 3.300 € im Jahr (laut CMS, Norm nicht im Wortlaut geprüft) | Hinweistext im Assistenten, § 31a BGB im Wortlaut | EA1a |
| R6 | Aufwands- und Rückspende (BMF 25.11.2014, ergänzt 24.08.2016) | Anspruch vor der Tätigkeit eingeräumt durch Satzung, Vereinsordnung auf Satzungsgrundlage, Vertrag oder Vorstandsbeschluss **mit Satzungsermächtigung** (Ausnahme: Verein vor dem 01.01.2015 gegründet; Tz. 2); nicht unter der Bedingung des Verzichts; Verzicht ≤ 3 Monate nach Fälligkeit, bei regelmäßiger (gewöhnlich monatlicher) Tätigkeit ≤ 1 Jahr (2016, im Review belegt); Werthaltigkeit; Höhe belegbar; Bestätigung kennzeichnet den Verzicht. **Neu:** Fälligkeit = Einreichung, frühestens Ende des Zeitraums – ist das die richtige Lesart? Zufluss beim Verzicht auf **Vergütung** (Rückspende): zählt er gegen den Freibetrag (vorsichtig: ja)? | Fälligkeit, Vergütungsverzicht, Text der Verzichtserklärung | EA3, S6 |
| R7 | Sachspenden § 10b Abs. 3 EStG | Privatvermögen: gemeiner Wert; innerhalb der Frist des § 23 EStG (Besitz < 1 Jahr) höchstens fortgeführte Anschaffungskosten; Nutzungen und Leistungen nicht abziehbar; Grundlagen des Werts aufzeichnen (§ 50 Abs. 7 S. 3 EStDV); Betriebsvermögen im ersten Schritt nicht unterstützt (E7) | Felder und Warnungen | S3 (umgesetzt in S3-i, Prüfung offen) |
| R8 | Muster und Form | Muster nach BMF-Schreiben vom 07.11.2013 (§ 50 Abs. 1 EStDV) weiter maßgeblich, dürfen selbst erstellt werden; Sammelbestätigung nur Geld, mit Erklärungssatz und Anlage; **maschinell ohne Unterschrift** nur nach Anzeige beim Finanzamt, mit gegen unbefugte Eingriffe gesichertem Verfahren und Verknüpfung von Buchung und Bestätigung (R 10b.1 Abs. 4 EStR) – `spenden` ist keine Buchführung, daher Vorgabe Unterschrift von Hand; Versand als schreibgeschützte Datei (BMF 06.02.2017); Korrektur: alte zurückfordern | Wortlaut je Muster, ob `spenden` die Voraussetzungen der maschinellen Bestätigung erfüllen kann, PDF aus dem Browser als „schreibgeschützt“ | S2a |
| R9 | Vereinfachter Nachweis § 50 Abs. 4 S. 1 Nr. 2 b EStDV | bis **300 €**, nur mit Bareinzahlungsbeleg oder Buchungsbestätigung eines Kreditinstituts (also Überweisung/Lastschrift, nicht Bargeld an die Kasse) + Beleg des Vereins mit Zweck, Freistellung, Spende/Beitrag | Belegtext | S2b |
| R10 | Lohn/Minijob | Zahlungen über den Pauschalen sind steuerpflichtig; Minijob-Grenze 2026 603 €/Monat (rechnerisch aus 13,90 € Mindestlohn) – das Modul gibt nur Hinweise | Hinweistexte | EA1b |
| R11 | Sponsoring, Pflichtzahlungen | Leistung mit Gegenleistung ist keine Zuwendung (Sponsoring-Erlass BMF 18.02.1998; BFH XI R 6/03); Aufnahmespenden, Umlagen und erwartete Zahlungen von Mitgliedern sind nicht freiwillig | Fragen und Hinweistexte | S1b |
| R12 | SEPA-Überweisung | `pain.001.001.09` nach DFÜ-Abkommen Anlage 3, Zeichensatz, keine Adresse im EWR | aktuelle Anlage 3, Upload bei 2–3 Banken | EA5 |
| R13 | Aufbewahrung | Doppel und Aufzeichnungen aufbewahren (§ 50 Abs. 7 EStDV, **ohne eigene Frist**); Annahme Buchungsbeleg nach § 147 AO, 8 Jahre (BEG IV), manche Quellen 10 Jahre. **Entscheidung E3:** Doppel 10 Jahre – das ist eine Abwägung zulasten der Datensparsamkeit und wird nach der Prüfung angepasst (8 Jahre, falls ausreichend); übrige Belege 8 Jahre | Frist, Aufbewahrung des Verzichtsbelegs | EA1a, S1a |
| R14 | Haftung § 10b Abs. 4 EStG | wer vorsätzlich oder grob fahrlässig eine unrichtige Bestätigung ausstellt oder Zuwendungen zweckwidrig verwendet, haftet mit **30 %** der Zuwendung; vorrangig der Verein | Hinweis im Assistenten und vor jedem Ausstellen | S2a |
| R15 | Anschrift aus dem Kern (K-A) | Lesen der Mitglieder-Anschrift für die Bestätigung ist lit. c (Pflichtangabe im Muster); Zweckbindung „Zuwendungsbestätigung“ im Verzeichnis des Kerns und des Moduls | Rechtsgrundlage, Text der Zustimmung bei Installation | K-A |

Weiter, nicht eingeplant: **Elektronische Zuwendungsbestätigung** (§ 50 Abs. 2 EStDV, Übermittlung an das Finanzamt mit Vollmacht und Steuer-ID des Spenders; das Doppel entfällt dann) – braucht ERiC/ELSTER-Anbindung, Egress und Steuer-IDs; „Später“. **Zuwendungsempfängerregister** beim BZSt (seit 2024, § 60b AO): das Modul zeigt nur den Hinweis „Eintrag prüfen“; die Wirtschafts-Identifikationsnummer des Vereins kann als optionales Feld in `settings` kommen, sobald das Muster sie verlangt.

## 10. DSGVO

| Datenart | Zweck, Rechtsgrundlage | Frist |
|---|---|---|
| Tätige Person (Pseudonym oder Name), Tätigkeit | Abrechnung; lit. b (Vereinbarung/Satzung) | mit der letzten Abrechnung bzw. bis `retain_until` der Belege |
| IBAN, Kontoinhaber (verschlüsselt), ausstehende Änderungen | Auszahlung; lit. b | bis 14 Monate nach der letzten Auszahlung, dann löschen; Beleg behält `iban_last4`; abgelehnte Änderungen sofort |
| Anspruchsgrundlagen | Nachweis des Anspruchs (auch für Aufwandsspende); lit. c | wie Abrechnungen |
| Erklärung zu den Pauschalen | Steuerfreiheit belegen; lit. c | wie Abrechnungen (R13) |
| Abrechnungen, Positionen, Auszahlungen, Verzichtsbelege | Buchungsbeleg; lit. c | Jahresende + 8 Jahre (R13) |
| Spender extern (Name, Anschrift verschlüsselt, `match_hmac`) | Bestätigung; lit. c | wie seine Zuwendungen; ohne Zuwendung Erfassung + 1 Jahr |
| Anschrift von Mitgliedern (aus dem Kern, K-A) | Bestätigung; lit. c | **nicht gespeichert** außer im verschlüsselten Doppel |
| Zuwendungen | Aufzeichnung nach § 50 Abs. 7 EStDV; lit. c | Jahresende + 8 Jahre (R13); bestätigte so lange wie ihr Doppel |
| Doppel und vereinfachter Nachweis (Name, Anschrift, verschlüsselt) | Aufbewahrungspflicht; lit. c | Jahresende der Ausstellung + **10 Jahre** (E3; R13) |
| `audit` | Nachvollziehbarkeit; lit. f | 2 Jahre, ohne IBAN, Namen, Anschriften, Beträge |

- **Keine Steuer-ID, kein Geburtsdatum, keine Sozialversicherungsnummer, keine E-Mail-Adressen** – weder in `ehrenamt` noch in `spenden`. Freitexte (Anlass, Zweck) mit Hinweis „keine Gesundheitsdaten, keine Namen Dritter“.
- **`/vos/erase` (`subject_kind=member` und Konto):**
  - `ehrenamt`: offene Entwürfe und ausstehende Änderungen löschen; IBAN löschen, wenn keine Auszahlung offen ist; Person gesperrt (Art. 18). Abrechnungen, Auszahlungen, Verzichte bleiben unter dem Pseudonym bzw. mit `ext_name` bis Fristende (Art. 17 Abs. 3 lit. b).
  - `spenden`: Spender `blocked`; Zuwendungen bleiben unter dem Pseudonym bzw. der Spender-ID; **Doppel bleiben vollständig** bis Fristende, danach löscht der Fristlauf Doppel, Zuwendung und Spender. Externe ohne Zuwendung werden sofort gelöscht. Die Oberfläche zeigt „gelöschter Spender“; neue Bestätigungen gibt es nicht.
- **Externe** (kein Kern-Konto, keine Mitgliedschaft): Auskunft und Löschung über die Kassenwartin, Druck „Auskunft Spender“ bzw. „Auskunft tätige Person“ (Muster `beitraege` Ablauf 10).
- **`/vos/export`:** eigene Abrechnungen mit Positionen, Pauschalen-Konto, Erklärungen, Verzichte; eigene Zuwendungen und Doppel der eigenen Bestätigungen (entschlüsselt, HTML). Volle IBAN nur an die Person selbst.
- **`/vos/records`** nach `vos-records.v2`: je Datenart Zweck, Rechtsgrundlage, Frist; Empfängerkategorien Finanzamt (auf Anforderung) und Bank (Überweisung); keine Drittlandübermittlung; Maßnahmen (Verschlüsselung, Vier-Augen, Hash-Kette). `docs/datenschutz/ehrenamt.md` und `…/spenden.md`.
- **Logs:** keine Namen, Anschriften, IBAN, Beträge, Nummern, Pseudonyme; nur Anzahlen und Laufkennungen.

## 11. Sicherheit

- **Datenschlüssel** wie `beitraege` (`data_key: true`, `key_check`, Sperre `409 key_changed`). `ehrenamt` verschlüsselt IBAN und Kopplungsschlüssel, `spenden` Anschriften Externer, Doppel und Kopplungsschlüssel; je Zweck ein HKDF-abgeleiteter Schlüssel (`sdk/vosdatakey`, E1). Verlust von `core.key` macht Doppel unlesbar → Kern-Backup ist Pflicht (Abschnitt 6, E13).
- **Restore in `spenden`** (Job S2a): Ist `restored_at` neuer als `restore_ack`, sind Ausstellen, Widerruf und vereinfachter Nachweis gesperrt (`409 restore_unconfirmed`). Jemand mit `spenden.bestaetigen` bestätigt mit frischer Bestätigung und setzt „nächste Nummer ab …“ je betroffenem Jahr (≥ höchste gedruckte Nummer laut Papier, nie kleiner als `MAX+1`); `RESTORE_ACK` hält alten und neuen Stand fest. Hinweis: verlorene Doppel aus den Papierkopien nacherfassen und in der Kassenprüfung vermerken. VM- oder Volume-Schnappschüsse am Supervisor vorbei erkennt das nicht (README, wie `beitraege`).
- **Restore in `ehrenamt`** (Job EA2): dieselbe Sperre für neue Läufe, „bezahlt“ und Verzicht, bis „Auszahlungen seit <Backup-Zeit> mit dem Kontoauszug geprüft“ bestätigt ist – sonst stehen bezahlte Abrechnungen wieder auf `APPROVED` und werden doppelt überwiesen.
- **Auszahlung:** im ersten Schritt nur Überweisungsliste (E4); Abruf mit `ehrenamt.auszahlen`, frischer Bestätigung und `FILE_DOWNLOADED`, `no-store`, CSV mit Formelschutz; die Liste enthält volle IBAN und wird nicht gespeichert. **Später (EA5):** pain.001 mit `encoding/xml`, deterministischen IDs, Datei nicht gespeichert (gegen `file_sha256` neu erzeugt), Download nur per `POST` mit Origin-Prüfung, höchstens 1 000 Transaktionen je Datei.
- **Vier-Augen (E2), serverseitig erzwungen:**
  - Freigabe nie durch abrechnende Person, Erfasser oder Anleger/Änderer der Person bzw. ihrer IBAN (`403 same_person`).
  - Stammdaten-Freigabe für neue Personen, IBAN-/Inhaber-/Namensänderungen durch Dritte und Anspruchsgrundlagen; vorher kein Lauf.
  - Einzelfreigabe nur unter der Grenze, **kumuliert je Person und Kalendermonat** (kein Aufteilen in Teilbeträge), nie für Personen/IBANs desselben `sub`.
  - Grenze **erhöhen** wird erst wirksam, wenn eine zweite Person mit `ehrenamt.freigeben` bestätigt; **senken** sofort. `THRESHOLD_CHANGED` im `audit`, Benachrichtigung an `board_role`.
  - Freigabe und Liste zeigen Kontoinhaber, IBAN-Änderungen und `holder_mismatch`.
  - Benachrichtigungen sind nur Hinweis; die Sicherheit kommt aus den Sperren und der Kassenprüfungsliste.
- **IBAN-Wechsel durch die Person selbst:** sofort gültig, 3 Tage keine Aufnahme in einen Lauf, Ausnahme nur durch eine **andere** Person mit `ehrenamt.freigeben`.
- **Bestätigungen:** Ausstellen mit frischer Bestätigung; Doppel unveränderlich per Trigger und verkettet (`prev_sha256`), damit auch eine direkt in der Datei gelöschte letzte Bestätigung auffällt; Nummernliste für die Kassenprüfung; Hash in der Fußzeile (nicht im gehashten HTML); Nummern ohne Dubletten (Test: parallele Ausstellungen); Druckseiten `html/template`, CSP `default-src 'none'` mit einem Style-Hash, `no-store`, `nosniff`; Betrag in Worten aus einer getesteten Funktion (Tabellentest 0,01 € bis 9 999 999,99 €).
- **Kopplungsschlüssel:** einmal angezeigt, verschlüsselt gespeichert, nie in Logs oder `audit`-Details; Prüfcode-Vergleich in konstanter Zeit.
- **K-A:** einzelner bzw. kleiner Stapelabruf je Ausstellung, kein Massenabzug aller Anschriften; das Modul cached nichts.
- **CSV:** Formelschutz wie Imkerei/Beiträge.

## 12. Aufteilung in Jobs (Reihenfolge, je ≤ 12 Akzeptanzkriterien)

Reihenfolge nach E10: zuerst `spenden` (Bestätigungen zum Jahresende), danach `ehrenamt`; die Aufwandsspende (S6) kommt mit `ehrenamt`. Aus X1 wird vorab nur gehoben, was `spenden` braucht. K-A liegt vor dem Sammellauf (S2b).

| Job | Inhalt | Voraussetzung |
|---|---|---|
| **X1a** | `sdk/vosdatakey` generisch (`Load`, `Derive`, `Seal/Open(ad)`, `HMAC`, `Check`), nur Standardbibliothek; `beitraege` übergibt Infos, AD und `checkText` unverändert. AK: Testvektor (fester Schlüssel, Nonce, Klartext → Chiffrat aus dem alten Paket) öffnet sich mit dem neuen Paket; `key_check` gleich; Tests von `beitraege` grün | E1 |
| **S1a** | Modul-Gerüst `modules/spenden` (Manifest, Rechte, Rollen, `data_key`, `core.register.read`, `core.roles.read`, `core.notifications.send`, `provides.notifications`), `settings`, Bescheide mit Fristregel und Tabellentests (R3), Benachrichtigung „Bescheid läuft ab“, Pflicht-Endpunkte (noch leer), `vos-records.v2` | X1a, R3, R13 |
| **S1b** | Spender (Mitglied/extern, Anschrift verschlüsselt, `match_hmac`), Geldspenden mit Gegenleistungs- und Pflichtzahlungs-Frage, Storno, Inhalte von Erase/Export/Records, Fristlauf | S1a, R11 |
| **S1c** | Import Geldspenden aus CSV (Vorschau, Fehlerliste, Zuordnung, ohne KI), für den Altbestand (E14) | S1b |
| **S2a** | Einzelbestätigung Geld: Muster, Nummernkreis, Doppel verschlüsselt mit Fußzeile außerhalb des Hashs, Hash-Kette, Betrag in Worten, Anschrift von Hand, Restore-Sperre mit „nächste Nummer ab“, Häkchen Kern-Backup | S1b, R8, R14 |
| **K-A** | Kern: Anschrift für Module – Recht `core.register.address` (eigene Zustimmung bei Installation, Verzeichnis), Vertrag `vos-address.v1`: `POST /api/v1/module/addresses` mit bis zu 100 Pseudonymen → Anschrift oder `unavailable` (Feld aus, leer, gelöscht); kein Listen-Abruf; Prüfprotokoll zählt Abrufe je Modul ohne Inhalte | K4 (vorhanden), R15 |
| **S2b** | Sammelbestätigung mit Massenlauf (Anschrift über K-A, sonst Nachtragsliste), Erklärungssatz und Anlage, Widerruf/Ersatz (`active`), Zweitschrift, vereinfachter Nachweis (nur Überweisung/Lastschrift, gegenseitiger Ausschluss), Nummernliste | S2a, K-A, R9 |
| **S3** | Sachspende aus Privatvermögen (Wertermittlung, Besitz < 1 Jahr, Hinweise Zeit/Nutzung, Frage Betriebsvermögen mit Hinweis, E7), Bestätigung nach Sachmuster | S2a, R7 |
| **S4a** | Oberfläche `modules/spenden/web`: Spender, Zuwendungen, Import, Bescheide; Browserprüfung | S1c |
| **S4b** | Oberfläche Bestätigungen (Einzeln, Sammellauf, Widerruf, Restore-Bestätigung), Sachspenden, Auswertungen, Einrichtungs-Assistent | S4a, S2b, S3, V2 |
| **S5** | Mail über `core.mail.send` an Mitglieder: „Bestätigung liegt bereit“ (Text, kein Anhang) – nur mit Abholweg („Meine Spenden“); sonst entfällt der Job vorerst | S4b, K5 (vorhanden) |
| **X1b** | `sdk/vossepa` (IBAN-Prüfung, Transliteration, Betragsformat, Bankarbeitstage), ohne Verhaltensänderung (Golden-Files gleich) | X1a |
| **EA1a** | Modul-Gerüst `modules/ehrenamt` (Manifest, Rechte, Rollen, `data_key`, Benachrichtigungen, Pflicht-Endpunkte, `vos-records.v2`), `settings`, Personen (IBAN verschlüsselt, `IBAN_SHOWN`), Anspruchsgrundlagen mit `CLUB_RULES`, Satzungsermächtigung, `regular`, `waiver_allowed`; Erase/Export/Records | X1b, R5, R13 |
| **EA1b** | Abrechnungen mit Positionen, Kilometersatz, Erklärungen, Pauschalen-Konto (Konstanten ab 2025, Zufluss), `due_on`, Einreichen, Unveränderlichkeit, Selbstbedienung | EA1a, R1, R2, R4, R10 |
| **EA1c** | Stammdaten-Freigabe: Personen, `person_changes`, Anspruchsgrundlagen `PENDING`, IBAN-Sperre 3 Tage, Grenz-Erhöhung mit zweiter Person, Tabellentest „Erfasser = Anleger = Freigeber“ | EA1b |
| **EA1d** | Abrechnungs-Freigabe: `403 same_person`, Einzelfreigabe kumuliert je Monat, Ablehnung, Benachrichtigung an Rolle, Hinweis „keine zweite Person“, Kassenprüfungsliste | EA1c |
| **EA2** | Auszahlung: Überweisungsliste mit `holder_mismatch`, „bezahlt am“ von Hand mit `paid_on`, Verwerfen, Bargeld-Quittung, Restore-Sperre (E4) | EA1d |
| **EA3** | Verzicht mit Verzichtserklärung (Druck), Fristen 3 Monate/1 Jahr ab `due_on`, Werthaltigkeit, Verzichtsbeleg mit Prüfcode, **Kopplungsschlüssel erzeugen**, Verzichtsliste CSV | EA1d, R6 |
| **S6** | Aufwandsspende in `spenden`: **Kopplungsschlüssel eintragen**, Prüfcode nachrechnen, ohne Kopplung keine Annahme, Bestätigung nach Geldmuster mit Verzichtskennzeichen, Abgleichsliste | S2b, EA3, R6 |
| **EA4a** | Oberfläche `modules/ehrenamt/web`: meine Abrechnungen (Handy zuerst), Personen, Anspruchsgrundlagen; Browserprüfung | EA1b |
| **EA4b** | Oberfläche Stammdaten- und Abrechnungs-Freigabe, Auszahlung, Verzicht, Jahresübersicht; Einrichtungs-Assistent | EA4a, EA2, EA3, V2 |
| **EA4c** | Oberfläche für S6 in `modules/spenden/web` (Aufwandsspende, Kopplung) | EA4b, S6 |
| **EA5** | Später: `pain.001.001.09` mit Ausführungsdatum, Zuständen `CREATED → SUBMITTED → BOOKED`/`REJECTED`, Download-Regeln; XSD-Test (E4) | EA4b, R12 |
| **EA6** | Mail über `core.mail.send` an Mitglieder: „Abrechnung freigegeben/ausgezahlt“ | EA4b, K5 (vorhanden) |

Kern-Abhängigkeiten: V1 (Rückweg, Pseudonym, `subject_kind=member`) und V3a/V3b (Datenschlüssel, Restore-Markierung) sind mit `beitraege` geliefert; V2 (Einrichtungs-Assistent), `core.roles.read`, `core.notifications.send` und `core.mail.send` (K5) vorhanden. **Neu:** K-A „Anschrift für Module“ (vor S2b). **Optional, später:** K-B „Vereinsdaten für Module“ (Name, Anschrift, Steuernummer); K-C „Übergabe zwischen Modulen“ (`waiver.v1`, E11).

**Später:** pain.001 (EA5), Sachspenden aus Betriebsvermögen (E7), externe Übungsleiter als Gäste mit Selbstabrechnung (E9), elektronische Zuwendungsbestätigung (§ 50 Abs. 2 EStDV), „Meine Spenden“, Bestätigungen über Mitgliedsbeiträge (nur für Vereine, bei denen sie abziehbar sind), Belege als Datei, Online-Spendenformular, CAMT-Abgleich, DATEV-Export wie Imkerei 3e-iii, `sdk/vosprint` (dritter Nutzer), Ehrenamts-Stundenkonto ohne Geld, Abteilungsbudgets.

## 13. Entscheidungen

| # | Frage | Entscheidung | Status |
|---|---|---|---|
| E1 | Gemeinsamer Code mit `beitraege`? | Ja: Datenschlüssel (X1a, vor `spenden`) und SEPA-Grundlagen (X1b, vor `ehrenamt`) nach `sdk/`, generisch und mit Testvektor; pain.008 und pain.001 bleiben je Modul; `vosprint` erst beim dritten Nutzer. | entschieden vom Maintainer am 2026-11-24 |
| E2 | Vier-Augen bei Freigabe? | Vorgabe immer zwei Personen. Der Verein kann eine Betragsgrenze einstellen, unter der eine Person allein freigibt – kumuliert je Person und Monat, nicht für selbst angelegte Personen/IBANs, Erhöhung nur mit zweiter Person. Dazu Stammdaten-Freigabe. Selbstfreigabe der eigenen Abrechnung nie. | entschieden vom Maintainer am 2026-11-24 |
| E3 | Aufbewahrung der Doppel? | 10 Jahre ab Ende des Ausstellungsjahres (auch vereinfachte Nachweise); übrige Belege 8 Jahre. R13 bleibt Prüfpunkt; ergibt er 8 Jahre, wird die Frist gesenkt. | entschieden vom Maintainer am 2026-11-24 |
| E4 | Auszahlung im ersten Schritt? | Überweisungsliste und „bezahlt“ von Hand (EA2); pain.001 als eigener späterer Job (EA5). | entschieden vom Maintainer am 2026-11-24 |
| E5 | Anschrift von Mitgliedern für Bestätigungen? | Kern-Job K-A vor dem Sammellauf: eigenes Recht `core.register.address`, Lesen beim Ausstellen, Ablage nur im verschlüsselten Doppel. Eingabe von Hand bleibt Rückfall (Externe, K-A fehlt, Feld im Kern aus). | entschieden vom Maintainer am 2026-11-24 |
| E6 | Belege (Quittungen, Wertnachweise) als Datei? | Nein im ersten Schritt: Belegnummer, Papier beim Verein. | entschieden vom Maintainer am 2026-11-24 |
| E7 | Sachspenden aus Betriebsvermögen? | Im ersten Schritt nicht unterstützt: Frage bei Erfassung, bei „ja“ Hinweis „bitte Steuerberatung“, keine Bestätigung; später nachrüstbar. | entschieden vom Maintainer am 2026-11-24 |
| E8 | Zwei Module oder eines? | Zwei: getrennte Rechte, Fristen und Nutzer. | entschieden vom Maintainer am 2026-11-24 |
| E9 | Externe Übungsleiter als Gäste? | Erst später selbst abrechnen (`provides.guest_rights`); bis dahin erfasst die Kassenwartin. | entschieden vom Maintainer am 2026-11-24 |
| E10 | Reihenfolge? | Zuerst `spenden`, danach `ehrenamt`; die Aufwandsspende (S6) kommt mit `ehrenamt`. X1 nur so weit vorziehen, wie `spenden` es braucht (X1a). | entschieden vom Maintainer am 2026-11-24 |
| E11 | Aufwandsspende zwischen den Modulen? | Verzichtsbeleg mit Prüfcode über einen Kopplungsschlüssel, den ein Mensch einmal von `ehrenamt` nach `spenden` überträgt; `spenden` rechnet nach, ohne Kopplung keine Aufwandsspende. Kern-Vertrag `waiver.v1` später. | entschieden vom Maintainer am 2026-11-24 |
| E12 | E-Mail externer Spender? | Nein: `core.mail.send` erreicht nur Mitglieder, `egress: false`. Externe bekommen Briefe. | entschieden vom Maintainer am 2026-11-24 |
| E13 | Doppel verschlüsseln? | Ja, mit eigenem HKDF-Zweck; dafür Pflicht-Häkchen „Kern-Backup eingerichtet“ und Hinweis in `docs/backup.md`, weil ohne `core.key` die Doppel verloren sind. | entschieden vom Maintainer am 2026-11-24 |
| E14 | Import des Altbestands? | Job S1c (CSV, ohne KI) vor der Oberfläche, damit Sammelbestätigungen für 2026 im Januar 2027 möglich sind. | entschieden vom Maintainer am 2026-11-24 |

## 14. Offene Fragen an den Maintainer

Keine. Der Maintainer hat am 2026-11-24 alle Entscheidungen freigegeben: E13 (Doppel verschlüsseln, mit Pflicht-Häkchen „Kern-Backup eingerichtet“), E14 (CSV-Import S1c eingeplant), E5 (K-A vor S2b) sowie E1, E6, E7, E9, E11 und E12 wie empfohlen. Die Mensch-Prüfpunkte R1–R15 (Abschnitt 9) bleiben vor dem Merge der genannten Jobs bestehen.

## 15. Quellen (abgerufen 2026-11-24, nicht geprüft)

- Bundesregierung, Steueränderungsgesetz 2025 (Pauschalen 3.300 €/960 €): https://www.bundesregierung.de/breg-de/bundesregierung/bundeskanzleramt/steueraenderungsgesetz-bundesrat-2383684; KPMG: https://kpmg.com/de/de/themen/2025/12/staendg2025-zustimmung-br.html
- CMS, Vereinfachungen im Gemeinnützigkeitsrecht 2026 (Pauschalen, § 31a BGB 3.300 €, Freigrenzen): https://cms.law/de/deu/legal-updates/vereinfachungen-im-gemeinnuetzigkeitsrecht-zum-jahr-2026
- Finanzverwaltung NRW, Vereine und das Ehrenamt: https://www.finanzverwaltung.nrw.de/service/vereine-und-das-ehrenamt_info
- § 50 EStDV (amtliches Muster, elektronische Übermittlung, 300 €, Doppel, Sachspenden-Aufzeichnung): https://www.gesetze-im-internet.de/estdv_1955/__50.html
- § 63 Abs. 5 AO (Fristen der Bescheide): https://www.gesetze-im-internet.de/ao_1977/__63.html
- BMF-Schreiben 07.11.2013, Muster für Zuwendungsbestätigungen: https://www.finanzamt.bayern.de/Informationen/Formulare/Weitere_Themen_A_bis_Z/Spenden/BMF-Schreiben_7-11-13.pdf; weiter maßgeblich: https://www.haufe.de/id/rechtsquelle/spendenabzug-verwendung-der-verbindlichen-muster-fuer-zuwendungsbestaetigungen-HI2718203.html
- BMF-Schreiben 06.02.2017, Zuwendungsbestätigungen als schreibgeschützte Datei: https://www.haufe.de/id/rechtsquelle/gesetz-zur-modernisierung-des-besteuerungsverfahrens-erteilung-von-zuwendungsbestaetigungen-nach-amtlich-vorgeschriebenem-muster-in-form-von-schreibgeschuetzten-dateien-HI10326030.html
- BMF-Schreiben 25.11.2014, Aufwandsspende/Rückspende (Tz. 2 Satzungsermächtigung): https://www.lfst.bayern.de/fileadmin/RESSOURCEN/INFORMATIONEN/Steuerinfos/Weitere_Themen/Spenden/2014-11-25-Steuerliche-Anerkennung-Aufwandsspende-Rueckspende.pdf
- BMF-Schreiben 24.08.2016 (3 Monate / 1 Jahr, „gewöhnlich monatlich“): https://www.lfst.bayern.de/fileadmin/RESSOURCEN/INFORMATIONEN/Steuerinfos/Weitere_Themen/Spenden/2016-08-24-Aufwandsspende-Rueckspende.pdf
- Haftung § 10b Abs. 4 EStG (30 %): https://www.haufe.de/id/beitrag/spendensponsoring-9-haftung-HI1098549.html
- Kilometersatz 0,30 €, Abgrenzung zur Entfernungspauschale 2026: https://www.lexware.de/wissen/mitarbeiter-gehalt/wissenswertes-zur-kilometerpauschale/ und https://www.vibss.de/vereinsmanagement/bezahlte-mitarbeit/ehrenamtliche/freiwillige-mitarbeit/aufwendungsersatz
- Zuwendungsempfängerregister (seit 2024): https://www.deloitte-tax-news.de/steuern/verfahrensrecht/zuwendungsempfaengerregister-zer-zuwendungsbestaetigungen-fuer-spenden-an-im-zer-eingetragene-auslaendische-koerperschaft.html
- Wirtschafts-Identifikationsnummer: https://kreissportbund.net/wp-content/uploads/2024/10/2024-Wirtschafts-Identifikationsnummer_neuNOV.pdf

Nicht durch Quellen belegt und ausdrücklich zu prüfen: Sammelbestätigung nur für Geld und die Voraussetzungen maschineller Bestätigungen (R8, aus Fachwissen bzw. R 10b.1 EStR ohne abgerufene Quelle), Aufbewahrungsfrist des Doppels (R13), Sponsoring-Erlass (R11), § 31a BGB im Wortlaut (R5), Fälligkeit und Vergütungsverzicht (R6).

## 16. Review 2026-11-24: eingearbeitet

Grundlage: unabhängiges Gegenlesen vom 2026-11-24 (4 hoch, 17 mittel, 15 niedrig).

- **Hoch:** F1 Satzungsermächtigung (`CLUB_RULES`, `statute_authorization_ref`, `club_founded_before_2015`, `waiver_allowed` berechnet, R6 neu; Hinweis auf FG Berlin-Brandenburg gestrichen). D1 Anschriften: nach Vorgabe des Orchestrators K-A vor S2b, Lesen beim Ausstellen, nur im Doppel, Hand als Rückfall (E5); die Review-Alternative „Anschrift der Mitglieder im Modul speichern“ ist damit nicht nötig. S1 Vier-Augen-Umgehung: Stammdaten-Freigabe, Anzeige von Kontoinhaber/IBAN-Änderung und `holder_mismatch`, Grenze kumuliert je Person und Monat und nicht für eigene Anlagen, Erhöhung mit zweiter Person, Tabellentest (a–e vollständig). S2 Restore in `spenden`: Sperre, „nächste Nummer ab“, gewollte Lücke in der Nummernliste.
- **Mittel:** A1 Testvektor und generische API als AK in X1a. A2 Benachrichtigungen an Rollen aus `settings`, `provides.notifications`, „wie in `beitraege`“ gestrichen, als Hinweis gekennzeichnet. A3 E-Mail externer Spender gestrichen (E12). F2 `regular`, `due_on` aus Einreichung/Zeitraum. F3 Fristregel nach § 63 Abs. 5 AO mit Vorrang des Freistellungsbescheids, Tabellentests, R3 belegt. F4 vereinfachter Nachweis nur Überweisung/Lastschrift, gegenseitiger Ausschluss, Pflichtangaben der Sammelbestätigung. F5 `paid_on`/`waived_on`, Zählung nach Zufluss, Vergütungsverzicht vorsichtig mitgezählt (R6). F6 Pflichtzahlungs-Frage für Mitglieder (R11). D2 Doppel und Empfängerkopie verschlüsselt (Aufwand gering, gleiches Paket), Zielkonflikt dokumentiert, Häkchen Kern-Backup (E13). S3 Restore-Sperre schon in EA2. S4 Kopplungsschlüssel mit nachrechenbarem Prüfcode; S6 ohne Kopplung gesperrt. S5 `receipt_items.active`, `donations.receipt_id` gestrichen, `409 donation_receipted`. S6 Hash-Kette und Nummernliste. J1 S1 → S1a/S1b. J2 S2 → S2a/S2b. J3 CSV-Import als S1c (E14, Maintainer entscheidet).
- **Niedrig, übernommen:** A4 `vos-records.v2`; A5 `vosprint` erst beim dritten Nutzer festgehalten; F7 Vorgabe Unterschrift von Hand, Voraussetzungen in R8; F8 zwei Muster; F9 Zeit/Nutzung und Besitz < 1 Jahr; F10 Konstanten ab 2025, `409 allowance_year_unknown`; D3 `match_hmac`; D4 Notizen gestrichen, Frist Erfassung + 1 Jahr; D5 R13 als Abwägung gekennzeichnet; S7 Fußzeile außerhalb des Hashs; S8 Hinweis „keine zweite Person“; J4 EA1c geteilt in EA1c (Stammdaten) und EA1d (Abrechnung), dazu EA4c für die S6-Oberfläche; J5 Kopplung als AK in EA3 und S6.
- **Nicht oder anders übernommen:** keine Befunde verworfen. Abweichung bei S1 (a): Ändert die Person ihre **eigene** IBAN, braucht das keine Bestätigung durch eine zweite Person – sonst könnte kein Übungsleiter ohne Vorstand sein Konto ändern. Stattdessen gilt die 3-Tage-Sperre ohne Ausnahme für denselben `sub`; die Freigabe zeigt die Änderung. Bei S4 wurde HMAC mit übertragenem Schlüssel statt Ed25519 gewählt (einfacher, beide Seiten speichern ihn verschlüsselt).
