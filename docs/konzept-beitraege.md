# Konzept: Beiträge und SEPA-Lastschrift (Modul `beitraege`)

Stand 2026-11-19, überarbeitet nach drei Runden Security- und Code-Review (Abschnitt 12); Entscheidungen E1–E13 freigegeben vom Maintainer am 2026-11-19 (Abschnitt 11). Grundlage: Maintainer-Entscheidungen 2026-11-13 (Beiträge als eigenes Modul im Katalog; Rollenvorschläge und Einrichtungs-Assistent der Module), Backlog „Modul Beiträge und Abrechnung“ und „Kern K6“, [Konzept Vereinsstruktur](konzept-vereinsstruktur.md) (Abschnitt 1: der Kern speichert an einer Beitragsart nur Kennung und Namen, keinen Betrag; Abschnitt 5: Kern-API für Module), [Architektur](architektur.md), Stil wie [Konzept Imkerei Etappe 3](konzept-imkerei-etappe3.md). Fachliches Vorbild: OpenJVerein (Beitragsgruppen, Zahler, Mandate, Abrechnungslauf), Architektur Abschnitt 11.

## 1. Ziel

Die Kassenwartin eines Vereins mit 50 bis 5 000 Mitgliedern erzeugt einmal im Jahr (Halbjahr, Quartal) die **Sollliste** aus den Beitragsarten der Mitglieder, verwaltet die **SEPA-Lastschriftmandate**, lädt eine **Lastschriftdatei (pain.008)** ins Online-Banking hoch, erfasst **Rücklastschriften** und Überweisungen und sieht jederzeit, wer was schuldet – je Mitglied und je Abteilung. Heute geschieht das in Excel und mit Bank-Software; IBANs liegen in Tabellen auf privaten Rechnern.

**Keine Buchhaltung:** kein Kontenrahmen, keine Bilanz, keine Kasse, keine Steuererklärung. Das Modul ist ein Nebenbuch „Mitgliedsbeiträge“; die Buchhaltung des Vereins bekommt Summen als CSV und optional als DATEV-Buchungsstapel. Die Bankverbindung (FinTS/EBICS) baut das Modul nie selbst: die Datei lädt ein Mensch mit der TAN der Bank hoch.

## 2. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Beitragsart** | im Kern je Abteilung (Kennung, Name), z. B. „Fußball / Erwachsene“. Das Modul liest sie, ändert sie nie. |
| **Beitragssatz** (`fee_rates`) | Betrag und Rhythmus (Jahr, Halbjahr, Quartal, Monat) einer Beitragsart ab einem Stichtag, mit Fälligkeit im Zeitraum. Historisiert: ein neuer Satz gilt ab `valid_from`. |
| **Ermäßigung** | benannte Minderung (Prozent oder fester Betrag), je Mitglied mit Zeitraum und optional „Nachweis geprüft am“. Der Nachweis selbst wird nicht gespeichert. |
| **Zahler** | wer für ein Mitglied zahlt: das Mitglied selbst oder ein anderes Mitglied (Eltern, Familie), mit Mandat oder als Überweiser. Maßgeblich ist der Zahler zum Zeitpunkt des Einzugs. |
| **Familienbeitrag** | Beitragsart „Familie“ beim Hauptmitglied, Angehörige in „Familie – mitversichert“ mit Satz 0 €; ihr Zahler ist das Hauptmitglied (E3). |
| **Sollposten** (`charges`) | was ein Mitglied für eine Beitragsart in einem Zeitraum schuldet. Unveränderlich; Korrektur über Storno und Neuposten mit nächster `revision`. |
| **Sollstellung** | Lauf, der für einen Zeitraum alle fehlenden Sollposten anlegt (idempotent). |
| **Mandat** | SEPA-Lastschriftmandat (CORE, wiederkehrend): Kontoinhaber, IBAN, ggf. BIC, Mandatsreferenz, Unterschriftsdatum. |
| **Gläubiger-ID** | Gläubiger-Identifikationsnummer des Vereins (Bundesbank), z. B. `DE98ZZZ09999999999`. |
| **Einzugslauf** (`collections`) | Auswahl fälliger offener Posten mit Mandat → eine pain.008-Datei mit Ausführungsdatum. Je **Mandat** eine Transaktion (`collection_items`) über alle Sollposten aller Zahler dieses Mandats. |
| **Vorabankündigung** | Pre-Notification an den Zahler: Betrag, Fälligkeit, Mandatsreferenz, Gläubiger-ID; im Modul als Liste mit Datum gespeichert. |
| **Zahlung** (`payments`) | Eingang zu einem Sollposten (Lastschrift, Überweisung, bar) oder Rückbuchung/Erstattung (negativ). |
| **Offen / Guthaben** | je Schlüssel `(member, fee_type_id, period)`: Σ aller Posten (Revisionen und Stornos) − Σ aller Zahlungen auf diese Posten; > 0 offen, < 0 Guthaben (Überzahlung). |

## 3. Abgrenzung Kern ↔ Modul

| Daten | Wo | Warum |
|---|---|---|
| Abteilungen, Beitragsarten, Zugehörigkeiten, Namen | Kern | Vereinsstruktur, Rechte ([Konzept Vereinsstruktur](konzept-vereinsstruktur.md) Abschnitt 1) |
| Anschrift, E-Mail, Mitgliedsnummer | Kern (K4, parallel) | Stammdaten mit eigenem Zweck; das Modul liest nur, was es braucht (E9) |
| Beträge, Ermäßigungen, Zahler, Mandate, IBAN, Sollposten, Zahlungen, Einzugsläufe | Modul | eigener Zweck, eigene Fristen (§ 147 AO), nur aktiv, wenn der Verein das Modul installiert |
| Modul-Datenschlüssel, Restore-Markierung | Kern leitet ab, Supervisor legt ab → `/run/secrets/` des Moduls | nicht im Modul-Volume, nicht im Modul-Backup; der Supervisor liest `core.key` nie (V3a) |

Das Modul kennt Mitglieder nur als **Mitglieds-Pseudonym** (`member`, HMAC je Modul, Vereinsstruktur Abschnitt 5) und liest über den Rückweg: `GET /api/v1/module/departments` (`core.departments.read`), `…/memberships` (`core.memberships.read`), `…/register` (`core.register.read`, Name, Eintritt, Austritt). Namen speichert es nicht, außer dem **Kontoinhaber** im Mandat (oft ein Elternteil, kein Mitglied).

## 4. Datenmodell (SQLite, Moduldatenbank)

Alle Tabellen `STRICT`, UUIDv4 als `TEXT`, Datum ISO, Beträge **Cent als INTEGER** (Summen `int64` mit Überlaufprüfung), Währung nur EUR. Kern-Kennungen (`member`, `fee_type_id`, `department_id`) ohne Fremdschlüssel, beim Schreiben gegen den Rückweg geprüft.

```
settings          id=1, creditor_name, creditor_id, creditor_iban_enc, creditor_bic?, creditor_changed_at?/_by_sub?,
                  mandate_prefix, lead_days (2), prenotice_days (14), proration (FULL|MONTHS|NEXT), purpose_template,
                  key_check (HMAC des Datenschlüssels über festen Text), restore_ack (Backup-Zeit zuletzt bestätigt)
fee_rates         id, fee_type_id, valid_from, amount_cents (0–10⁷), period_kind (YEAR|HALF|QUARTER|MONTH),
                  due_offset_days, UNIQUE(fee_type_id, valid_from)
reductions        id, name (1–64), kind (PERCENT|FIXED), value, needs_proof
member_reductions id, member, reduction_id, valid_from, valid_to?, proof_checked_on?
payers            member PK, payer_member?, mandate_id → mandates SET NULL (Spalte ab B2a per Migration), method (DEBIT|TRANSFER),
                  updated_by_sub
mandates          id, reference UNIQUE (≤ 35, ohne Namen), holder_name, holder_member? (Pseudonym des Kontoinhabers,
                  NULL = Kontoinhaber ist kein Mitglied; Pflichtangabe bei Erfassung), holder_address JSON? (nur Zahler außerhalb EWR),
                  iban_enc, iban_hmac, iban_last4, bic?, signed_on, status (ACTIVE|REVOKED|EXPIRED|INVALID),
                  last_collected_on?, ended_on?, amend JSON? (ohne IBAN: kind REF|SMNDA|CREDITOR, old_reference?,
                  old_creditor_id?), old_iban_enc?, created_by_sub, updated_by_sub, updated_at, retain_until?
charges           id, member, fee_type_id, department_id (Kopie), period (2027, 2027-H1, 2027-Q2, 2027-03), revision,
                  due_on, base_cents, reduction JSON? (Kopie), amount_cents, cancels_charge_id?, created_by_sub,
                  created_at, retain_until; UNIQUE(member, fee_type_id, period, revision) WHERE cancels_charge_id IS NULL;
                  UNIQUE(cancels_charge_id) WHERE cancels_charge_id IS NOT NULL
payments          id, charge_id, amount_cents (±), paid_on, method (DEBIT|TRANSFER|CASH|RETURN|REFUND|OFFSET|OTHER),
                  collection_item_id?, return_reason?, note? (≤ 200), created_by_sub, retain_until
prenotices        id, mandate_id, created_at, created_by_sub, amount_cents, due_on, source (FORM|LIST|MAIL)
collections       id, msg_id, collection_date, count, total_cents, creditor_iban_last4, file_sha256,
                  state (CREATED|SUBMITTED|BOOKED|DISCARDED|REJECTED), created_by_sub, created_at, state_by_sub
collection_items  id, collection_id, mandate_id, mandate_reference, end_to_end_id, amount_cents, holder_name (Kopie),
                  iban_last4, retain_until; UNIQUE(collection_id, mandate_id)
collection_item_charges  item_id, charge_id, amount_cents, PK(item_id, charge_id)
audit             id, at, sub, action (IBAN_SHOWN|FILE_DOWNLOADED|CREDITOR_CHANGED|MANDATE_CHANGED|STATE_CHANGED|
                  RETURN_BOOKED|RESTORE_ACK|…), object_id, detail (z. B. `CREATED→SUBMITTED`, Grundcode; ohne IBAN, Namen)
```

- **Unveränderlich:** Sollposten, Zahlungen, Einzugsposten und ihre Zuordnung (Trigger gegen `UPDATE`, `DELETE` nur nach `retain_until` im Fristlauf, Muster Imkerei 3e-i).
- **Storno und Korrektur:** Storno ist ein Posten mit `cancels_charge_id`, negativem Betrag und derselben `revision`. „Korrigieren“ legt in einer Transaktion Storno und Neuposten mit `revision + 1` an. Die Sollstellung legt nur an, wenn für `(member, fee_type_id, period)` **noch gar kein** Posten existiert; ein bewusst stornierter Posten bleibt storniert. Jeder Posten ist höchstens einmal storniert (`UNIQUE`). Storno und Korrektur sind gesperrt (`409 charge_in_collection`), solange der Posten in einem Lauf `CREATED` oder `SUBMITTED` steht: erst verwerfen bzw. buchen.
- **Offen** wird je Schlüssel `(member, fee_type_id, period)` berechnet (Abschnitt 2); Zahlungen auf älteren Revisionen zählen mit. Eingezogen und angezeigt wird der Schlüssel; in `collection_item_charges` steht der Posten der höchsten nicht stornierten Revision mit dem offenen Betrag des Schlüssels. Storno nach Zahlung ergibt **Guthaben** am Schlüssel. Es wird nie automatisch verrechnet: die Kassenwartin wählt „auf Posten … verrechnen“ (Zahlungspaar `OFFSET` −x/+x) oder „erstattet“ (`REFUND`, negativ). Überzahlung bei Überweisung ebenso.
- **IBAN verschlüsselt** (E1): AES-256-GCM mit Modul-Datenschlüssel, Zusatzdaten = Mandats-ID (bei `old_iban_enc` Mandats-ID ‖ „amended“); `iban_hmac` (eigener abgeleiteter Schlüssel) für „IBAN schon vorhanden“; `iban_last4` für Anzeige und Belege. Keine Lastschriftdatei in der Datenbank (E12).

## 5. Abläufe

1. **Einrichtung** (Assistent über `provides.setup`, „Später“/„Jetzt nicht“): Name des Vereins als Gläubiger, Gläubiger-ID (Prüfziffer), Vereinskonto, Mandatsreferenz-Präfix, Vorlauf, Frist der Vorabankündigung (Verkürzung nur, wenn Satzung/Beitragsordnung oder Mandat sie vorsieht, R2), anteilige Beiträge (E4), dann je Beitragsart ein Satz. Ohne Gläubiger-ID: Sollliste und Überweiser ja, Lastschrift nein. **Änderung von Gläubiger-ID oder -konto** später nur mit frischer Bestätigung; sie schreibt `CREDITOR_CHANGED` (ohne IBAN) und benachrichtigt die Vorstandsrollen über `core.notifications.send`.
   *Gläubigername aus dem Kern:* Ist noch kein Gläubiger gespeichert und das Namensfeld leer, füllt der Assistent es mit dem Namen aus der Vereinsverwaltung des Kerns (`GET /api/v1/module/club`, höchstens 2 s, sonst bleibt das Feld leer), aber nur, wenn die Lastschriftdatei ihn unverändert übernimmt (`sepa.Fits`: kein Zeichen wird `.`, nichts wird gekürzt), und sagt am Feld, woher er kommt. Gespeichert wird erst mit „Weiter“; Getipptes überschreibt der Vorschlag nie. Weicht ein gespeicherter Gläubigername vom Kern ab, nennt ein Hinweis den Kern-Namen; passt er, öffnet „Übernehmen“ das Formular damit, sonst sagt der Hinweis, warum er nicht angeboten wird. Den Kern-Namen speichert das Modul nicht und schreibt ihn nicht ins Log.
2. **Sollstellung** „Beiträge 2027 erzeugen“: Zeitraum → Vorschau (Anzahl, Summe je Abteilung; Hinweise: Beitragsart ohne Satz, Mitglied ohne Zahler, „Zahler fehlt“ nach Löschung, Ermäßigung mit abgelaufenem Nachweis) → Anlegen. Grundlage: am Zeitraum wirksame Zugehörigkeiten (Eintritt nach `proration`, Austritt im Zeitraum: angefangener Zeitraum voll, E4). Erneuter Lauf legt nur Fehlendes an; ein Satzwechsel ändert bestehende Posten nicht.
3. **Mandat:**
   - *Erfassen:* Kontoinhaber, IBAN (ISO 13616, Länge je Land, nur SEPA-Länder), BIC nur außerhalb EWR, Unterschriftsdatum, Zahler zuordnen (mehrere Mitglieder je Mandat), Pflichtfrage „Welches Mitglied ist Kontoinhaber?“ mit Auswahl aus den Mitgliedern oder „kein Mitglied“ (`holder_member`). Referenz vergibt das Modul (`<Präfix>-<laufende Nummer>`). **Mandatsformular drucken** (`html/template`) mit Gläubiger-ID, Referenz und Fälligkeitsplan (E5); das legt `prenotices` mit `source=FORM` an. Bis R2 geprüft ist, druckt das Formular den Plan als „Entwurf“.
   - *Ändern:* Kontoinhaber-Name ohne Meldung an die Bank; neue IBAN → `amend.kind=SMNDA` (R4 prüft, ob Banken das auch innerhalb derselben Bank annehmen; sonst alte IBAN in `old_iban_enc`); neue Referenz → `REF` mit `old_reference`; neue Gläubiger-ID → `CREDITOR` an allen aktiven Mandaten. Die nächste Datei meldet `AmdmntInd=true` mit `AmdmntInfDtls`. `amend` und `old_iban_enc` bleiben unverändert, bis der Lauf mit dieser Meldung `BOOKED` ist (so bleibt die Neuerzeugung beim Download gleich); bei `DISCARDED`/`REJECTED` meldet der nächste Lauf erneut.
   - *Widerruf* durch den Zahler: `REVOKED`, `ended_on`. *Verfall:* der tägliche Fristlauf setzt `EXPIRED`, wenn 36 Monate kein Einzug war (ab `signed_on`, falls nie eingezogen, R1). *Ungültig* über Rücklastschrift (Ablauf 6). Jeder Wechsel setzt `ended_on`, damit `retain_until` = letzter Einzug + 14 Monate (bzw. `ended_on` ohne Einzug).
   - Fällt die letzte Zahler-Zuordnung eines aktiven Mandats weg (Zahlerwechsel, Löschung), gilt es als beendet (`ended_on`).
4. **Einzugslauf:** fällige offene Posten mit aktivem Mandat des **aktuellen** Zahlers → Ausführungsdatum (frühestens heute + `lead_days` TARGET2-Bankarbeitstage) → Vorschau: Anzahl (`NbOfTxs`), Summe (`CtrlSum`), Gläubigerkonto ••••1234, übersprungene Posten mit Grund, Hinweis „Gläubigerkonto/-ID geändert am … von …“ seit dem letzten Lauf, Warnung je Mandat ohne passende Vorabankündigung (Ablauf 5) → Anlegen. Posten sind „im Einzug“; je **Mandat** eine Transaktion über alle Posten aller Zahler dieses Mandats (zwei Kinder mit einem Elternmandat → eine Lastschrift), Aufteilung in `collection_item_charges`. `CreDtTm` = `collections.created_at`.
   - **Im Einzug** ist ein Posten, wenn er in einem Lauf `CREATED` oder `SUBMITTED` steht oder in einem `BOOKED`-Lauf ohne `RETURN` zu diesem Einzugsposten. Ein Posten ist höchstens in einem solchen Lauf; ein zurückgebuchter Posten kann so in einen neuen Lauf (Wiedereinzug, Ablauf 6). Test: Lauf 1 `BOOKED` → `RETURN` AM04 → Lauf 2 nimmt den Posten nur mit Häkchen auf; ohne `RETURN` nie.
   - **Bankarbeitstage:** TARGET2-Schließtage sind regelbasiert (Wochenende, 1.1., Karfreitag, Ostermontag, 1.5., 25./26.12.) und werden im Code berechnet (Osterformel, keine Abhängigkeit); ändert die EZB den Kalender, kommt das per Update. Tabellentest 2026–2030 inkl. Ostern und Jahreswechsel. Verwendungszweck aus Vorlage ohne Namen: mit K4 „Mitgliedsbeitrag 2027 Nr. 123“, ohne K4 Rückfall auf die Mandatsreferenz („Mitgliedsbeitrag 2027 VFL-0042“).
   - **Datei herunterladen** (E12): nur mit `beitraege.einziehen`, per `POST` mit frischer Bestätigung, schreibt `FILE_DOWNLOADED`. Das Modul erzeugt die Datei jedes Mal neu aus dem Lauf und prüft sie gegen `file_sha256`; weicht sie ab (Mandat inzwischen geändert), verweigert es den Download mit „Lauf verwerfen und neu anlegen“. Lauf-Detail zeigt `NbOfTxs`, `CtrlSum`, Gläubigerkonto und die ersten 12 Zeichen von `file_sha256` mit dem Hinweis, sie mit der Upload-Bestätigung der Bank zu vergleichen.
   - **Zustände:** `CREATED` → „bei der Bank eingereicht“ (`SUBMITTED`, danach kein Download mehr) → „gebucht“ (`BOOKED`, legt je `collection_item_charges` eine Zahlung `DEBIT` an). „Verworfen“ (`DISCARDED`, Posten wieder offen) nur aus `CREATED`. Nach `SUBMITTED` gibt es nur „von der Bank abgelehnt“ (`REJECTED`) mit frischer Bestätigung und Pflicht-Häkchen „Kontoauszug geprüft: nichts abgebucht“; `REJECTED` legt keine Zahlung an, die Posten sind sofort wieder offen, `RETURN` gibt es dort nicht. Jeder Zustandswechsel schreibt `audit` `STATE_CHANGED` (wer, wann, alt → neu).
5. **Vorabankündigung:** Liste je Mandat (Betrag = Summe aller Posten des Mandats, Datum, Referenz, Gläubiger-ID) als Druck/CSV für Serienbrief; jede Zeile wird in `prenotices` (`LIST`) gespeichert („Liste erzeugt am“). Per E-Mail erst mit K4/K5 (B7, `MAIL`). Der Einzugslauf prüft je Mandat: gibt es eine Ankündigung mit **gleichem Betrag und Termin**, erzeugt mindestens `prenotice_days` vor dem Ausführungsdatum und **nach** der letzten IBAN-Änderung? Sonst Warnung mit „neue Vorabankündigung nötig“ (Satz-, Ermäßigungs- oder IBAN-Änderung macht den Fälligkeitsplan unwirksam, R2).
6. **Rücklastschrift und Erstattung:** am Einzugsposten „zurückgebucht“ mit Grundcode (AC04, AC06, AM04, MD01, MD06, MS02, SL01, Sonstiges); je Zeile aus `collection_item_charges` entsteht eine negative Zahlung `RETURN` in Höhe der zugehörigen `DEBIT`-Zahlung, schreibt `RETURN_BOOKED`. Nur für Einzugsposten eines `BOOKED`-Laufs (vorher erst buchen), höchstens einmal je Einzugsposten und immer über die ganze Transaktion – Teilrückbuchungen gibt es bei der SEPA-Lastschrift nicht. Möglich bis 13 Monate nach Ausführungsdatum: MD06 (Erstattung binnen 8 Wochen, autorisiert) lässt das Mandat aktiv; MD01 (nicht autorisiert, bis 13 Monate) und AC04 setzen es auf `INVALID`. Bankgebühr optional als eigener Sollposten (R8). **Wiedereinzug** nie automatisch: der nächste Lauf nimmt zurückgebuchte Posten nur auf, wenn die Kassenwartin sie in der Vorschau bewusst anhakt (nur bei AM04, MS02, SL01 und gültigem Mandat).
7. **Zahlungseingang:** Überweisung oder bar am Posten erfassen (`paid_on`); Liste „offene Posten“ mit Filtern (Abteilung, Zeitraum, Zahlart), Guthaben, Druck/CSV. Abgleich aus CAMT.053/CSV ist Job B8.
8. **Erinnerung/Mahnung:** Liste der Säumigen mit Stufe; Versand per E-Mail erst mit K5 (B7). Ausschluss nach Satzung entscheidet der Vorstand im Kern.
9. **Abrechnung je Abteilung:** Soll, Ist, offen je Abteilung, Beitragsart und Zeitraum; CSV; DATEV optional (E8). **Kassenprüfung:** Auswertung „Mandate seit dem letzten Lauf angelegt oder geändert“ mit `created_by_sub`/`updated_by_sub` und Gläubiger-Änderungen aus `audit`.
10. **Kontoinhaber ohne Mitgliedschaft:** im Mandat-Detail „Kontoinhaber: Auskunft“ (Druck mit Name, IBAN, Referenz, Einzügen) und „Sperren“ (`REVOKED`, löscht nach Frist) – Weg für Art. 15/17 über die Kassenwartin (R7).

Alle Texte über i18n (de, en), Material-3-Tokens aus `web/ui`, Oberfläche unter `modules/beitraege/web`, Desktop zuerst, Listen am Handy lesbar.

## 6. Rechte

| Recht | Darf | Rollenvorschlag |
|---|---|---|
| `beitraege.lesen` | Sollliste, offene Posten, Auswertungen inkl. Kassenprüfung; Mandate nur mit `…last4` | Kassenwart, Vorstand |
| `beitraege.verwalten` | Sätze, Ermäßigungen, Zahler, Sollstellung, Storno, Zahlungen, Verrechnung | Kassenwart |
| `beitraege.einziehen` | Mandate anlegen/ändern, volle IBAN sehen, Einzugsläufe, Datei-Download, Rücklastschriften | Kassenwart |
| `beitraege.einrichten` | Einrichtung, Gläubiger-Daten (mit frischer Bestätigung und Benachrichtigung) | Kassenwart |

Alle Routen auch `GET` über das jeweilige Recht; nie in `provides.guest_rights`. Abteilungsleitungen lesen später nur ihre Abteilung (VS Teil 4b). Mitglieder sehen ihre eigenen Posten erst mit „Meine Beiträge“ (Später). Rollen-Tabellentest je Route.

## 7. Rechtsrahmen (fachlich, nicht geprüft) – Mensch-Prüfpunkte R1…R10

| # | Thema | Fachliche Annahme im Konzept | Mensch prüft |
|---|---|---|---|
| R1 | SEPA-Regelwerk CORE (EPC) | Vorlauf D-1 Bankarbeitstag (Vorgabe 2), immer `RCUR` (E7), Mandat verfällt nach 36 Monaten ohne Einzug, Referenz ≤ 35 Zeichen eindeutig je Gläubiger-ID; Erstattung 8 Wochen (autorisiert) bzw. 13 Monate (nicht autorisiert) | aktuelle Rulebook-Version, Bank-Annahme von RCUR beim Erst-Einzug |
| R2 | Vorabankündigung | 14 Kalendertage, verkürzbar durch Vereinbarung; Fälligkeitsplan reicht nur bei gleichbleibenden Beträgen und unveränderter IBAN | Frist, Form, Wirksamkeit des Fälligkeitsplans |
| R3 | Mandatsform | schriftlich mit Unterschrift; Pflichtangaben; Mandat eines Dritten (Eltern) für ein Mitglied | Mustertext, Online-Mandat (Später) |
| R4 | Dateiformat | `pain.008.001.08` nach DFÜ-Abkommen Anlage 3 (3.9/3.10, GBIC_5); `.02` bei vielen Banken ab November 2026 abgeschaltet; Adresse nur außerhalb EWR; Umlaute transliteriert; `SMNDA` bei IBAN-Wechsel; deterministische `MsgId` hilft der Doppeleinreichungsprüfung nur bei gleichem Lauf bzw. Ausführungsdatum, Schutz ist die Restore-Sperre (Abschnitt 9) | aktuelle Anlage 3, SMNDA innerhalb einer Bank, Upload bei 3 Banken |
| R5 | Gläubiger-ID | bei der Bundesbank beantragt; Prüfziffer ISO 7064 ohne Geschäftsbereichskennung | Hinweistext |
| R6 | Aufbewahrung | Sollposten, Zahlungen, Einzugsposten 8 Jahre (§ 147 AO, BEG IV), Mandate bis 14 Monate nach letztem Einzug bzw. Ende; § 63 Abs. 3 AO; Daten bleiben nach Entfernen des Moduls bis Fristende | Fristen, ob Mandate selbst 8 Jahre Beleg sind |
| R7 | DSGVO für Bankdaten | Rechtsgrundlage Art. 6 Abs. 1 lit. b (Mitglied) bzw. f (Dritter); Verschlüsselung als TOM (Art. 32); Auskunft an Kontoinhaber ohne Konto über die Kassenwartin (Ablauf 10) | Rechtsgrundlage Dritter, Art. 14, Frist Protokoll |
| R8 | Rücklastschriftgebühren | nur tatsächliche Bankgebühr, keine Pauschale ohne Satzungsgrundlage | Text, Grundlage |
| R9 | Mahnung | Erinnerung ohne Verzugszinsen; Verzug und Ausschluss nach Satzung | Mustertexte (B7) |
| R10 | Umsatzsteuer, Zuwendungen | echte Mitgliedsbeiträge nicht steuerbar; Beiträge an Sportvereine nicht als Spende abziehbar (§ 10b Abs. 1 S. 8 EStG); DATEV-Konten „bitte prüfen“ | vor B6 bzw. Zuwendungsbestätigung (Später) |

Mensch-Prüfpunkte vor dem Merge von B1b (R6, wegen `retain_until`), B2a (R5, R7), B2b (R1 Verfall nach 36 Monaten, R2 Fälligkeitsplan im Mandatsformular, R3, R4 SMNDA), B3a (R1, R4 Datei), B3b (R2, R8), B6 (R10), B7 (R9).

## 8. DSGVO

| Datenart | Zweck, Rechtsgrundlage | Frist |
|---|---|---|
| Sätze, Ermäßigungen (ohne Personen) | Beitragsberechnung | durch die Kassenwartin |
| Ermäßigung je Mitglied, Zahler | Beitragsberechnung; lit. b | mit dem Mitglied (`subject_kind=member`) |
| Mandat (Kontoinhaber, IBAN, BIC, Datum), alte IBAN bei Änderung | Einzug; lit. b, f (R7) | Mandat 14 Monate nach letztem Einzug bzw. `ended_on` (R6); alte IBAN bis der erste Lauf mit `AmdmntInd` `BOOKED` ist |
| Vorabankündigungen (`prenotices`) | Nachweis der Ankündigung; lit. b, c | wie Mandat |
| Sollposten, Zahlungen | Buchungsbeleg; lit. c | Ende des Kalenderjahres + 8 Jahre (R6), auch nach Austritt |
| Einzugsposten (Kontoinhaber-Kopie, `iban_last4`), Lauf mit `file_sha256` | Buchungsbeleg, Abgleich mit Kontoauszug; lit. c | wie Sollposten; die Datei selbst wird nicht gespeichert |
| Protokoll `audit` (volle IBAN angezeigt, Datei geladen, Gläubiger/Mandat geändert) | Nachvollziehbarkeit, Kassenprüfung; lit. f | 2 Jahre (R7), ohne IBAN und Namen |

- **`/vos/erase` mit `subject_kind=member`:** eigene Ermäßigungen und Zahler-Zeile löschen; Zeilen, in denen das Mitglied `payer_member` für andere ist, auf `payer_member = NULL`, `mandate_id = NULL` setzen – Sollstellung und Einzug melden „Zahler fehlt“. Ist das Mitglied Kontoinhaber eines Mandats, wird dort `holder_member = NULL`. Mandate ohne verbleibenden Zahler bekommen `ended_on`; ohne Einzug in den letzten 14 Monaten werden sie gelöscht, sonst `REVOKED` mit `retain_until` (Art. 17 Abs. 3 lit. b, e). Sollposten und Zahlungen bleiben bis Fristende unter dem Pseudonym; die Oberfläche zeigt „gelöschtes Mitglied“.
- **`/vos/export`:** Posten, Zahlungen, Ermäßigungen. Volle IBAN und Kontoinhaber nur, wenn `holder_member` am Mandat das Pseudonym der betroffenen Person ist; sonst „Lastschrift über Mandat VFL-0042, IBAN ••••1234“. Kontoinhaber ohne Mitgliedschaft: Ablauf 10. Export- und Erase-Test je Fall: selbst zahlend; Kind, dessen Zahler ein Elternteil **mit** Mitgliedschaft ist; Kind mit Mandat eines Elternteils **ohne** Mitgliedschaft (`payer_member = NULL`, `holder_member = NULL` → nur Referenz und ••••1234); zweites Mitglied zahlt selbst über das Mandat eines anderen Mitglieds (eigene `payers`-Zeile, `holder_member` = anderes Mitglied → nur Referenz und ••••1234); Hauptmitglied mit Angehörigen; Erase des Kontoinhabers setzt `holder_member = NULL`.
- **`/vos/records`:** jede Datenart oben mit Zweck und Frist; `docs/datenschutz/beitraege.md`.
- **Logs:** keine Namen, IBAN, Beträge, Referenzen, Pseudonyme; nur Anzahlen und Laufkennungen.

## 9. Sicherheit

- **Modul-Datenschlüssel (E1, V3a):** baut auf dem vorhandenen Supervisor-Weg für Modul-Geheimnisse auf (`moduleSecretsDir`, eingebunden als `/run/secrets/data_key`, read-only, nicht im Modul-Backup, nicht im Update-Schnappschuss). **Der Kern leitet ab** mit dem vorhandenen `deriveKey` (HKDF-SHA256, `oidc/keys.go`) und festem Label `"vereinos module data v1" ‖ 0x00 ‖ module_id` und gibt nur den abgeleiteten Schlüssel je Modul über den bestehenden Kern→Supervisor-Weg weiter; der Supervisor liest `core.key` nie. Der Schlüssel hängt nur an `core.key` und Modul-ID: nach Entfernen und Neuinstallation ist er gleich, ein behaltenes Volume bleibt lesbar. Entfernen mit Daten löscht das Volume erst nach Hinweis auf die Aufbewahrung (R6) und angebotenem Export. Gegen einen übernommenen Server schützt das nicht (ehrlich in der Doku).
- **Wechsel oder Verlust von `core.key`:** (a) `settings.key_check` hält einen HMAC des Datenschlüssels über einen festen Text. Weicht er ab oder schlägt eine Entschlüsselung fehl, sind Sollstellung, Einzugslauf, Download und IBAN-Anzeige gesperrt (`409 key_changed`, Hinweis „core.key aus dem Backup zurückholen“) – keine Teildatei, kein Absturz. (b) Sind mehr als 20 % (mindestens 5) der bekannten Pseudonyme nicht über den Rückweg auflösbar, sperrt die Sollstellung (`409 pseudonyms_unresolved`), damit nie ein zweiter Sollposten je Mitglied entsteht. (c) **V3b liefert nur „kein stiller neuer `core.key`“:** sind Module mit Daten installiert und fehlt `core.key`, startet der Kern nur mit ausdrücklichem `--new-core-key`; `docs/backup.md` beschreibt das als Datenverlust (IBAN unlesbar, Mandate neu erfassen, Belege unter alten Pseudonymen nicht mehr zuordenbar, TOTP und Prüfprotokoll-Kette betroffen) mit dem Wiederherstellungsweg „core.key aus dem Kern-Backup“. (d) **Eine Rotation von `core.key` gibt es in diesem Konzept nicht.** Sie betrifft weit mehr als Beiträge (TOTP, Prüfprotokoll-Kette, OIDC-Signatur, paarweise `sub` aller Module, Modul-Datenschlüssel) und wird ein eigener späterer Kern-Job (Abschnitt 10, „Später“).
- **Restore erkennen:** bei `vos-supervisor backup restore` **und** beim automatischen Zurückspielen des Update-Schnappschusses schreibt der Supervisor eine Markierung mit der Datenzeit nach `/run/secrets/restored_at` (V3a). Ist sie neuer als `settings.restore_ack`, sind neuer Einzugslauf, Download und **alle Zustandswechsel** von Läufen (auch eingespielter `CREATED`-Läufe, die nach dem Backup schon eingereicht sein können) gesperrt, bis jemand mit `beitraege.einziehen` mit frischer Bestätigung „Läufe seit <Backup-Zeit> mit dem Kontoauszug geprüft“ bestätigt (`RESTORE_ACK`). VM- oder Volume-Schnappschüsse am Supervisor vorbei erkennt das nicht: Modul-README und `docs/backup.md` sagen das ausdrücklich und verlangen dann die Prüfung gegen den Kontoauszug von Hand (Muster Imkerei 3f).
- **Datei-Erzeugung:** `encoding/xml` (kein Text-Templating), SEPA-Zeichensatz, Summen und `NbOfTxs` vom Server. `MsgId` und `EndToEndId` **deterministisch**: HMAC (eigener abgeleiteter Schlüssel) über Ausführungsdatum und sortierte Sollposten-IDs bzw. Lauf und Mandat, gekürzt auf 35 Zeichen. Das hilft der Doppeleinreichungsprüfung der Bank nur bei gleichem Lauf bzw. gleichem Ausführungsdatum; nach einem Restore liegt das Datum meist neu. Der eigentliche Schutz ist die Restore-Sperre. Download `attachment`, `no-store`, `nosniff`; nur per `POST` mit Origin-Prüfung und frischer Bestätigung. Höchstens 5 000 Transaktionen je Datei.
- **Prüfung im Test:** Golden-Files und XSD-Prüfung mit `xmllint` im Docker-Test (keine Go-Abhängigkeit); Grenzwerte 0,01–999 999 999,99 €.
- **IBAN-Anzeige:** voll nur im Mandat-Detail mit `beitraege.einziehen`, sonst `DE89 •••• 1234`; jedes Anzeigen schreibt `IBAN_SHOWN` (wer, wann, Mandat).
- **Vier-Augen-Ersatz (E10):** Gläubiger-Änderung mit frischer Bestätigung, Ereignis und Benachrichtigung des Vorstands; Hinweis in der Laufvorschau; Kassenprüfungsliste neuer/geänderter Mandate (Ablauf 9).
- **CSV und Druck:** CSV über den vorhandenen Formel-Schutz (wie Imkerei `csvText`), da Kontoinhaber und Namen freier Text sind; Druckseiten mit `html/template`, CSP `default-src 'none'`, `no-store`, `nosniff`.
- **Idempotenz:** Sollstellung über `UNIQUE` und „nur wenn noch kein Posten“; Einzugslauf sperrt seine Posten in derselben Transaktion (`_txlock=immediate`); ein Posten ist höchstens in einem Lauf „im Einzug“ (Ablauf 4); Storno nur außerhalb offener Läufe (Abschnitt 4).

## 10. Aufteilung in Jobs (Reihenfolge, je ≤ 12 Akzeptanzkriterien)

| Job | Inhalt | Voraussetzung |
|---|---|---|
| **V1** | Kern: VS Teil 1c – Rückweg-API `departments`/`memberships`/`register` (Mitgliedsnummer aus K4, sobald da), Mitglieds-Pseudonym, `subject_kind=member` mit allen Auslösern; ggf. teilbar (V1-1 Rückweg und Pseudonym, V1-2 `subject_kind` mit Auslösern) | VS Teil 1 |
| **V2** | Kern/SDK: Einrichtungs-Assistent der Module (`provides.setup`, `vos-setup.v1`, Komponente in `web/ui`) – Backlog vorhanden | – |
| **V3a** | Kern/Supervisor: Kern leitet Modul-Datenschlüssel ab (`deriveKey`), Supervisor legt ihn in `moduleSecretsDir` ab; Markierung `restored_at` bei Restore und Rückspielen des Update-Schnappschusses | – |
| **V3b** | Kern: kein stiller neuer `core.key` bei Moduldaten (`--new-core-key`), Doku `docs/backup.md` (Datenverlust, Wiederherstellung, VM-Schnappschüsse) | V3a |
| **B1a** | Modul-Gerüst `modules/beitraege` (Manifest ohne `provides.setup`, Rechte, Rollenvorschlag, Pflicht-Endpunkte), `settings` mit `GET/PUT /api/settings` (ohne Gläubiger), Sätze, Ermäßigungen, Zahler (`payers` noch ohne `mandate_id`); Backend | V1 |
| **B1b** | Sollstellung mit Vorschau und Pseudonym-Sperre, Storno/Korrektur mit `revision`, Zahlungen von Hand, Guthaben/Verrechnung, offene Posten, Unveränderlichkeits-Trigger, Erase/Export für Posten | B1a |
| **B2a** | Mandate anlegen – Backend: Verschlüsselung, `key_check`, IBAN-Prüfung, `holder_member`, Referenzen, Spalte `payers.mandate_id` per Migration, Tabelle `audit` mit `IBAN_SHOWN`, Erase/Export/Fristlauf für Mandate | B1b, V3a, V3b |
| **B2b** | Gläubiger-Felder in `settings` (Gläubiger-ID-Prüfung, Benachrichtigung), Änderung/Widerruf/Verfall mit `amend`, Mandatsformular mit Tabelle `prenotices` (`source=FORM`), Kontoinhaber-Auskunft | B2a |
| **B3a** | Einzugslauf (je Mandat), `pain.008.001.08` deterministisch, Zustände mit `STATE_CHANGED`, Bankarbeitstage, Download-Regeln, Restore-Sperre; XSD-Test; ggf. teilbar (B3a-1 Lauf, Datei, Zustände; B3a-2 Download-Regeln, Restore-Sperre mit Bestätigung) | B2b |
| **B3b** | Vorabankündigung (Liste, Prüfung im Lauf; die Tabelle besteht seit B2b), Rücklastschrift je Posten, Erstattung, Wiedereinzug, Kassenprüfungsliste | B3a |
| **B4a** | Oberfläche Sollliste, Sätze, Ermäßigungen, Zahler; Browserprüfung | B1b |
| **B4b** | Oberfläche Zahlungen, offene Posten; Einrichtungs-Assistent (`provides.setup`, `GET /vos/setup`) | B4a, B2b, V2 |
| **B5** | Oberfläche Mandate, Einzugslauf, Rücklastschriften | B3b, B4b |
| **B6** | Abrechnung je Abteilung (Soll/Ist/offen, CSV), DATEV-Buchungsstapel optional | B3b; Muster Imkerei 3e-iii |
| **B7** | Vorabankündigung und Erinnerung per E-Mail | B3b, K4, K5 (`core.mail.send` für Module) |
| **B8** | Zahlungsabgleich aus CAMT.053 und Bank-CSV (Vorschlag, Bestätigung durch Mensch) | B3b |

Jeder Job trägt im Backlog seine Obergrenze „≤ 12 AK“; ein Job, der beim Spezifizieren darüber liegt, wird an der genannten Stelle geteilt. V3b hängt nicht an V1, weil die Rotation (mit Pseudonym-Zuordnung) entfällt.

**Später (nicht eingeplant):** **Kern-Job „`core.key` rotieren“** (Voraussetzung für Module: V1, V3b) mit vollem Umfang: TOTP neu verschlüsseln, Prüfprotokoll mit Abschlusseintrag neu verketten, JWKS mit altem und neuem `kid` während der Umstellung, Zuordnung paarweiser `sub` und Pseudonyme alt → neu je Modul, neue Modul-Datenschlüssel; zweiphasig mit Rücknahme (alter Schlüssel bleibt, bis alle Module ein idempotentes `/vos/rekey` bestätigt haben), danach alten Datenschlüssel aus `secrets/<id>` löschen; Hinweis in `docs/backup.md` „nach der Rotation sofort neue Backups, ältere brauchen das alte `core.key`“. Weiter: Quittungen und Zuwendungsbestätigungen (R10); „Meine Beiträge“ für Mitglieder; Online-Mandat; Abteilungsleitung mit Geltungsbereich (VS 4b); Rechnungen an Nicht-Mitglieder; Einmalbeiträge (Aufnahmegebühr, Umlage); weitere SEPA-Länder mit eigenen Regeln (AT, CH-Adresse).

## 11. Entscheidungen

Alle Entscheidungen sind so freigegeben, wie sie empfohlen waren.

| # | Frage | Entscheidung | Status |
|---|---|---|---|
| E1 | IBAN verschlüsseln, womit? | Ja, AES-256-GCM mit Modul-Datenschlüssel aus dem Kern (V3a, `/run/secrets`), nicht mit einem Schlüssel im selben Volume. Auch die alte IBAN bei Änderung. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E2 | Namen der Mitglieder im Modul? | Nein; nur Pseudonym, Namen live über `core.register.read`. Ausnahme Kontoinhaber im Mandat und als Kopie im Einzugsposten. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E3 | Familienbeitrag? | Über Beitragsarten im Kern („Familie“ beim Hauptmitglied, „Familie – mitversichert“ 0 €) und Zahler im Modul; keine Haushalts-Tabelle. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E4 | Eintritt/Austritt im Zeitraum? | `proration`: Vorgabe anteilig nach vollen Monaten ab Eintrittsmonat; Austritt: angefangener Zeitraum voll. Abweichende Satzung: `FULL` oder `NEXT`. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E5 | Vorabankündigung? | Fälligkeitsplan im Mandatsformular und Liste je Lauf, beide in `prenotices`; neue Ankündigung bei Betrags-, Termin- oder IBAN-Änderung; E-Mail mit B7. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E6 | Eine Lastschrift je Posten, Zahler oder Mandat? | Je Mandat und Lauf eine (alle Zahler des Mandats); Aufteilung über `collection_item_charges`, Rückbuchung der ganzen Transaktion, je Posten verbucht. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E7 | Sequenztyp? | Immer `RCUR`; `FRST` nur, falls R1 es für eine Bank verlangt (Einstellung). | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E8 | DATEV? | Optional in B6, Format wie Imkerei 3e-iii; gemeinsames Paket unter `sdk/` erst, wenn beide stabil sind. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E9 | Anschrift/E-Mail aus K4? | `core.register.read` erweitern (E-Mail für B7, Anschrift nur außerhalb EWR), je Feld eigene Zustimmung. Ohne K4 Verwendungszweck mit Mandatsreferenz. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E10 | Vier-Augen-Prinzip beim Einzug? | Nein im Modul (Upload braucht die TAN der Bank). Ersatz: frische Bestätigung, Vorstand wird bei Gläubiger-Änderung benachrichtigt, Kassenprüfungsliste. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E11 | Mehrere Gläubiger? | Nein; ein Gläubiger je Verein. Abteilungskonten später, falls Pilotvereine es brauchen. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E12 | Lastschriftdatei speichern? | Nein; deterministisch neu erzeugen, gegen `file_sha256` prüfen, kein Download ab `SUBMITTED`. | entschieden, freigegeben vom Maintainer am 2026-11-19 |
| E13 | Rhythmus je Mitglied wählbar? | Nein; der Rhythmus hängt am Satz der Beitragsart. Wer monatlich statt jährlich zahlt, bekommt eine eigene Beitragsart. | entschieden, freigegeben vom Maintainer am 2026-11-19 |

## 12. Review 2026-11-19: eingearbeitet

- **Runde 2, Security:** 1 Schlüsselkennung `key_check`, Sperre `409 key_changed` und bei unauflösbaren Pseudonymen, V3 liefert Umschlüsselung und Verlust-Weg; 2 Restore-Markierung des Supervisors, Einzugssperre bis Bestätigung, `MsgId`/`EndToEndId` deterministisch; 3 `amend` ohne IBAN (SMNDA), alte IBAN nur verschlüsselt; 4 Export mit voller IBAN nur an zahlende Person, Kontoinhaber-Auskunft (Ablauf 10); 5 Datei nicht gespeichert (E12), Download-Regeln, `CtrlSum`/Anzahl/Konto/Hash; 6 Gläubiger-Änderung mit Bestätigung und Benachrichtigung, Laufhinweis, Kassenprüfungsliste, `created_by_sub` an Mandaten; 7 CSV-Formelschutz; 8 DSGVO: `audit`, `payer_member` beim Löschen, Mandat ohne Zahler.
- **Runde 2, Code:** 1 `collection_item_charges`, Rückbuchung je Posten; 2 `revision` statt „nicht storniert“, Sollstellung legt Storniertes nicht neu an, Guthaben/Verrechnung; 3 wie Security 3; 4 `prenotices`, Mandatsänderungen/Widerruf/Verfall, Wiedereinzug und Erstattung, Verwerfen nur vor `SUBMITTED`, sonst `REJECTED`; 5 B1a/b, B3a/b, B4a/b; 6 `settings` in B1a/B2, `provides.setup` und `GET /vos/setup` in B4b; 7 Rückfall auf Mandatsreferenz; 8 Erase des Hauptmitglieds, Zahler zum Einzugszeitpunkt, E13; 9 V3 auf `moduleSecretsDir`/`deriveKey`, Schlüssel bei Neuinstallation; 10 `paid_on`, `period_kind`; 11 dieser Abschnitt.
- **Runde 3, Security:** 1 V3 nur noch „kein stiller neuer `core.key`“ (V3b); die vollständige Rotation ist ein eigener späterer Kern-Job (Abschnitt 10, „Später“), die Zusage aus Runde 2 ist damit ersetzt; 2 Kontoinhaber am Mandat gekennzeichnet (im Abschluss zu `holder_member` präzisiert), Export nur damit, Testfall Elternteil ohne Mitgliedschaft; 3 Restore-Sperre auch für Download und Zustandswechsel, Markierung auch beim Zurückspielen des Update-Schnappschusses, VM-Schnappschüsse in README/`docs/backup.md`; 4 `MsgId`-Aussage auf gleichen Lauf/gleiches Datum eingeschränkt; 5 `amend`/`old_iban_enc` erst bei `BOOKED` löschen, `CreDtTm` = `created_at`; 6 Kern leitet den Datenschlüssel ab, der Supervisor liest `core.key` nie.
- **Runde 3, Code:** 1 „im Einzug“ neu definiert (Wiedereinzug nach `RETURN` möglich, Test); 2 `UNIQUE(cancels_charge_id)`, Storno gesperrt in `CREATED`/`SUBMITTED`-Läufen, offen/Guthaben je `(member, fee_type_id, period)`; 3 `RETURN` nur nach `BOOKED`, in Höhe der `DEBIT`-Zahlung, keine Teilrückbuchung, `REJECTED` ohne Zahlung; 4 eine Transaktion und eine Vorabankündigung je Mandat (Begriffe, E6); 5 B2a/B2b, V3a/V3b, B3a und V1 „ggf. teilbar“, AK-Obergrenze im Backlog; 6 V3b ohne V1 (Rotation entfällt), `prenotices` entsteht in B2b, Prüfung in B3b; 7 R6 vor B1b, R1/R4 SMNDA vor B2b; 8 TARGET2-Kalender im Code berechnet mit Tabellentest; 9 `audit` `STATE_CHANGED`, `RETURN_BOOKED`, `RESTORE_ACK`.
- **Abschluss 2026-11-19:** Security Runde 3 Befund 1 `holder_member` (Pseudonym des Kontoinhabers) statt Wahrheitswert, Export mit voller IBAN nur an den Kontoinhaber, Erase setzt `holder_member = NULL`, Testfall zweites Mitglied am fremden Mandat; Code Runde 3: 1 `payers.mandate_id` erst ab B2a, 2 R4 wie Abschnitt 9, 3 R2 vor B2b und Fälligkeitsplan als „Entwurf“, 4 Kopfzeile; E1–E13 freigegeben vom Maintainer am 2026-11-19.
