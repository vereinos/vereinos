# Finanzen F1a-ii: Kategorien mit Vorlagen und Kostenstellen

## Ziel
Der Kassenwart braucht vor dem ersten Buchen (F1b-i) Einnahme- und Ausgabearten mit einem vorgeschlagenen Bereich (ideell, VV, ZB, WGB), sonst muss er jede Buchung selbst einordnen. Danach wählt er eine Vorlage (Sport, Kultur, Förderverein, leer), passt sie an und legt Kostenstellen an (Abteilung oder Vorhaben). Die Kategorien tragen die Merkmale `taxable_turnover` (§ 19 UStG) und `sport_event` (§ 67a AO), die die Ampeln in F1d brauchen. Nur Backend, Modulversion **2026.11.2**.

## Umfang
- **Migration `0002_categories.sql`** (die Nummer ist für diesen Job reserviert): `settings.template TEXT NULL CHECK IN ('SPORT','CULTURE','SUPPORT','EMPTY')`; Tabellen `categories` und `cost_centers` (siehe „Schnittstelle für F1b“); Trigger: `id`, `key` und `direction` einer Kategorie sowie die `id` einer Kostenstelle sind unveränderlich, `DELETE` bricht bei beiden ab (später zeigen Buchungen darauf). Indizes auf `created_by_sub` wie in 0001.
- **Katalog im Code** (`internal/store/templates.go`): eine Liste aller Vorlagen-Kategorien (Schlüssel, Name de/en, Richtung, Bereich, Merkmale) und je Vorlage die Liste der Schlüssel, genau nach „Prüfpunkt R5“. Gleicher Schlüssel bedeutet in jeder Vorlage dasselbe. Die Schlüssel sind fest, weil `vos-ledger.v1` sie als `category_hint` nutzt.
- **API** (JSON, Fehlerform, 64 KiB, Origin und `415` wie in F1a; unbekannte Felder `400 invalid`):
  - `GET /api/categories` (`finanzen.lesen`): nach `direction` (IN, OUT, BOTH), dann `name_de`; Vorgabe nur aktive, `?active=all` alle.
  - `POST /api/categories/template` (`finanzen.einrichten`) `{"template":"SPORT"}`: legt die fehlenden Schlüssel der Vorlage an. Vorhandene Kategorien (auch umbenannte oder deaktivierte) bleiben unverändert, gelöscht wird nichts. Setzt `settings.template` und ist idempotent. Antwort `200 {"template","created":n}`. `EMPTY` legt nichts an. Mehrere Vorlagen nacheinander sind erlaubt, sie ergänzen sich.
  - `POST /api/categories` (`finanzen.einrichten`): `key` (`^[a-z][a-z0-9_]{1,39}$`, doppelt `409 key_exists`), `name_de` (1–60, ohne Steuer- und Formatzeichen), `name_en` (frei, ebenso), `direction` (`IN`, `OUT`, `BOTH`), `default_area` (Pflicht, einer der vier Bereiche), `taxable_turnover`, `sport_event` (bool, Vorgabe false, `true` nur bei `IN`, sonst `400 invalid`), `chart_account` (frei, `^[0-9]{4,8}$`, für einen späteren SKR-Export). Höchstens 200 Kategorien (`409 too_many_categories`). Antwort `201`.
  - `PATCH /api/categories/{id}` (`finanzen.einrichten`): nur `name_de`, `name_en`, `default_area`, `taxable_turnover`, `sport_event`, `chart_account`, `active`. `key` und `direction` ergeben `400 invalid`. Eine Änderung wirkt nur auf künftige Vorschläge, denn der Bereich steht später je Position.
  - `GET /api/cost-centers` (`finanzen.lesen`, nach Name, `?active=all`). `POST /api/cost-centers` und `PATCH /api/cost-centers/{id}` (`finanzen.einrichten`): `name` (1–60, eindeutig ohne Rücksicht auf Groß-/Kleinschreibung, sonst `409 name_exists`), `department_id` (frei, höchstens eine Kostenstelle je Abteilung, sonst `409 department_taken`), `active`. Höchstens 200 Kostenstellen (`409 too_many_cost_centers`).
  - `GET /api/settings` liefert zusätzlich `template` (`null`, solange keine Vorlage gewählt ist).
- **Abteilungen aus dem Kern:** ja. Das Konzept (Begriffe, 3.1) sieht Kostenstellen je Abteilung vor, damit die Jahresübersicht (F1d) und die Teilkassen (F3b) je Abteilung auswerten. Die Berechtigung jetzt zu ergänzen kostet nichts, weil das Modul noch unveröffentlicht ist. Später bräuchte sie bei einem Update eine neue Zustimmung. Manifest: `permissions: ["core.departments.read", "core.roles.read"]`. `internal/coredir` bekommt `DepartmentIDs(ctx)` (`GET /api/v1/module/departments`, behält nur die `id`s und verwirft Namen und Beitragsarten). Gefragt wird nur beim Speichern einer Kostenstelle mit neuem `department_id`. Unbekannte Abteilung ergibt `422 unknown_department`, ein nicht erreichbarer Kern `503 core_unavailable`. Kostenstellen ohne Abteilung (Vorhaben) fragen den Kern nie. `fakecore` liefert Abteilungen.
- **Prüfprotokoll:** neue Aktionen `CATEGORY_CHANGED`, `COST_CENTER_CHANGED` (Details `CREATED`/`UPDATED`/`DEACTIVATED`/`REACTIVATED`) und `TEMPLATE_APPLIED` (Objekt = Vorlage, Detail `CREATED`). Ändert sich nichts, wird nichts geschrieben.
- **Manifest:** `version` 2026.11.2. `right_names` von `finanzen.einrichten` nennt jetzt auch „Kategorien, Kostenstellen“ (de/en).
- **Doku:** `modules/finanzen/README.md` (API, Stand F1a-ii) und `docs/datenschutz/finanzen.md` (neue Einträge, Abschnitt „Prüfpunkt R5“ mit der Liste unten).

## Schnittstelle für F1b (fest)
```
categories   id TEXT PK (UUIDv4), key TEXT UNIQUE, name_de TEXT, name_en TEXT NULL, direction TEXT (IN|OUT|BOTH),
             default_area TEXT NOT NULL (IDEELL|VV|ZB|WGB), taxable_turnover INTEGER 0/1, sport_event INTEGER 0/1,
             chart_account TEXT NULL, active INTEGER 0/1, created_by_sub TEXT NULL, created_at TEXT;
             CHECK (direction = 'IN' OR (taxable_turnover = 0 AND sport_event = 0))
cost_centers id TEXT PK (UUIDv4), name TEXT, department_id TEXT NULL (Kern-ID, kein FK), active INTEGER 0/1,
             created_by_sub TEXT NULL, created_at TEXT
```
`entry_lines.category_id`/`cost_center_id` (F1b-i, Migration 0003) verweisen mit `REFERENCES categories(id)` bzw. `cost_centers(id)` darauf. Store (Paket `store`, Typen `Category`, `CostCenter` mit den Spalten als JSON-Feldern ohne `created_by_sub`):
```go
func (s *Store) Categories(ctx context.Context, all bool) ([]Category, error)
func (s *Store) CostCenters(ctx context.Context, all bool) ([]CostCenter, error)
// In F1b's booking transaction; entryDir is "IN" or "OUT".
func checkCategory(ctx context.Context, q querier, id, entryDir string) (Category, error)
func checkCostCenter(ctx context.Context, q querier, id string) (CostCenter, error)
var ErrUnknownCategory, ErrCategoryInactive, ErrCategoryDirection, ErrUnknownCostCenter, ErrCostCenterInactive error
```
`checkCategory` lässt `BOTH` für beide Richtungen zu. Die API von F1b bildet die Fehler auf `422` mit `unknown_category`, `category_inactive`, `category_direction`, `unknown_cost_center` und `cost_center_inactive` ab.

## Nicht im Umfang
Oberfläche und Einrichtungs-Assistent (F2a), `accounts.default_category_id` (F3a/F2a), Abteilungsliste für die Auswahl in der Oberfläche, Ampeln und Auswertung (F1d), Zuordnung `category_hint` (F8), Löschen von Kategorien oder Kostenstellen, Umsatzsteuerfelder.

## Akzeptanzkriterien
1. Eine F1a-Datenbank mit Konten wird auf 0002 migriert. Danach ist `template` `null` und die Altdaten sind unverändert. `UPDATE` von `key`/`direction` und `DELETE` brechen per Trigger ab (`store_test`).
2. Katalogtest: Sport hat ≤ 20 Kategorien, Kultur ≤ 20, Förderverein ≤ 20 und Leer 0. Alle Schlüssel sind eindeutig und im Katalog. `sport_event` steht nur in Sport. Merkmale gibt es nur bei `IN`. Der Inhalt stimmt Zeile für Zeile mit der Tabelle in „Prüfpunkt R5“ überein (Tabellentest).
3. `POST /api/categories/template` SPORT auf leerer Datenbank legt genau 20 Kategorien an. Ein zweiter Aufruf ergibt `created: 0`. CULTURE danach legt nur die fehlenden an. Eine vorher umbenannte oder deaktivierte Kategorie bleibt unverändert. Ungültige Vorlage `400`, nur `finanzen.lesen` `403`.
4. `POST`/`PATCH /api/categories` prüfen jede Regel aus „Umfang“ mit Tabellentests (Muster, Längen, `409 key_exists`, Merkmal bei `OUT` ergibt `400`, `key`/`direction` im PATCH ergibt `400`, Grenze 200).
5. Kostenstellen: Anlegen ohne Abteilung ruft den Kern nicht auf. Mit Abteilung gibt es drei Fälle über `fakecore`: bekannt `201`, unbekannt `422 unknown_department`, Kern mit `500` `503 core_unavailable`. Zweite Kostenstelle derselben Abteilung `409 department_taken`, doppelter Name `409 name_exists`.
6. `checkCategory`/`checkCostCenter`: Tabellentest für unbekannt, inaktiv, `IN`-Kategorie bei `OUT`, `BOTH` bei beiden und Erfolg.
7. Jede Änderung schreibt genau eine Zeile `audit_log` mit den neuen Aktionen, eine Änderung ohne Wirkung keine. `detail` enthält keine Namen.
8. `/vos/export` nennt Kategorien und Kostenstellen, die das Konto angelegt hat (nur `id`, `key` bzw. `id`). `/vos/erase` leert `created_by_sub`. `/vos/records` enthält `categories_created_by`, `cost_centers_created_by` und `department_directory` (nur im Speicher).
9. Das Manifest hat Version 2026.11.2 und `core.departments.read`, und `vos module validate` ist grün. `GET /api/settings` liefert `template`.
10. README und `docs/datenschutz/finanzen.md` sind ergänzt, dazu kommt der Abschnitt „Prüfpunkt R5“ mit der Tabelle unten. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
Kategorien und Kostenstellen gehören dem Verein und haben keinen Personenbezug. Personenbezogen ist nur `created_by_sub` (pseudonym, lit. f, so lange wie die Zeile oder bis `/vos/erase`). Kostenstellen-Namen enthalten keine Personen; ein Hinweis im README sagt „Vorhaben, keine Personen“. Abteilungs-IDs kommen live aus dem Kern, Namen werden nie gespeichert oder geloggt. Logs enthalten keine Namen, Schlüssel oder IDs. Schreiben nur mit `finanzen.einrichten`, Lesen mit `finanzen.lesen`. Kategorien und Kostenstellen werden nie gelöscht, nur deaktiviert; Frist wie das Kassenbuch. Modulgrenze: nur der Rückweg `/api/v1/module/departments`.

## Prüfpunkt R5 (Mensch hakt vor dem Merge ab; fachliche Annahmen, nicht geprüft)
Spalten: R = Richtung, U = `taxable_turnover` (Umsatz für § 19 UStG, ohne steuerfreie Umsätze nach § 4 Nr. 12, 22), S = `sport_event` (§ 67a AO), Vorlagen Sp/Ku/Fö.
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

Summe: Sport 20, Kultur 20, Förderverein 12 Kategorien; Leer 0. Namen auf Englisch legt der Katalog im Code fest.
- [ ] R5-a Vorgabe-Bereiche: Sponsoring passiv VV, Werbung WGB, Eintritt Sport ZB, Theke und Feste WGB, Auftritte WGB, Vermietung VV.
- [ ] R5-b `sport_event` nur für Eintritt, Startgelder und Sportkurse; Speisen, Getränke und Werbung nicht (§ 67a Abs. 1 S. 2 AO).
- [ ] R5-c `taxable_turnover` wie in Spalte U: ohne Beiträge, Spenden, Zuschüsse, Zinsen, Vermietung (§ 4 Nr. 12 UStG) und Teilnehmergebühren und Kurse (§ 4 Nr. 22 UStG). Endgültig prüft R10 in F1d.
- [ ] R5-d Der Bereich bleibt je Position Pflicht, auch unter der Grenze des § 64 Abs. 3 S. 2 AO (E8). Der Vorgabe-Bereich ist nur ein Vorschlag.

## Vorbild
OpenJVerein: Buchungsarten mit Art (Einnahme/Ausgabe/Umbuchung), Steuer- und Buchungsklasse sowie „Projekte“ als freie Kostenstellen. Übernommen haben wir die feste Art je Buchungsart, Projekte als Kostenstelle und eine mitgelieferte Grundliste.

## Später
`accounts.default_category_id` (F3a), Abteilungsauswahl in der Oberfläche und eine Route dafür (F2a), Zuordnung `category_hint` → Kategorie (F8), Budget je Kategorie und Kostenstelle (F5).
