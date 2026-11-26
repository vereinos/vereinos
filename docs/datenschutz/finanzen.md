# Verarbeitungsverzeichnis: Vereinskasse (Modul `finanzen`)

**Zweck:** das Kassenbuch des Vereins als Einnahmen-Überschuss-Rechnung führen (§ 63 Abs. 3 AO): Konten, Geschäftsjahre, Anfangsbestände, später Buchungen, Kassenzählungen, Kontoabgleich, Jahresabschluss und Kassenprüfung. Siehe [Konzept](../konzept-finanzen.md) und [Modul Vereinskasse](../../modules/finanzen/README.md). Stand: **F1b-ii** (Gerüst, Einstellungen, Geschäftsjahre, Konten mit Anfangsbestand, Kategorien mit Vorlagen, Kostenstellen, Buchungen mit Belegnummer, Storno und Hash-Kette, Entwürfe, Nachbuchung, Restore-Sperre mit Nummern-Untergrenzen, täglicher Fristlauf und Monatsanker, Pflicht-Endpunkte; Oberfläche für Kassenbuch, Buchen, Storno und Entwürfe, F2a-i). Die Oberfläche speichert nichts auf dem Gerät: Der Service Worker hält nur die Shell, Buchungstexte stehen nie in Adressen. Die [Verfahrensdokumentation](../finanzen-verfahren.md) beschreibt das Buchen.

**Betroffene:** Konten, die Einstellungen speichern, Geschäftsjahre eröffnen, Konten, Kategorien oder Kostenstellen anlegen oder ändern, Anfangsbestände setzen, buchen, stornieren, Entwürfe speichern oder eine Wiederherstellung bestätigen (Kassenwart), und Personen, die in Buchungstexten genannt sind (Mitglieder, Lieferanten, Spender).

**Datenarten:** Konten (Kürzel, Name, Art, Kassenmodus, Vorgabe-Bereich), die letzten vier Ziffern der IBAN, Geschäftsjahre, Bestände, Kategorien (Schlüssel, Namen, Richtung, Vorgabe-Bereich, Merkmale, Sachkonto) und Kostenstellen (Name eines Vorhabens, Kennung einer Abteilung des Kerns) gehören dem Verein und haben keinen Personenbezug. Kostenstellen benennen Vorhaben, keine Personen. Personenbezogen sind die pseudonymen Kennungen der Konten (`sub`) in `updated_by_sub`, `opened_by_sub`, `created_by_sub`, `set_by_sub` und `audit_log` (Art. 6 Abs. 1 lit. f DSGVO, Nachvollziehbarkeit) sowie Buchungen: Buchungstexte können Namen enthalten, und `entries.created_by_sub` nennt das buchende Konto (Art. 6 Abs. 1 lit. c DSGVO, Teil der Aufzeichnung). Die README und die Verfahrensdokumentation empfehlen, Namen nur aufzunehmen, wenn sie nötig sind. Das Modul speichert **keine Namen, keine vollständige IBAN und keine Mitgliedsdaten**. Das Rollenverzeichnis des Kerns (`core.roles.read`) liest es nur, um beim Speichern die Rolle für Benachrichtigungen zu prüfen; die Abteilungen (`core.departments.read`) nur, wenn eine Kostenstelle eine neue Abteilung bekommt oder jemand mit `finanzen.einrichten` sie zur Auswahl öffnet. Es behält davon nur die Kennung der gewählten Abteilung und loggt nichts davon.

| Eintrag in `/vos/records` | Daten | Zweck, Rechtsgrundlage | Frist | Empfänger |
| --- | --- | --- | --- | --- |
| `settings_updated_by` | pseudonyme Kennung des Kontos, das die Einstellungen zuletzt gespeichert hat, Zeitpunkt | Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | bis ein anderes Konto speichert oder der Kern das Konto löscht (`/vos/erase`, das Feld wird geleert) | Konten mit `finanzen.lesen` |
| `fiscal_years_opened_by` | pseudonyme Kennung des Kontos, das ein Geschäftsjahr eröffnet hat, Zeitpunkt | Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | so lange wie das Geschäftsjahr oder bis der Kern das Konto löscht (das Feld wird geleert) | Konten mit `finanzen.lesen` |
| `accounts_created_by` | pseudonyme Kennung des Kontos, das ein Kassen- oder Bankkonto angelegt hat, Zeitpunkt | Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | so lange wie das Kassen- oder Bankkonto oder bis der Kern das Konto löscht (das Feld wird geleert) | Konten mit `finanzen.lesen` |
| `opening_balances_set_by` | pseudonyme Kennung des Kontos, das einen Anfangsbestand gesetzt hat, Zeitpunkt | Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | bis ein anderes Konto den Anfangsbestand setzt oder der Kern das Konto löscht (das Feld wird geleert) | Konten mit `finanzen.lesen` |
| `categories_created_by` | pseudonyme Kennung des Kontos, das eine Kategorie angelegt hat (auch über eine Vorlage), Zeitpunkt | Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | so lange wie die Kategorie (Kategorien werden nie gelöscht, nur deaktiviert; Frist wie das Kassenbuch) oder bis der Kern das Konto löscht (das Feld wird geleert) | Konten mit `finanzen.lesen` |
| `cost_centers_created_by` | pseudonyme Kennung des Kontos, das eine Kostenstelle angelegt hat, Zeitpunkt | Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | so lange wie die Kostenstelle (nie gelöscht, nur deaktiviert) oder bis der Kern das Konto löscht (das Feld wird geleert) | Konten mit `finanzen.lesen` |
| `audit_log` | Prüfprotokoll: Zeitpunkt, pseudonyme Kennung des Kontos (`sub`), Aktion (`SETTINGS_CHANGED`, `YEAR_OPENED`, `ACCOUNT_CHANGED`, `OPENING_SET`, `CATEGORY_CHANGED`, `COST_CENTER_CHANGED`, `TEMPLATE_APPLIED`, `ENTRY_BOOKED`, `ENTRY_REVERSED`, `RESTORE_ACK`, `RECORDS_PURGED`, `ANCHOR_SENT`), Kennung des Objekts (bei `TEMPLATE_APPLIED` die Vorlage, bei Buchungen die Kennung der Buchung, beim Fristlauf das Jahr, beim Monatsanker der Monat), Art der Änderung (`CREATED`, `UPDATED`, `DEACTIVATED`, `REACTIVATED`; bei Buchungen `MANUAL`, `IMPORT`, `REVERSED`; sonst `CONFIRMED`, `DELETED`, `SENT`); Fristlauf und Monatsanker ohne `sub` – **keine Texte, Beträge oder Namen** | Kassenprüfung, Teil der Verfahrensdokumentation; Art. 6 Abs. 1 lit. f DSGVO | **10 Jahre** (`audit_log`) nach dem Eintrag, taggenau; die Datenbank verhindert jede Änderung und ein früheres Löschen (Trigger). Löscht der Kern das Konto, bleibt `sub` bis dahin (`retained` nennt `audit_log`) | Konten mit `finanzen.lesen`; das Finanzamt auf Anforderung |
| `role_directory` | Kennungen der Rollen des Vereins; Namen und Kennungen der Inhaber kommen mit der Antwort des Kerns und werden sofort verworfen | Prüfen, ob `notify_role` eine Rolle des Vereins ist; Art. 6 Abs. 1 lit. f DSGVO | **nur im Arbeitsspeicher**, nur während der Anfrage | niemand |
| `department_directory` | Kennungen und Namen der Abteilungen des Vereins (keine Personendaten); die Namen gehen nur in der Antwort von `GET /api/departments` an die Oberfläche, Schlüssel und Beitragsarten werden sofort verworfen | Prüfen, ob die Abteilung einer Kostenstelle besteht, nur beim Speichern einer neuen Abteilung, und die Abteilungen zur Auswahl anbieten (nur mit `finanzen.einrichten`); Art. 6 Abs. 1 lit. f DSGVO | **nur im Arbeitsspeicher**, nur während der Anfrage; gespeichert bleibt nur die Kennung der gewählten Abteilung in `cost_centers` | niemand |
| `entries` | Buchungen (`entries`) mit Positionen (`entry_lines`): Betrag, Tag, Buchungstext (kann Namen enthalten), Bereich, Kategorie, Kostenstelle, Belegnummer, buchendes Konto (`created_by_sub`) | Aufzeichnungspflicht (§ 63 Abs. 3, § 147 AO); Art. 6 Abs. 1 lit. c DSGVO | bis 31.12. des Geschäftsjahres + **10 Jahre** ab Ende des Geschäftsjahres (Buchung 2026 → 31.12.2036; Entscheidung E4); vorher verhindert die Datenbank jedes Ändern und Löschen (Trigger). Löscht der Kern das Konto, bleiben Buchung und `created_by_sub` (`retained` nennt `entries`) | Konten mit `finanzen.lesen`; das Finanzamt auf Anforderung; die Mitgliederversammlung erhält nur den Kassenbericht ohne Personen |
| `cash_counts` | ab F3a: Kassenzählung mit Stückelung, zählendem Konto und Zeuge | Kassenführung; Art. 6 Abs. 1 lit. c DSGVO | wie `entries` | wie `entries` |
| `audits` | ab F4a/F4b: Jahresabschluss und Prüfvermerk mit Namen und Unterschriften der Prüfer | Nachweis gegenüber der Mitgliederversammlung; Art. 6 Abs. 1 lit. f DSGVO | wie `entries` | wie `entries` |
| `ledger_inbox` | ab F8: Buchungsvorschläge der Nebenbücher mit pseudonymer Kennung | Aufzeichnung der Geldbewegung; Art. 6 Abs. 1 lit. c DSGVO | wie `entries`; ein ignorierter Eintrag **1 Jahr** nach der Entscheidung | Konten mit `finanzen.lesen` |
| `bank_lines` | ab F7a: Name des Gegenübers, IBAN-Ende, Verwendungszweck (verschlüsselt); Betrag und Tag | Kontoabgleich; Art. 6 Abs. 1 lit. c DSGVO | Name, IBAN-Ende und Verwendungszweck **90 Tage** nach Erledigung geleert, spätestens **12 Monate** nach dem Import; Betrag und Tag wie `entries` | Konten mit `finanzen.buchen` und den übrigen Kassenrechten |
| `approvals` | ab F4d: Freigaben nach dem Vier-Augen-Prinzip (anfragendes und bestätigendes Konto) | Rechteprüfung; Art. 6 Abs. 1 lit. f DSGVO | **1 Jahr** nach der Anfrage, taggenau | Konten mit `finanzen.lesen` |
| `drafts` | Entwürfe von Buchungen: Konto, Inhalt in der Form einer Buchung (Buchungstext kann Namen enthalten, Beträge), erstellendes Konto (`created_by_sub`), Zeitpunkte; kein Prüfprotokoll, weil sie keine Aufzeichnung sind | Erfassung vor dem Buchen, zeitgerechte und vollständige Aufzeichnung; Art. 6 Abs. 1 lit. c und f DSGVO | Barkasse bis zum Ende des Tages, sonst **10 Tage** nach dem Speichern; danach für jede Route `404` und vom täglichen Fristlauf gelöscht; beim Buchen aus dem Entwurf, von Hand oder bei `/vos/erase` des Kontos gelöscht | Konten mit `finanzen.buchen` |
| `number_floors` | Untergrenzen der Belegnummern je Konto und Jahr nach einer Wiederherstellung: Untergrenze, vorherige nächste Nummer, Zeitpunkt der Daten, bestätigendes Konto (`set_by_sub`), Zeitpunkt | Lücken nach einer Wiederherstellung erklären, Nachvollziehbarkeit; Art. 6 Abs. 1 lit. f DSGVO | wie `entries` (31.12. des Jahres + **10 Jahre**); vorher per Trigger unveränderlich, nur `set_by_sub` darf geleert werden (`/vos/erase`) | Konten mit `finanzen.lesen`; das Finanzamt auf Anforderung |

**Empfänger außerhalb des Vereins:** das Finanzamt, nur auf Anforderung (etwa bei einer Außenprüfung). Die Mitgliederversammlung erhält den Kassenbericht ohne Personen. Keine Übermittlung in Drittländer.

**Maßnahmen:** Das Modul läuft ohne Internetzugang (`egress: false`), read-only und ohne Root-Rechte. Das Prüfprotokoll `audit_log`, Buchungen und Positionen sind per Trigger unveränderlich und vor Ablauf der Frist nicht löschbar; Konten und Geschäftsjahre werden nie gelöscht. Eine Hash-Kette je Geschäftsjahr über alle Buchungen samt Positionen macht Änderungen an der Datei sichtbar (`GET /api/years/{year}/chain`); `created_by_sub` steht nicht in der Kette, damit eine spätere Entscheidung zur Löschung die Kette nicht bricht. Mit `data_key: true` schreibt das Modul beim ersten Start mit Schlüssel einen Prüfwert (`key_check`) und meldet in `GET /api/settings`, ob der Datenschlüssel des Kerns ([sdk/datenschluessel.md](../../sdk/datenschluessel.md)) derselbe ist (`key_state`: `ok`, `key_unavailable`, `key_changed`) und ob die Daten nach der letzten Bestätigung aus einem Backup zurückgespielt wurden (`restore_pending`). Kontoauszugsfelder werden ab F7a verschlüsselt. Ist die Markierung neuer als die letzte Bestätigung oder unlesbar (fail-closed), lehnt das Modul Buchen, Storno und Buchen aus Entwurf mit `409 restore_unconfirmed` ab, bis ein Konto mit `finanzen.abschliessen` mit `confirm` die nächsten Belegnummern je Konto und Jahr bestätigt (`number_floors`). Ein täglicher Fristlauf löscht Entwürfe, Buchungen samt Positionen (ganzes Jahr), Untergrenzen und Zeilen des Prüfprotokolls erst nach Ablauf ihrer Frist; die Trigger bleiben die zweite Linie. Einmal im Monat geht ein **Monatsanker** an die Benachrichtigungsrolle (`finanzen.anchor`, `core.notifications.send`): je Jahr Anzahl der Buchungen und Kopf der Hash-Kette, keine Personen, Schlüssel `finanzen-anchor-<Monat>` ohne Personendaten; der Kern bewahrt ihn 90 Tage auf.

**Auskunft und Löschung:** `/vos/export` nennt einem Konto, wann es die Einstellungen zuletzt gespeichert hat, die Geschäftsjahre, die es eröffnet hat, die Konten, die es angelegt hat (Kennung, Kürzel), die Anfangsbestände, die es gesetzt hat (ohne Betrag), die Kategorien (Kennung, Schlüssel) und Kostenstellen (Kennung), die es angelegt hat, die Buchungen, die es gebucht hat (Kennung, Belegnummer; ohne Text und Betrag), seine offenen Entwürfe (Kennung, Zeitpunkt; ohne Inhalt), die Untergrenzen, die es gesetzt hat, und seine Zeilen in `audit_log`. `/vos/erase` löscht die Entwürfe des Kontos und leert alle `*_by_sub`-Spalten außerhalb von `audit_log` und `entries` (auch `number_floors.set_by_sub`); `audit_log.sub` bleibt bis zum Ende der Frist, Buchungen bleiben unverändert als Aufzeichnung nach § 147 AO (Art. 17 Abs. 3 lit. b DSGVO; `retained` nennt `audit_log` und `entries`). Eine Suche im Buchungstext für die Auskunft über genannte Personen kommt später. Mitglieder (`subject_kind=member`) haben keine Daten im Modul.

**Logs:** nur Methode, Routenmuster, Status, Dauer und Anzahlen – keine Kennungen, Rollennamen, Kontonamen, Namen oder Schlüssel von Kategorien, Kostenstellen oder Abteilungen, Buchungs- oder Entwurfstexte, Belegnummern, Beträge, Hashes oder IBAN-Ziffern.

## Prüfpunkt R1

Ein Mensch hakt ihn vor dem Merge von F1a ab (Konzept, Abschnitt 8). Die Tabellentests stehen in `modules/finanzen/internal/api` (`years_test.go`, `accounts_test.go`) und `modules/finanzen/internal/retention`.

- [ ] **R1-a:** Das Geschäftsjahr ist das Kalenderjahr (E9). Das erste Jahr liegt zwischen 2000 und dem laufenden Jahr. Jedes weitere ist genau `MAX(year)+1` und höchstens laufendes Jahr + 1 (sonst `400 invalid`, Lücke oder Jahr vor dem ersten `409 year_not_next`, doppelt `409 year_exists`). Jahre werden nie gelöscht. „Heute“ ist das Datum in Europe/Berlin.
- [ ] **R1-b:** Es werden genau vier Bereiche erfasst: `IDEELL`, `VV`, `ZB`, `WGB`. Andere Werte ergeben `400 invalid`. Der Vorgabe-Bereich ist nur ein Vorschlag; Pflicht wird der Bereich je Position mit F1b-i (E8).
- [ ] **R1-c:** Ein Konto ist `BANK` oder `CASH`. Eine Barkasse hat immer einen Modus (`LEDGER` oder `OPEN_TILL`). `code` (`^[A-Z][A-Z0-9]{0,4}$`, Präfix der Belegnummer) und `kind` sind nach der Anlage unveränderlich. Konten werden nie gelöscht, nur deaktiviert. Höchstens 50 Konten. `iban_last4` gibt es nur bei `BANK`.
- [ ] **R1-d:** Der Anfangsbestand gilt je Konto und offenem Jahr zum 1.1. (Bestand laut Kontoauszug bzw. Zählung vom 31.12.). Eine Barkasse darf nicht negativ sein, ein Girokonto schon. |Betrag| ≤ 100.000.000.000 Cent. Jede Änderung schreibt `OPENING_SET`; derselbe Betrag noch einmal ändert nichts.
- [ ] **R1-e:** Aufgezeichnet wird als Einnahmen-Überschuss-Rechnung, ohne Bilanz und ohne USt-Felder (Kleinunternehmer, `small_business` Vorgabe ja). Die README nennt § 63 Abs. 3 AO und den Hinweis auf § 141 AO.
- [ ] **R1-f:** Die Aufbewahrung beträgt einheitlich 10 Jahre ab Jahresende (E4): Buchungen, Zählungen, Abschluss und Prüfvermerk bis 31.12. des Geschäftsjahres + **10 Jahre** ab Ende des Geschäftsjahres; `audit_log` **10 Jahre** ab Eintrag, taggenau (2028-02-29 → 2038-02-28). Die Werte stehen nur als Konstante in `internal/retention`; `retain_until` ist inklusiv, der Fristlauf (F1b-ii) löscht erst, wenn `retain_until` < heute.

## Prüfpunkt R5

Ein Mensch hakt ihn vor dem Merge von F1a-ii ab. Es sind fachliche Annahmen, nicht geprüft. Die Tabelle ist der Katalog in `modules/finanzen/internal/store/templates.go`; `TestCatalog` vergleicht beide Zeile für Zeile. Die englischen Namen legt der Katalog fest.

Spalten: R = Richtung, U = `taxable_turnover` (Umsatz für § 19 UStG, ohne steuerfreie Umsätze nach § 4 Nr. 12, 22), S = `sport_event` (§ 67a AO), Vorlagen Sp (`SPORT`), Ku (`CULTURE`), Fö (`SUPPORT`).

| key | Name | R | Bereich | U | S | Sp | Ku | Fö |
|---|---|---|---|---|---|---|---|---|
| membership_fees | Mitgliedsbeiträge, Aufnahmegebühren | IN | IDEELL | | | x | x | x |
| donations | Spenden | IN | IDEELL | | | x | x | x |
| grants | Zuschüsse (Stadt, Land, Verbände) | IN | IDEELL | | | x | x | |
| interest | Zinsen | IN | VV | | | x | x | x |
| rental_income | Vermietung, Verpachtung | IN | VV | | | x | x | |
| sponsoring_passive | Sponsoring ohne Werbeleistung (Namensnennung) | IN | VV | x | | x | | x |
| advertising | Werbung (Bande, Trikot, Programmheft) | IN | WGB | x | | x | x | |
| sport_admission | Eintritt Sportveranstaltungen | IN | ZB | x | x | x | | |
| entry_fees | Startgelder, Teilnehmergebühren | IN | ZB | | x | x | | |
| course_fees | Sportkurse (auch Nichtmitglieder) | IN | ZB | | x | x | | |
| music_lessons | Unterricht, Kurse | IN | ZB | | | | x | |
| event_admission | Eintritt Konzerte, Aufführungen | IN | ZB | x | | | x | |
| performance_fees | Auftritte bei fremden Veranstaltungen | IN | WGB | x | | | x | |
| bar_sales | Theke, Speisen, Getränke | IN | WGB | x | | x | x | |
| festival_income | Feste, Basare (Eintritt, Verkauf) | IN | WGB | x | | x | x | x |
| trainer_fees | Übungsleiter, Trainer, Dirigent | OUT | IDEELL | | | x | x | |
| equipment | Sportbetrieb bzw. Noten, Instrumente, Geräte | OUT | IDEELL | | | x | x | |
| association_fees | Verbandsbeiträge | OUT | IDEELL | | | x | x | |
| event_costs | Veranstaltungskosten (Saalmiete, GEMA) | OUT | ZB | | | | x | |
| forwarding | Weiterleitung an die geförderte Einrichtung (§ 58 Nr. 1 AO) | OUT | IDEELL | | | | | x |
| projects | Projekte, Anschaffungen für den Förderzweck | OUT | IDEELL | | | | | x |
| purchases | Einkauf Theke und Feste | OUT | WGB | | | x | x | x |
| insurance | Versicherungen | OUT | IDEELL | | | x | x | x |
| bank_fees | Kontoführung, Bankgebühren | OUT | IDEELL | | | x | x | x |
| other_expenses | Verwaltung, Sonstiges | OUT | IDEELL | | | x | x | x |
| cash_difference | Kassendifferenz | BOTH | IDEELL | | | x | x | x |

Summe: Sport 20, Kultur 20, Förderverein 12 Kategorien; Leer (`EMPTY`) 0.

- [ ] **R5-a:** Vorgabe-Bereiche: Sponsoring passiv VV, Werbung WGB, Eintritt Sport ZB, Theke und Feste WGB, Auftritte WGB, Vermietung VV.
- [ ] **R5-b:** `sport_event` nur für Eintritt, Startgelder und Sportkurse; Speisen, Getränke und Werbung nicht (§ 67a Abs. 1 S. 2 AO).
- [ ] **R5-c:** `taxable_turnover` wie in Spalte U: ohne Beiträge, Spenden, Zuschüsse, Zinsen, Vermietung (§ 4 Nr. 12 UStG) und Teilnehmergebühren und Kurse (§ 4 Nr. 22 UStG). Endgültig prüft R10 in F1d.
- [ ] **R5-d:** Der Bereich bleibt je Position Pflicht, auch unter der Grenze des § 64 Abs. 3 S. 2 AO (E8). Der Vorgabe-Bereich ist nur ein Vorschlag.

## Prüfpunkte R2, R4, R14

Ein Mensch hakt sie vor dem Merge von F1b-i ab (Konzept, Abschnitt 8); fachliche Annahmen, nicht geprüft. Die Tests stehen in `modules/finanzen/internal/store` (`entries_test.go`) und `modules/finanzen/internal/api` (`entries_test.go`); das Verfahren beschreibt [docs/finanzen-verfahren.md](../finanzen-verfahren.md).

- [ ] **R2-a:** Buchungen und Positionen werden bis 31.12. des Geschäftsjahres + 10 Jahre aufbewahrt (E4: Kassenbuch = Aufzeichnung, § 147 Abs. 3 AO). Die 8 Jahre für Buchungsbelege (BEG IV) betreffen nur Papierbelege beim Verein, weil VereinOS keine Belegdateien speichert (E12).
- [ ] **R2-b:** Vor `retain_until` ist kein Löschen möglich (Trigger). Gelöscht wird erst im Fristlauf F1b-ii.
- [ ] **R4-a:** Unveränderbarkeit: Es gibt kein Ändern und kein Löschen, Korrektur nur als Storno mit eigener Nummer und Grund. Das Original bleibt sichtbar.
- [ ] **R4-b:** Belegnummern sind lückenlos je Konto und Jahr (`K1-2026-0001`), Nummern werden nie wiederverwendet, und der Papierbeleg trägt dieselbe Nummer.
- [ ] **R4-c:** Die Hash-Kette je Jahr umfasst alle Buchungen samt Positionen. Die Verfahrensdoku nennt ehrlich die Grenze bei Schreibzugriff auf die Datei; der Anker außerhalb kommt mit F1b-ii.
- [ ] **R4-d:** Keine Buchung in ein abgeschlossenes Jahr (`409 year_closed`) und keine Buchung mit einem Datum in der Zukunft.
- [ ] **R4-e:** Die Verfahrensdoku beschreibt die Zeitgerechtigkeit (bar täglich, unbar binnen 10 Tagen, spätestens bis Ende des Folgemonats). Die Durchsetzung kommt mit F1b-ii.
- [ ] **R4-f:** Gliederung und Inhalt von `docs/finanzen-verfahren.md` genügen als Grundfassung (GoBD Rz. 151 ff.).
- [ ] **R14-a:** Die Verfahrensdoku sagt: Der Kontoauszug ist Buchungsbeleg und bleibt beim Verein. Elektronisch empfangene Rechnungen werden im Ursprungsformat außerhalb von VereinOS revisionssicher abgelegt; der Buchungstext bzw. die Belegnummer verweist darauf.

## Prüfpunkte R2-c, R4-g bis R4-i

Ein Mensch hakt sie vor dem Merge von F1b-ii ab; fachliche Annahmen, nicht geprüft. Die Tests stehen in `modules/finanzen/internal/store` (`f1b2_test.go`), `modules/finanzen/internal/api` (`f1b2_test.go`) und `modules/finanzen/internal/daily`.

- [ ] **R4-g:** Fristen für Entwürfe und Nachbuchung: Ein Entwurf einer Barkasse gilt bis zum Ende des Tages, sonst 10 Tage (Erinnerung ab Tag 3). Eine Buchung ist Nachbuchung (`late`), wenn sie bei einer Barkasse mehr als 1 Tag, unbar mehr als 10 Tage nach dem Buchungstag geschrieben wird (Tag in Europe/Berlin); Importe sind ausgenommen.
- [ ] **R4-h:** Eine Barkasse ist an keinem Tag negativ, auch nicht durch eine rückdatierte Ausgabe (`409 cash_negative` mit dem ersten Tag). Ein Girokonto darf negativ werden. Der Anfangsbestand ist gesperrt, sobald im Jahr auf dem Konto gebucht wurde (`409 opening_locked`).
- [ ] **R4-i:** Der Monatsanker liegt außerhalb der Datei (Benachrichtigung an die Rolle, 90 Tage beim Kern). Er hilft nur, wenn jemand ihn liest und mit der Prüfseite vergleicht (F4b); gegen eine Änderung vor dem ersten Anker und gegen den Verlust der Benachrichtigungen schützt er nicht.
- [ ] **R2-c:** Gelöscht wird erst, wenn der 31.12. des Geschäftsjahres + 10 Jahre vorbei ist, und dann das ganze Jahr in einer Transaktion (Positionen zuerst, eine Zeile `RECORDS_PURGED`); das Geschäftsjahr selbst bleibt.
