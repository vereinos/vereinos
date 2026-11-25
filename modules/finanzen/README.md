# Modul Vereinskasse (`finanzen`)

Das Kassenbuch des Vereins nach dem [Konzept](../../docs/konzept-finanzen.md). Stand: **F1a-ii**, noch ohne Oberfläche – Einstellungen, Geschäftsjahre, Konten (Girokonto, Barkasse mit Modus) mit Vorgabe-Bereich und Anfangsbestand zum 1.1., Kategorien mit Vorlagen, Kostenstellen, die Fristen aller späteren Daten und die Pflicht-Endpunkte. Buchungen kommen mit F1b-i, die Oberfläche mit F2a. Datenschutz: [Verarbeitungsverzeichnis](../../docs/datenschutz/finanzen.md).

Noch nicht freigegeben: `finanzen` steht in `packaging/unreleased-modules`, kommt also nicht in den Katalog und bekommt bei `scripts/release` kein Image.

## Rechtsrahmen

Das Modul zeichnet Einnahmen und Ausgaben als **Einnahmen-Überschuss-Rechnung** auf, getrennt nach den vier Bereichen (ideeller Bereich `IDEELL`, Vermögensverwaltung `VV`, Zweckbetrieb `ZB`, wirtschaftlicher Geschäftsbetrieb `WGB`) – die ordnungsmäßigen Aufzeichnungen nach § 63 Abs. 3 AO. Es kennt keine Bilanz und keine Umsatzsteuerfelder; die Einstellung `small_business` (Kleinunternehmer nach § 19 UStG) steht deshalb auf ja. Hinweis: Buchführungspflicht nach § 141 AO erst über dessen Grenzen – Steuerberatung fragen. Diese Annahmen prüft ein Mensch (Prüfpunkt R1 im [Verarbeitungsverzeichnis](../../docs/datenschutz/finanzen.md#prüfpunkt-r1)).

## Rechte

| Recht | Darf | Rollenvorschlag |
| --- | --- | --- |
| `finanzen.lesen` | Einstellungen, Geschäftsjahre, Konten, Anfangsbestände, Kategorien und Kostenstellen ansehen | Kassenwart, Kassenprüfer, Vorstand |
| `finanzen.buchen` | ab F1b-i: buchen, stornieren, zählen | Kassenwart |
| `finanzen.bestaetigen` | ab F1b-ii: Freigaben als zweite Person bestätigen | Vorstand |
| `finanzen.abschliessen` | ab F4a: Jahresabschluss, Haushalt, Restore bestätigen | Kassenwart |
| `finanzen.pruefen` | ab F4b: Prüfseite, Prüfvermerk | Kassenprüfer |
| `finanzen.einrichten` | Einstellungen speichern, Geschäftsjahre eröffnen, Konten anlegen und ändern, Anfangsbestände setzen, Kategorien und Kostenstellen anlegen und ändern, Vorlagen anwenden | Kassenwart |

Alle setzen `finanzen.lesen` voraus. Die Rechte kommen nur aus dem ID-Token des Kerns; Gast-Rechte gibt es nicht. `finanzen.teilkasse` kommt mit F3b. Das Modul braucht `core.roles.read` (Rolle für Benachrichtigungen prüfen) und `core.departments.read` (Abteilung einer Kostenstelle prüfen); weitere Kern-Berechtigungen kommen mit den Jobs, die sie nutzen.

## API

JSON, Fehler als `{"error":"<code>"}`, Body höchstens 64 KiB (`413 too_large`), schreibende Anfragen nur mit dem `Origin` des Moduls (`403`) und als `application/json` (`415`). Ohne Sitzung `401`, ohne Recht `403`. Unbekannte Felder ergeben `400 invalid`.

- `GET /api/settings` (`finanzen.lesen`): `notify_role` (Vorgabe `vorstand`), `small_business` (Vorgabe `true`), `template` (zuletzt angewandte Vorlage der Kategorien, `null` vor der ersten), `created_at`, `updated_at`; dazu `key_state` (`ok`, `key_unavailable`, `key_changed`) und `restore_pending` (die Daten wurden nach der letzten Bestätigung aus einem Backup zurückgespielt; bestätigt wird ab F1b-ii).
- `PUT /api/settings` (`finanzen.einrichten`): `small_business` (Pflicht), `notify_role` (Kennung einer Rolle, `null` = `vorstand`). Eine `notify_role` prüft das Modul gegen das Rollenverzeichnis des Kerns: unbekannt `422 unknown_role`, Kern nicht erreichbar `503 core_unavailable`. Schreibt `SETTINGS_CHANGED`.
- `GET /api/years` (`finanzen.lesen`): alle Geschäftsjahre, ältestes zuerst: `year`, `state` (`OPEN`), `opened_at`.
- `POST /api/years` (`finanzen.einrichten`) `{"year": 2026}`: das Geschäftsjahr ist das Kalenderjahr. Das erste liegt zwischen 2000 und dem laufenden Jahr, jedes weitere ist genau das nächste und höchstens laufendes Jahr + 1 (sonst `400 invalid`; Lücke `409 year_not_next`; doppelt `409 year_exists`). „Heute“ ist der Tag in Europe/Berlin. Jahre werden nie gelöscht. Antwort `201`, schreibt `YEAR_OPENED`.
- `GET /api/accounts?year=2026` (`finanzen.lesen`): `{"year", "accounts"}`, die Konten nach Kürzel mit `id`, `code`, `name`, `kind`, `cash_mode`, `default_area`, `iban_last4`, `active`, `created_at` und `opening_cents` (Anfangsbestand in Cent zum 1.1. des Jahres, `null` ohne). Ohne `year` sind `year` und alle `opening_cents` `null`; ein Jahr, das kein Geschäftsjahr ist, ergibt `404 year_not_found`.
- `POST /api/accounts` (`finanzen.einrichten`): `code` (`^[A-Z][A-Z0-9]{0,4}$`, Präfix der Belegnummer), `name` (1–60 Zeichen, ohne Steuer- und Formatzeichen), `kind` (`BANK` oder `CASH`), `cash_mode` (bei `CASH` Pflicht: `LEDGER` Einzelaufzeichnung oder `OPEN_TILL` offene Ladenkasse; bei `BANK` nicht erlaubt), `default_area` (frei: `IDEELL`, `VV`, `ZB`, `WGB`; nur ein Vorschlag für Buchungen), `iban_last4` (frei, vier Ziffern, nur bei `BANK`). Doppeltes Kürzel `409 code_exists`, ab dem 51. Konto `409 too_many_accounts`. Antwort `201`, schreibt `ACCOUNT_CHANGED`/`CREATED`.
- `PATCH /api/accounts/{id}` (`finanzen.einrichten`): ändert nur `name`, `default_area`, `cash_mode`, `iban_last4` und `active`; `null` leert ein freies Feld. `code` und `kind` sind unveränderlich (`400 invalid`), Konten werden nie gelöscht, nur deaktiviert. Schreibt `ACCOUNT_CHANGED` mit `UPDATED`, `DEACTIVATED` oder `REACTIVATED`; ändert sich nichts, schreibt es nichts.
- `PUT /api/accounts/{id}/opening/{year}` (`finanzen.einrichten`) `{"amount_cents": 123456}`: Anfangsbestand zum 1.1. eines offenen Jahres, also der Bestand laut Kontoauszug bzw. Zählung vom 31.12. Eine Barkasse darf nicht negativ sein, ein Girokonto schon; |Betrag| ≤ 100.000.000.000 Cent (sonst `400 invalid`). Unbekanntes oder nicht offenes Jahr `404 year_not_found`, unbekanntes Konto `404 not_found`. Idempotent; jede Änderung schreibt `OPENING_SET`. Ab F1b-i ist der Anfangsbestand gesperrt, sobald das Jahr Buchungen hat.

### Kategorien

Kategorien sind die Einnahme- und Ausgabearten des Vereins. Jede hat einen festen Schlüssel (`key`, auch `category_hint` in `vos-ledger.v1`) und eine feste Richtung (`IN`, `OUT` oder `BOTH`), einen Vorgabe-Bereich (nur ein Vorschlag; der Bereich steht ab F1b-i je Position) und zwei Merkmale für Einnahmen: `taxable_turnover` (zählt für die Grenze des § 19 UStG) und `sport_event` (sportliche Veranstaltung, § 67a AO). Die Annahmen der Vorlagen prüft ein Mensch ([Prüfpunkt R5](../../docs/datenschutz/finanzen.md#prüfpunkt-r5)). Kategorien werden nie gelöscht, nur deaktiviert.

- `GET /api/categories` (`finanzen.lesen`): nach Richtung (`IN`, `OUT`, `BOTH`), dann nach `name_de`; nur aktive, mit `?active=all` alle. Felder: `id`, `key`, `name_de`, `name_en`, `direction`, `default_area`, `taxable_turnover`, `sport_event`, `chart_account`, `active`, `created_at`.
- `POST /api/categories/template` (`finanzen.einrichten`) `{"template": "SPORT"}`: Vorlage `SPORT` (20 Kategorien), `CULTURE` (20), `SUPPORT` (Förderverein, 12) oder `EMPTY` (keine). Legt die Schlüssel der Vorlage an, die noch fehlen; vorhandene Kategorien bleiben, wie sie sind, auch umbenannte oder deaktivierte, gelöscht wird nichts. Mehrere Vorlagen nacheinander ergänzen sich. Setzt `template` in den Einstellungen. Antwort `200 {"template", "created"}`; idempotent. Schreibt `TEMPLATE_APPLIED`/`CREATED` (Objekt ist die Vorlage), wenn es etwas anlegt oder die Vorlage wechselt.
- `POST /api/categories` (`finanzen.einrichten`): `key` (`^[a-z][a-z0-9_]{1,39}$`, doppelt `409 key_exists`), `name_de` (1–60 Zeichen, ohne Steuer- und Formatzeichen), `name_en` (frei, ebenso), `direction`, `default_area` (Pflicht: `IDEELL`, `VV`, `ZB`, `WGB`), `taxable_turnover` und `sport_event` (Vorgabe `false`; `true` nur bei `IN`, sonst `400 invalid`), `chart_account` (frei, 4–8 Ziffern, für einen späteren SKR-Export). Höchstens 200 Kategorien, auch deaktivierte zählen (`409 too_many_categories`; gilt auch für Vorlagen). Antwort `201`, schreibt `CATEGORY_CHANGED`/`CREATED`.
- `PATCH /api/categories/{id}` (`finanzen.einrichten`): ändert nur `name_de`, `name_en`, `default_area`, `taxable_turnover`, `sport_event`, `chart_account` und `active`; `null` leert `name_en` und `chart_account`. `key` und `direction` ergeben `400 invalid`. Eine Änderung wirkt nur auf künftige Vorschläge. Schreibt `CATEGORY_CHANGED` mit `UPDATED`, `DEACTIVATED` oder `REACTIVATED`; ändert sich nichts, schreibt es nichts.

### Kostenstellen

Eine Kostenstelle ist eine Abteilung des Vereins (`department_id`, Kennung aus dem Kern) oder ein Vorhaben ohne Abteilung (Sommerfest, Vereinsheim). Namen nennen **Vorhaben, keine Personen**. Kostenstellen werden nie gelöscht, nur deaktiviert.

- `GET /api/cost-centers` (`finanzen.lesen`): nach Name; nur aktive, mit `?active=all` alle. Felder: `id`, `name`, `department_id`, `active`, `created_at`.
- `POST /api/cost-centers` (`finanzen.einrichten`): `name` (1–60 Zeichen, eindeutig ohne Rücksicht auf Groß-/Kleinschreibung, sonst `409 name_exists`), `department_id` (frei; höchstens eine Kostenstelle je Abteilung, sonst `409 department_taken`), `active` (Vorgabe `true`). Höchstens 200 Kostenstellen (`409 too_many_cost_centers`). Antwort `201`, schreibt `COST_CENTER_CHANGED`/`CREATED`.
- `PATCH /api/cost-centers/{id}` (`finanzen.einrichten`): `name`, `department_id` (`null` macht daraus ein Vorhaben), `active`. Schreibt `COST_CENTER_CHANGED` mit `UPDATED`, `DEACTIVATED` oder `REACTIVATED`.

Nur eine **neue** Abteilung prüft das Modul im Kern (`GET /api/v1/module/departments`, behält nur die Kennungen und verwirft Namen und Beitragsarten): unbekannt `422 unknown_department`, Kern nicht erreichbar `503 core_unavailable`. Vorhaben ohne Abteilung fragen den Kern nie.

Das Prüfprotokoll `audit_log` enthält nur Zeitpunkt, Konto (`sub`), Aktion, Objekt und Art der Änderung – keine Texte, Beträge oder Namen.

## Fristen

Alle Fristen stehen als Konstanten in `internal/retention` und gelten ab Erhebung der jeweiligen Daten; der Fristlauf kommt mit F1b-ii. Buchungen, Zählungen, Abschluss und Prüfvermerk bis 31.12. des Geschäftsjahres + 10 Jahre, `audit_log` 10 Jahre taggenau, Kontoauszugsfelder 90 Tage nach Erledigung (höchstens 12 Monate nach Import), Freigaben und ignorierte Vorschläge 1 Jahr, Entwürfe bar bis Tagesende, sonst 10 Tage. `retain_until` ist inklusiv; „heute“ ist der Tag in Europe/Berlin.

## Datenschlüssel

`data_key: true`: Das Modul liest `VOS_DATA_KEY_FILE` ([Datenschlüssel](../../sdk/datenschluessel.md)) und schreibt beim ersten Start mit Schlüssel einen Prüfwert (`settings.key_check`, HKDF-Zweck `finanzen key check v1`). Danach ist der Zustand `ok`, `key_unavailable` (keine gültige Datei) oder `key_changed` (anderer `core.key`). F1a verschlüsselt noch nichts; Kontoauszugsfelder kommen mit F7a, Sperren mit F1b-ii.

## Pflicht-Endpunkte

`/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`) hinter dem Aufruf-Token des Kerns. Für ein Konto nennt die Auskunft seine `*_by_sub`-Bezüge (ohne Beträge und Namen; Kategorien mit Kennung und Schlüssel, Kostenstellen nur mit Kennung) und seine Zeilen in `audit_log`; die Löschung leert die `*_by_sub`-Spalten, `audit_log` bleibt bis zum Ende der Frist (`retained: ["audit_log"]`). Mitglieder (`subject_kind=member`) haben keine Daten.

## Betrieb

| Variable | Bedeutung |
| --- | --- |
| `FINANZEN_ADDR` | Adresse, Vorgabe `:8080` |
| `FINANZEN_DATA` | Ordner der Datenbank `finanzen.db`, Vorgabe `/data` |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE` | Anmeldung und Rückweg zum Kern |
| `VOS_DATA_KEY_FILE`, `VOS_RESTORED_AT_FILE` | Datenschlüssel und Restore-Markierung des Supervisors |

Image: `docker build -f modules/finanzen/Dockerfile -t vereinos-finanzen .` (aus der Wurzel des Repositorys; `scratch`, Nutzer 65532, read-only, mit `LICENSE-3RD-PARTY` und `sbom.cdx.json`). Der Image-Test läuft mit `VOS_FINANZEN_IMAGE_TEST=1`.
