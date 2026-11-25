# Modul Vereinskasse (`finanzen`)

Das Kassenbuch des Vereins nach dem [Konzept](../../docs/konzept-finanzen.md). Stand: **F1a**, noch ohne Oberfläche – Einstellungen, Geschäftsjahre, Konten (Girokonto, Barkasse mit Modus) mit Vorgabe-Bereich und Anfangsbestand zum 1.1., die Fristen aller späteren Daten und die Pflicht-Endpunkte. Kategorien kommen mit F1a-ii, Buchungen mit F1b-i, die Oberfläche mit F2a. Datenschutz: [Verarbeitungsverzeichnis](../../docs/datenschutz/finanzen.md).

Noch nicht freigegeben: `finanzen` steht in `packaging/unreleased-modules`, kommt also nicht in den Katalog und bekommt bei `scripts/release` kein Image.

## Rechtsrahmen

Das Modul zeichnet Einnahmen und Ausgaben als **Einnahmen-Überschuss-Rechnung** auf, getrennt nach den vier Bereichen (ideeller Bereich `IDEELL`, Vermögensverwaltung `VV`, Zweckbetrieb `ZB`, wirtschaftlicher Geschäftsbetrieb `WGB`) – die ordnungsmäßigen Aufzeichnungen nach § 63 Abs. 3 AO. Es kennt keine Bilanz und keine Umsatzsteuerfelder; die Einstellung `small_business` (Kleinunternehmer nach § 19 UStG) steht deshalb auf ja. Hinweis: Buchführungspflicht nach § 141 AO erst über dessen Grenzen – Steuerberatung fragen. Diese Annahmen prüft ein Mensch (Prüfpunkt R1 im [Verarbeitungsverzeichnis](../../docs/datenschutz/finanzen.md#prüfpunkt-r1)).

## Rechte

| Recht | Darf | Rollenvorschlag |
| --- | --- | --- |
| `finanzen.lesen` | Einstellungen, Geschäftsjahre, Konten und Anfangsbestände ansehen | Kassenwart, Kassenprüfer, Vorstand |
| `finanzen.buchen` | ab F1b-i: buchen, stornieren, zählen | Kassenwart |
| `finanzen.bestaetigen` | ab F1b-ii: Freigaben als zweite Person bestätigen | Vorstand |
| `finanzen.abschliessen` | ab F4a: Jahresabschluss, Haushalt, Restore bestätigen | Kassenwart |
| `finanzen.pruefen` | ab F4b: Prüfseite, Prüfvermerk | Kassenprüfer |
| `finanzen.einrichten` | Einstellungen speichern, Geschäftsjahre eröffnen, Konten anlegen und ändern, Anfangsbestände setzen | Kassenwart |

Alle setzen `finanzen.lesen` voraus. Die Rechte kommen nur aus dem ID-Token des Kerns; Gast-Rechte gibt es nicht. `finanzen.teilkasse` kommt mit F3b. Das Modul braucht in F1a nur `core.roles.read`; weitere Kern-Berechtigungen kommen mit den Jobs, die sie nutzen.

## API

JSON, Fehler als `{"error":"<code>"}`, Body höchstens 64 KiB (`413 too_large`), schreibende Anfragen nur mit dem `Origin` des Moduls (`403`) und als `application/json` (`415`). Ohne Sitzung `401`, ohne Recht `403`. Unbekannte Felder ergeben `400 invalid`.

- `GET /api/settings` (`finanzen.lesen`): `notify_role` (Vorgabe `vorstand`), `small_business` (Vorgabe `true`), `created_at`, `updated_at`; dazu `key_state` (`ok`, `key_unavailable`, `key_changed`) und `restore_pending` (die Daten wurden nach der letzten Bestätigung aus einem Backup zurückgespielt; bestätigt wird ab F1b-ii).
- `PUT /api/settings` (`finanzen.einrichten`): `small_business` (Pflicht), `notify_role` (Kennung einer Rolle, `null` = `vorstand`). Eine `notify_role` prüft das Modul gegen das Rollenverzeichnis des Kerns: unbekannt `422 unknown_role`, Kern nicht erreichbar `503 core_unavailable`. Schreibt `SETTINGS_CHANGED`.
- `GET /api/years` (`finanzen.lesen`): alle Geschäftsjahre, ältestes zuerst: `year`, `state` (`OPEN`), `opened_at`.
- `POST /api/years` (`finanzen.einrichten`) `{"year": 2026}`: das Geschäftsjahr ist das Kalenderjahr. Das erste liegt zwischen 2000 und dem laufenden Jahr, jedes weitere ist genau das nächste und höchstens laufendes Jahr + 1 (sonst `400 invalid`; Lücke `409 year_not_next`; doppelt `409 year_exists`). „Heute“ ist der Tag in Europe/Berlin. Jahre werden nie gelöscht. Antwort `201`, schreibt `YEAR_OPENED`.
- `GET /api/accounts?year=2026` (`finanzen.lesen`): `{"year", "accounts"}`, die Konten nach Kürzel mit `id`, `code`, `name`, `kind`, `cash_mode`, `default_area`, `iban_last4`, `active`, `created_at` und `opening_cents` (Anfangsbestand in Cent zum 1.1. des Jahres, `null` ohne). Ohne `year` sind `year` und alle `opening_cents` `null`; ein Jahr, das kein Geschäftsjahr ist, ergibt `404 year_not_found`.
- `POST /api/accounts` (`finanzen.einrichten`): `code` (`^[A-Z][A-Z0-9]{0,4}$`, Präfix der Belegnummer), `name` (1–60 Zeichen, ohne Steuer- und Formatzeichen), `kind` (`BANK` oder `CASH`), `cash_mode` (bei `CASH` Pflicht: `LEDGER` Einzelaufzeichnung oder `OPEN_TILL` offene Ladenkasse; bei `BANK` nicht erlaubt), `default_area` (frei: `IDEELL`, `VV`, `ZB`, `WGB`; nur ein Vorschlag für Buchungen), `iban_last4` (frei, vier Ziffern, nur bei `BANK`). Doppeltes Kürzel `409 code_exists`, ab dem 51. Konto `409 too_many_accounts`. Antwort `201`, schreibt `ACCOUNT_CHANGED`/`CREATED`.
- `PATCH /api/accounts/{id}` (`finanzen.einrichten`): ändert nur `name`, `default_area`, `cash_mode`, `iban_last4` und `active`; `null` leert ein freies Feld. `code` und `kind` sind unveränderlich (`400 invalid`), Konten werden nie gelöscht, nur deaktiviert. Schreibt `ACCOUNT_CHANGED` mit `UPDATED`, `DEACTIVATED` oder `REACTIVATED`; ändert sich nichts, schreibt es nichts.
- `PUT /api/accounts/{id}/opening/{year}` (`finanzen.einrichten`) `{"amount_cents": 123456}`: Anfangsbestand zum 1.1. eines offenen Jahres, also der Bestand laut Kontoauszug bzw. Zählung vom 31.12. Eine Barkasse darf nicht negativ sein, ein Girokonto schon; |Betrag| ≤ 100.000.000.000 Cent (sonst `400 invalid`). Unbekanntes oder nicht offenes Jahr `404 year_not_found`, unbekanntes Konto `404 not_found`. Idempotent; jede Änderung schreibt `OPENING_SET`. Ab F1b-i ist der Anfangsbestand gesperrt, sobald das Jahr Buchungen hat.

Das Prüfprotokoll `audit_log` enthält nur Zeitpunkt, Konto (`sub`), Aktion, Objekt und Art der Änderung – keine Texte, Beträge oder Namen.

## Fristen

Alle Fristen stehen als Konstanten in `internal/retention` und gelten ab Erhebung der jeweiligen Daten; der Fristlauf kommt mit F1b-ii. Buchungen, Zählungen, Abschluss und Prüfvermerk bis 31.12. des Geschäftsjahres + 10 Jahre, `audit_log` 10 Jahre taggenau, Kontoauszugsfelder 90 Tage nach Erledigung (höchstens 12 Monate nach Import), Freigaben und ignorierte Vorschläge 1 Jahr, Entwürfe bar bis Tagesende, sonst 10 Tage. `retain_until` ist inklusiv; „heute“ ist der Tag in Europe/Berlin.

## Datenschlüssel

`data_key: true`: Das Modul liest `VOS_DATA_KEY_FILE` ([Datenschlüssel](../../sdk/datenschluessel.md)) und schreibt beim ersten Start mit Schlüssel einen Prüfwert (`settings.key_check`, HKDF-Zweck `finanzen key check v1`). Danach ist der Zustand `ok`, `key_unavailable` (keine gültige Datei) oder `key_changed` (anderer `core.key`). F1a verschlüsselt noch nichts; Kontoauszugsfelder kommen mit F7a, Sperren mit F1b-ii.

## Pflicht-Endpunkte

`/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`) hinter dem Aufruf-Token des Kerns. Für ein Konto nennt die Auskunft seine `*_by_sub`-Bezüge (ohne Beträge und Namen) und seine Zeilen in `audit_log`; die Löschung leert die `*_by_sub`-Spalten, `audit_log` bleibt bis zum Ende der Frist (`retained: ["audit_log"]`). Mitglieder (`subject_kind=member`) haben keine Daten.

## Betrieb

| Variable | Bedeutung |
| --- | --- |
| `FINANZEN_ADDR` | Adresse, Vorgabe `:8080` |
| `FINANZEN_DATA` | Ordner der Datenbank `finanzen.db`, Vorgabe `/data` |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE` | Anmeldung und Rückweg zum Kern |
| `VOS_DATA_KEY_FILE`, `VOS_RESTORED_AT_FILE` | Datenschlüssel und Restore-Markierung des Supervisors |

Image: `docker build -f modules/finanzen/Dockerfile -t vereinos-finanzen .` (aus der Wurzel des Repositorys; `scratch`, Nutzer 65532, read-only, mit `LICENSE-3RD-PARTY` und `sbom.cdx.json`). Der Image-Test läuft mit `VOS_FINANZEN_IMAGE_TEST=1`.
