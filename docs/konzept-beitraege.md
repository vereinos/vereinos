# Konzept: Beiträge und SEPA-Lastschrift (Modul `beitraege`)

Stand 2026-11-19, Entwurf zur Prüfung. Grundlage: Maintainer-Entscheidungen 2026-11-13 (Beiträge als eigenes Modul im Katalog; Rollenvorschläge und Einrichtungs-Assistent der Module), Backlog „Modul Beiträge und Abrechnung“ und „Kern K6“, [Konzept Vereinsstruktur](konzept-vereinsstruktur.md) (Abschnitt 1: der Kern speichert an einer Beitragsart nur Kennung und Namen, keinen Betrag; Abschnitt 5: Kern-API für Module), [Architektur](architektur.md), Stil wie [Konzept Imkerei Etappe 3](konzept-imkerei-etappe3.md). Fachliches Vorbild: OpenJVerein (Beitragsgruppen, Zahler, Mandate, Abrechnungslauf), Architektur Abschnitt 11.

## 1. Ziel

Die Kassenwartin eines Vereins mit 50 bis 5 000 Mitgliedern erzeugt einmal im Jahr (Halbjahr, Quartal) die **Sollliste** aus den Beitragsarten der Mitglieder, verwaltet die **SEPA-Lastschriftmandate**, lädt eine **Lastschriftdatei (pain.008)** ins Online-Banking hoch, erfasst **Rücklastschriften** und Überweisungen und sieht jederzeit, wer was schuldet – je Mitglied und je Abteilung. Heute geschieht das in Excel und mit Bank-Software; IBANs liegen in Tabellen auf privaten Rechnern.

**Keine Buchhaltung:** kein Kontenrahmen, keine Bilanz, keine Kasse, keine Steuererklärung. Das Modul ist ein Nebenbuch „Mitgliedsbeiträge“; die Buchhaltung des Vereins bekommt Summen als CSV und optional als DATEV-Buchungsstapel. Die Bankverbindung zur Bank (FinTS/EBICS) baut das Modul nie selbst: die Datei lädt ein Mensch mit der TAN der Bank hoch – das ist zugleich das zweite Augenpaar.

## 2. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Beitragsart** | im Kern je Abteilung (Kennung, Name), z. B. „Fußball / Erwachsene“. Das Modul liest sie, ändert sie nie. |
| **Beitragssatz** (`fee_rates`) | Betrag und Rhythmus (Jahr, Halbjahr, Quartal, Monat) einer Beitragsart ab einem Stichtag, mit Fälligkeit im Zeitraum. Historisiert: ein neuer Satz gilt ab `valid_from`. |
| **Ermäßigung** | benannte Minderung (Prozent oder fester Betrag), je Mitglied mit Zeitraum und optional „Nachweis geprüft am“ (Schüler, Studierende). Der Nachweis selbst wird nicht gespeichert. |
| **Zahler** | wer für ein Mitglied zahlt: das Mitglied selbst oder ein anderes Mitglied (Eltern, Familie), mit Mandat oder als Überweiser. |
| **Familienbeitrag** | eine Beitragsart „Familie“ beim Hauptmitglied, die Angehörigen in „Familie – mitversichert“ mit Satz 0 €; ihr Zahler ist das Hauptmitglied (E3). |
| **Sollposten** (`charges`) | was ein Mitglied für eine Beitragsart in einem Zeitraum schuldet, mit Fälligkeit. Unveränderlich; Korrektur über Storno und neuen Posten. |
| **Sollstellung** | Lauf, der für einen Zeitraum alle fehlenden Sollposten anlegt (idempotent). |
| **Mandat** | SEPA-Lastschriftmandat (Basislastschrift, CORE, wiederkehrend): Kontoinhaber, IBAN, ggf. BIC, Mandatsreferenz, Unterschriftsdatum. |
| **Gläubiger-ID** | Gläubiger-Identifikationsnummer des Vereins (Bundesbank), z. B. `DE98ZZZ09999999999`. |
| **Einzugslauf** (`collections`) | Auswahl fälliger offener Posten mit Mandat → eine pain.008-Datei mit Ausführungsdatum. |
| **Vorabankündigung** | Pre-Notification an den Zahler: Betrag, Fälligkeit, Mandatsreferenz, Gläubiger-ID. |
| **Zahlung** (`payments`) | Eingang zu einem Sollposten (Lastschrift, Überweisung, bar) oder Rückbuchung (Rücklastschrift, negativ). Offen = Soll − Summe der Zahlungen. |

## 3. Abgrenzung Kern ↔ Modul

| Daten | Wo | Warum |
|---|---|---|
| Abteilungen, Beitragsarten, Zugehörigkeiten, Namen | Kern | Vereinsstruktur, Rechte ([Konzept Vereinsstruktur](konzept-vereinsstruktur.md) Abschnitt 1) |
| Anschrift, E-Mail, Mitgliedsnummer | Kern (K4, parallel) | Stammdaten mit eigenem Zweck; das Modul liest nur, was es braucht (E9) |
| Beträge, Ermäßigungen, Zahler, Mandate, IBAN, Sollposten, Zahlungen, Einzugsläufe | Modul | eigener Zweck, eigene Fristen (§ 147 AO), nur aktiv, wenn der Verein das Modul installiert |

Das Modul kennt Mitglieder nur als **Mitglieds-Pseudonym** (`member`, HMAC je Modul, Vereinsstruktur Abschnitt 5) und liest über den Rückweg: `GET /api/v1/module/departments` (`core.departments.read`), `…/memberships` (`core.memberships.read`), `…/register` (`core.register.read`, Name, Eintritt, Austritt). Namen speichert es nicht, außer dem **Kontoinhaber** im Mandat (oft ein Elternteil, kein Mitglied).

## 4. Datenmodell (SQLite, Moduldatenbank)

Alle Tabellen `STRICT`, UUIDv4 als `TEXT`, Datum ISO, Beträge **Cent als INTEGER** (Summen `int64` mit Überlaufprüfung), Währung nur EUR. Kern-Kennungen (`member`, `fee_type_id`, `department_id`) ohne Fremdschlüssel, beim Schreiben gegen den Rückweg geprüft.

```
settings          id=1, creditor_name, creditor_id, creditor_iban_enc, creditor_bic?, mandate_prefix,
                  lead_days (Vorgabe 2 Bankarbeitstage), prenotice_days (Vorgabe 14), proration (FULL|MONTHS|NEXT),
                  purpose_template, Zeitstempel
fee_rates         id, fee_type_id, valid_from, amount_cents (0–10⁷), interval (YEAR|HALF|QUARTER|MONTH),
                  due_offset_days, UNIQUE(fee_type_id, valid_from)
reductions        id, name (1–64), kind (PERCENT|FIXED), value, needs_proof
member_reductions id, member, reduction_id, valid_from, valid_to?, proof_checked_on?
payers            member PK, payer_member?, mandate_id → mandates SET NULL, method (DEBIT|TRANSFER)
mandates          id, reference UNIQUE (≤ 35, ohne Namen), holder_name, holder_address JSON? (nur Zahler außerhalb EWR),
                  iban_enc, iban_hmac, iban_last4, bic?, signed_on, status (ACTIVE|REVOKED|EXPIRED|INVALID),
                  last_collected_on?, ended_on?, amended JSON? (alte IBAN/Referenz für AmdmntInfDtls), retain_until?
charges           id, member, fee_type_id, department_id (Kopie), period (2027, 2027-H1, 2027-Q2, 2027-03), due_on,
                  base_cents, reduction JSON? (Kopie), amount_cents, cancels_charge_id?, created_by_sub, created_at,
                  retain_until; UNIQUE(member, fee_type_id, period) WHERE cancels_charge_id IS NULL AND nicht storniert
payments          id, charge_id, amount_cents (±), on, method (DEBIT|TRANSFER|CASH|RETURN|OTHER),
                  collection_item_id?, return_reason?, note? (≤ 200), created_by_sub, retain_until
collections       id, msg_id, collection_date, count, total_cents, file_sha256, xml_enc?, xml_delete_after,
                  state (CREATED|SUBMITTED|BOOKED|DISCARDED), created_by_sub, created_at
collection_items  id, collection_id, charge_id, mandate_reference, end_to_end_id, amount_cents,
                  holder_name (Kopie), iban_last4, retain_until
```

- **Sollposten und Zahlungen sind unveränderlich** (Trigger gegen `UPDATE`, `DELETE` nur nach `retain_until` im Fristlauf, Muster Imkerei 3e-i). Storno ist ein Posten mit `cancels_charge_id` und negativem Betrag.
- **Offen** wird berechnet, nicht gespeichert: `amount − Σ payments`. Status für die Anzeige: offen, im Einzug, bezahlt, zurückgebucht, storniert.
- **IBAN verschlüsselt** (E1): AES-256-GCM mit Modul-Datenschlüssel, Zusatzdaten = Mandats-ID; `iban_hmac` (HMAC-SHA256, eigener abgeleiteter Schlüssel) für „IBAN schon vorhanden“; `iban_last4` für Anzeige und Belege.

## 5. Abläufe

1. **Einrichtung** (Assistent über `provides.setup`, „Später“/„Jetzt nicht“): Name des Vereins als Gläubiger, Gläubiger-ID (Prüfziffer), Vereinskonto, Mandatsreferenz-Präfix, Vorlauf, Frist der Vorabankündigung (Hinweis: Verkürzung nur, wenn Satzung/Beitragsordnung oder Mandat sie vorsieht, R2), anteilige Beiträge bei Eintritt (E4), dann je Beitragsart aus dem Kern ein Satz. Ohne Gläubiger-ID: Sollliste und Überweiser ja, Lastschrift nein.
2. **Sollstellung** „Beiträge 2027 erzeugen“: Zeitraum wählen → Vorschau (Anzahl Mitglieder, Summe je Abteilung, Hinweise: Beitragsart ohne Satz, Mitglied ohne Zahler, Ermäßigung mit abgelaufenem Nachweis) → Anlegen. Grundlage: am Zeitraum wirksame Zugehörigkeiten (Eintritt im Zeitraum nach `proration`, Austritt innerhalb: voller Beitrag des angefangenen Zeitraums, E4). Erneuter Lauf legt nur Fehlendes an. Ein späterer Satzwechsel ändert bestehende Posten nicht.
3. **Mandat erfassen:** Kontoinhaber, IBAN (Prüfziffer ISO 13616, Länge je Land, nur SEPA-Länder), BIC optional (Pflicht nur außerhalb EWR), Unterschriftsdatum, Zahler zuordnen (mehrere Mitglieder je Mandat). Referenz vergibt das Modul (`<Präfix>-<laufende Nummer>`). **Mandatsformular drucken** (`html/template`) mit Gläubiger-ID, Referenz, Vorabankündigung „jährlich am …“ als Fälligkeitsplan (E5). Änderung der IBAN → Mandatsänderung, die nächste Datei meldet sie (`AmdmntInd`).
4. **Einzugslauf:** fällige offene Posten mit aktivem Mandat → Ausführungsdatum (frühestens heute + `lead_days` TARGET2-Bankarbeitstage) → Vorschau (Anzahl, Summe, übersprungene Posten mit Grund) → Datei `pain.008.001.08` erzeugen und herunterladen; Posten sind „im Einzug“. Je Zahler eine Transaktion über alle seine Posten (E6), Verwendungszweck aus Vorlage ohne Namen („Mitgliedsbeitrag 2027 Nr. 123“). Danach „bei der Bank eingereicht“ und „gebucht“ (legt die Zahlungen an) oder „verworfen“ (Posten wieder offen, Datei gelöscht).
5. **Vorabankündigung:** Liste je Zahler (Betrag, Datum, Referenz, Gläubiger-ID) als Druck/CSV für Serienbrief; per E-Mail erst mit K4/K5 (Job B7). Der Einzugslauf warnt, wenn das Ausführungsdatum näher als `prenotice_days` nach Erzeugung der Liste liegt.
6. **Rücklastschrift:** am Posten oder im Lauf „zurückgebucht“ mit Grundcode (AC04, AC06, AM04, MD01, MD06, MS02, SL01, Sonstiges) und optional Bankgebühr als eigener Sollposten (R8). AC04/MD01 setzen das Mandat auf `INVALID`; nächste Einzüge überspringen es.
7. **Zahlungseingang:** Überweisung oder bar am Posten erfassen; Liste „offene Posten“ mit Filtern (Abteilung, Zeitraum, Zahlart), Druck/CSV. Abgleich aus CAMT.053/CSV-Kontoauszug ist Job B8.
8. **Erinnerung/Mahnung:** Liste der Säumigen mit Stufe; Versand per E-Mail erst mit K5 (Job B7). Ausschluss nach Satzung entscheidet der Vorstand im Kern, nicht das Modul.
9. **Abrechnung je Abteilung:** Soll, Ist, offen je Abteilung, Beitragsart und Zeitraum; CSV; DATEV-Buchungsstapel optional (E8).

Alle Texte über i18n (de, en), Material-3-Tokens aus `web/ui`, Oberfläche unter `web/beitraege`, Desktop zuerst, Listen am Handy lesbar.

## 6. Rechte

| Recht | Darf | Rollenvorschlag |
|---|---|---|
| `beitraege.lesen` | Sollliste, offene Posten, Auswertungen; Mandate nur mit `…last4` | Kassenwart, Vorstand |
| `beitraege.verwalten` | Sätze, Ermäßigungen, Zahler, Sollstellung, Storno, Zahlungen erfassen | Kassenwart |
| `beitraege.einziehen` | Mandate anlegen/ändern, volle IBAN sehen, Einzugsläufe, Rücklastschriften | Kassenwart |
| `beitraege.einrichten` | Einrichtung, Gläubiger-Daten | Kassenwart |

Alle Routen auch `GET` über das jeweilige Recht; nie in `provides.guest_rights`. Abteilungsleitungen lesen später nur ihre Abteilung (Geltungsbereich, Vereinsstruktur Teil 4b). Mitglieder sehen ihre eigenen Posten erst mit „Meine Beiträge“ (Später). Rollen-Tabellentest je Route.

## 7. Rechtsrahmen (fachlich, nicht geprüft) – Mensch-Prüfpunkte R1…R10

| # | Thema | Fachliche Annahme im Konzept | Mensch prüft |
|---|---|---|---|
| R1 | SEPA-Regelwerk CORE (EPC) | Vorlauf D-1 Bankarbeitstag (Vorgabe 2), immer `RCUR` (FRST seit 2016 nicht mehr nötig, E7), Mandat verfällt nach 36 Monaten ohne Einzug, Referenz ≤ 35 Zeichen eindeutig je Gläubiger-ID | aktuelle Rulebook-Version, Bank-Annahme von RCUR beim Erst-Einzug |
| R2 | Vorabankündigung | 14 Kalendertage, verkürzbar durch Vereinbarung (Satzung, Beitragsordnung, Mandatstext); einmalige Ankündigung mit Fälligkeitsplan reicht bei gleichbleibenden Beträgen | Frist, Form, Wirksamkeit des Fälligkeitsplans im Mandat |
| R3 | Mandatsform | schriftlich mit Unterschrift; Pflichtangaben; Mandat eines Dritten (Eltern) für ein Mitglied | Mustertext, Online-Mandat (Später) |
| R4 | Dateiformat | `pain.008.001.08` nach DFÜ-Abkommen Anlage 3 (aktuell 3.9/3.10, GBIC_5); `pain.008.001.02` wird bei vielen Banken im November 2026 abgeschaltet; strukturierte/hybride Adresse nur bei Zahlern außerhalb EWR; Zeichensatz: Umlaute transliteriert (ä → ae) | aktuelle Anlage 3, Upload bei 3 Banken (Sparkasse, Volksbank, eine Direktbank) |
| R5 | Gläubiger-ID | vom Verein bei der Bundesbank beantragt; Prüfziffer nach ISO 7064 ohne Geschäftsbereichskennung | Hinweistext |
| R6 | Aufbewahrung | Sollposten, Zahlungen, Einzugsposten als Buchungsbelege 8 Jahre (§ 147 AO, BEG IV), Mandate bis 14 Monate nach dem letzten Einzug (Erstattungsfrist 13 Monate) bzw. Ende des Mandats; Aufzeichnungspflicht gemeinnütziger Vereine (§ 63 Abs. 3 AO) | Fristen, ob Mandate selbst 8 Jahre Beleg sind |
| R7 | DSGVO für Bankdaten | IBAN kein Art.-9-Datum; Rechtsgrundlage Art. 6 Abs. 1 lit. b (Mitglied) bzw. f (Dritter als Kontoinhaber); Verschlüsselung als TOM (Art. 32); Auskunft an Kontoinhaber ohne Konto über die Kassenwartin | Rechtsgrundlage Dritter, Informationspflicht Art. 14 |
| R8 | Rücklastschriftgebühren | nur tatsächliche Bankgebühr weiterberechnen, keine Pauschale ohne Satzungsgrundlage | Text, Grundlage |
| R9 | Mahnung | Erinnerung ohne Verzugszinsen; Verzug und Ausschluss nach Satzung | Mustertexte (Job B7) |
| R10 | Umsatzsteuer, Zuwendungen | echte Mitgliedsbeiträge nicht steuerbar; Mitgliedsbeiträge an Sportvereine nicht als Spende abziehbar (§ 10b Abs. 1 S. 8 EStG); DATEV-Konten „bitte prüfen“ | vor B6 bzw. Zuwendungsbestätigung (Später) |

Mensch-Prüfpunkte vor dem Merge von B2 (R3, R5, R7), B3 (R1, R2, R4, R6, R8), B6 (R10), B7 (R9).

## 8. DSGVO

| Datenart | Zweck, Rechtsgrundlage | Frist |
|---|---|---|
| Sätze, Ermäßigungen (ohne Personen) | Beitragsberechnung | durch die Kassenwartin |
| Ermäßigung je Mitglied, Zahler | Beitragsberechnung; lit. b | mit dem Mitglied (`subject_kind=member`) |
| Mandat (Kontoinhaber, IBAN, BIC, Datum) | Einzug; lit. b, f (R7) | 14 Monate nach letztem Einzug bzw. Ende (R6), danach gelöscht |
| Sollposten, Zahlungen | Buchungsbeleg; lit. c | Ende des Kalenderjahres + 8 Jahre (R6), auch nach Austritt |
| Einzugsposten (Kontoinhaber-Kopie, `iban_last4`) | Buchungsbeleg, Abgleich mit Kontoauszug; lit. c | wie Sollposten |
| Lastschriftdatei (XML mit voller IBAN) | Nachweis gegenüber Bank, erneuter Upload | verschlüsselt, gelöscht 14 Monate nach Ausführungsdatum; Prüfsumme bleibt |

- **`/vos/erase` mit `subject_kind=member`:** Ermäßigungen und Zahler löschen; Mandate ohne Einzug in den letzten 14 Monaten löschen, sonst `REVOKED` mit `retain_until` (Art. 17 Abs. 3 lit. b, e); Sollposten und Zahlungen bleiben bis Fristende unter dem Pseudonym. Nach Löschung im Kern ist das Pseudonym nicht mehr auflösbar; die Oberfläche zeigt „gelöschtes Mitglied“.
- **`/vos/export`:** Posten, Zahlungen, Ermäßigungen, eigene Mandate mit voller IBAN (nur an die Person selbst).
- **`/vos/records`:** jede Datenart oben mit Zweck und Frist; `docs/datenschutz/beitraege.md`.
- **Logs:** keine Namen, IBAN, Beträge, Referenzen, Pseudonyme; nur Anzahlen und Laufkennungen.

## 9. Sicherheit

- **Modul-Datenschlüssel (E1):** der Kern leitet je Modul einen Schlüssel ab (`deriveKey(core.key, "vereinos module data v1" ‖ 0x00 ‖ module_id)`) und gibt ihn dem Modul über den Supervisor als Datei außerhalb des Daten-Volumes. Ein kopiertes Volume oder ein entschlüsseltes Modul-Backup verrät so keine IBAN; Restore funktioniert, weil `core.key` im Kern-Backup liegt. Gegen einen übernommenen Server schützt das nicht (ehrlich in der Doku).
- **Pseudonym-Stabilität:** wechselt `core.key`, ändern sich Pseudonyme und Datenschlüssel; der Kern bietet dafür eine Umschlüsselung oder verbietet den Wechsel bei installierten Modulen mit Daten (Pflicht für Job V1/V3).
- **Datei-Erzeugung:** `encoding/xml` (kein Text-Templating), Zeichen auf den SEPA-Zeichensatz begrenzt, Summen und `NbOfTxs` vom Server, `MsgId`/`EndToEndId` zufällig und eindeutig; Download `attachment`, `no-store`, `nosniff`; Erzeugen nur per `POST` mit Origin-Prüfung und frischer Bestätigung. Höchstens 5 000 Transaktionen je Datei.
- **Prüfung im Test:** Golden-Files und XSD-Prüfung mit `xmllint` im Docker-Test (keine Go-Abhängigkeit); Grenzwerte Betrag 0,01–999 999 999,99 €.
- **IBAN-Anzeige:** voll nur in Mandat-Detail mit `beitraege.einziehen`, sonst `DE89 •••• 1234`; das Anzeigen der vollen IBAN schreibt einen Eintrag (wer, wann, Mandat) ins Modul-Protokoll.
- **Idempotenz:** Sollstellung über `UNIQUE`, Einzugslauf sperrt seine Posten in derselben Transaktion (`_txlock=immediate`); ein Posten steht höchstens in einem nicht verworfenen Lauf.
- **Backup:** Moduldatenbank im nächtlichen verschlüsselten Backup; nach Restore warnt die Oberfläche, Läufe seit dem Backup zu prüfen (doppelter Einzug).

## 10. Aufteilung in Jobs (Reihenfolge, je ≤ 12 Akzeptanzkriterien)

| Job | Inhalt | Voraussetzung |
|---|---|---|
| **V1** | Kern: Vereinsstruktur Teil 1c – Rückweg-API `departments`/`memberships`/`register` (mit Mitgliedsnummer aus K4, sobald da), Mitglieds-Pseudonym, `subject_kind=member` mit allen Auslösern | VS Teil 1 |
| **V2** | Kern/SDK: Einrichtungs-Assistent der Module (`provides.setup`, `vos-setup.v1`, Komponente in `web/ui`) – Backlog vorhanden | – |
| **V3** | Kern/Supervisor: Modul-Datenschlüssel als Datei, Verhalten bei Wechsel von `core.key` | – |
| **B1** | Modul-Gerüst `modules/beitraege` (Manifest, Rechte, Rollenvorschlag Kassenwart, Pflicht-Endpunkte), Sätze, Ermäßigungen, Zahler, Sollstellung mit Vorschau, Storno, Zahlungen von Hand, offene Posten; Backend | V1 |
| **B2** | Mandate – Backend: Verschlüsselung, IBAN-/Gläubiger-ID-Prüfung, Referenzen, Status, Verfall 36 Monate, Mandatsänderung, Mandatsformular (Druck), Erase/Fristlauf | B1, V3 |
| **B3** | Einzug – Backend: Einzugslauf, `pain.008.001.08`, Bankarbeitstage, Vorabankündigungsliste, Rücklastschriften, Fristlauf für Dateien; Prüfung gegen XSD | B2 |
| **B4** | Oberfläche Sollliste, Sätze, Zahlungen, offene Posten + Einrichtungs-Assistent; Browserprüfung | B1, V2 |
| **B5** | Oberfläche Mandate, Einzugslauf, Rücklastschriften | B3, B4 |
| **B6** | Abrechnung je Abteilung (Soll/Ist/offen, CSV), DATEV-Buchungsstapel optional | B3; Muster Imkerei 3e-iii |
| **B7** | Vorabankündigung und Erinnerung per E-Mail | B3, K4, K5 (`core.mail.send` für Module) |
| **B8** | Zahlungsabgleich aus CAMT.053 und Bank-CSV (Vorschlag, Bestätigung durch Mensch) | B3 |

**Später (nicht eingeplant):** Quittungen und Zuwendungsbestätigungen (amtliches Muster, R10); „Meine Beiträge“ für Mitglieder (eigene Posten, Mandat ansehen, IBAN-Änderung beantragen); Online-Mandat; Abteilungsleitung mit Geltungsbereich (VS 4b); Rechnungen an Nicht-Mitglieder; Einmalbeiträge (Aufnahmegebühr, Umlage) als Posten ohne Satz; weitere SEPA-Länder mit eigenen Regeln (AT, CH-Adresse).

## 11. Entscheidungen (mit Empfehlung)

| # | Frage | Empfehlung |
|---|---|---|
| E1 | IBAN verschlüsseln, womit? | Ja, AES-256-GCM mit Modul-Datenschlüssel aus dem Kern (V3), nicht mit einem Schlüssel im selben Volume (schützt nichts). Lastschriftdateien ebenso. |
| E2 | Namen der Mitglieder im Modul? | Nein; nur Pseudonym, Namen live über `core.register.read`. Ausnahme Kontoinhaber im Mandat und als Kopie im Einzugsposten (steht ohnehin auf dem Kontoauszug). |
| E3 | Familienbeitrag? | Über Beitragsarten im Kern („Familie“ beim Hauptmitglied, „Familie – mitversichert“ 0 €) und Zahler im Modul; keine eigene Haushalts-Tabelle. |
| E4 | Eintritt/Austritt im Zeitraum? | Einstellung `proration`: Vorgabe anteilig nach vollen Monaten ab Eintrittsmonat; Austritt: angefangener Zeitraum voll, keine Erstattung. Abweichende Satzung: `FULL` oder `NEXT`. |
| E5 | Vorabankündigung? | Fälligkeitsplan im Mandatsformular als einmalige Ankündigung (R2) und Liste je Lauf; E-Mail mit B7. |
| E6 | Eine Lastschrift je Posten oder je Zahler? | Je Zahler und Lauf eine (weniger Bankgebühren, ein Rückbuchungsfall); Einzugsposten nennen die enthaltenen Sollposten. |
| E7 | Sequenztyp? | Immer `RCUR`; `FRST` nur, falls R1 es für eine Bank verlangt (Einstellung). |
| E8 | DATEV? | Optional in B6, Format wie Imkerei 3e-iii; ein gemeinsames Paket unter `sdk/` erst, wenn beide stabil sind. |
| E9 | Anschrift/E-Mail aus K4? | Lesen über `core.register.read` erweitern (nur E-Mail für B7, Anschrift nur für Zahler außerhalb EWR), je Feld eigene Zustimmung im Manifest. |
| E10 | Vier-Augen-Prinzip beim Einzug? | Nein im Modul: der Upload braucht die TAN der Bank. Einzugslauf mit frischer Bestätigung und Protokoll; Kassenprüfung über Auswertung. |
| E11 | Mehrere Gläubiger (Abteilungen mit eigenem Konto)? | Nein; ein Gläubiger je Verein. Abteilungskonten später, falls Pilotvereine es brauchen. |
