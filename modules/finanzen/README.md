# Modul Vereinskasse (`finanzen`)

Das Kassenbuch des Vereins nach dem [Konzept](../../docs/konzept-finanzen.md). Stand: **F1d-ii** mit der Oberfläche für Kassenbuch und Buchen (F2a-i) – Einstellungen, Geschäftsjahre, Konten (Girokonto, Barkasse mit Modus) mit Vorgabe-Bereich und Anfangsbestand zum 1.1., Kategorien und Kostenstellen (F1a-ii), Buchen über die API mit lückenloser Belegnummer, Storno und Hash-Kette, Entwürfe mit Frist, Nachbuchung, Barkasse nie negativ, Restore-Sperre mit Nummern-Untergrenzen, täglicher Fristlauf und Monatsanker, die Fristen aller späteren Daten, Jahresübersicht und Kassenbericht mit Druck (F1d, F1d-ii) und die Pflicht-Endpunkte. Der Import kommt mit F1c, die Oberfläche der Einrichtung mit F2a-ii. Das Verfahren beschreibt die [Verfahrensdokumentation](../../docs/finanzen-verfahren.md). Datenschutz: [Verarbeitungsverzeichnis](../../docs/datenschutz/finanzen.md).

Noch nicht freigegeben: `finanzen` steht in `packaging/unreleased-modules`, kommt also nicht in den Katalog und bekommt bei `scripts/release` kein Image.

## Oberfläche

`web/finanzen` (Vite/React, `@vereinos/ui`, de/en), gebaut nach `internal/webui/static` (nicht in Git) und vom Modul unter `/` ausgeliefert: die Shell `index.html` ohne Daten mit `Cache-Control: no-store` und eigener CSP (Vorgabe des Ingress plus der Kern für Leiste und Menü, ohne `unsafe-inline`), `assets/*` unveränderlich; ohne Build `404 ui_not_built`. Die Pfade `/api`, `/vos`, `/login`, `/callback` und `/logout` liefern nie die Shell. Der Service Worker hält nur die Shell, nie eine Antwort unter `/api`; Formulardaten liegen nie im Browser-Speicher. `GET /api/me` (`finanzen.lesen`) nennt `rights`, `coreUrl` (öffentliche Adresse des Kerns) und `today` (Europe/Berlin), keinen Namen und keine Konto-Kennung.

Seiten (Menü über `<vos-nav>`):

- `/?account=<id>&year=<jahr>` **Kassenbuch** (`finanzen.lesen`): aktive Konten als Chips, Jahr (Vorgabe: Jahr von `today`, sonst das neueste), Anfangsbestand („nicht gesetzt“ bei `null`), Buchungen seitenweise mit „Weitere laden“ (`after`) – am Handy Karten, ab 840 px Tabelle – mit Art, Positionen (Bereich, Kategorie, Kostenstelle) und den Vermerken Nachbuchung, storniert, „Storno von …“ und Quelle. Ohne Geschäftsjahr oder aktives Konto: „Die Kasse ist noch nicht eingerichtet“ mit dem Hinweis, dass vorerst die Administration einrichtet (fällt mit F2a-ii weg), und ohne „Buchen“. Mit `finanzen.buchen` die offenen Entwürfe des Kontos (Frist, Erinnerung, „Fortsetzen“, „Verwerfen“ mit Rückfrage) und je stornierbarer Buchung „Stornieren“ (Dialog mit Tag und Grund; bei einer Umbuchung der Hinweis auf das Paar). Abweichend von „Tag: heute“ steht bei einer Buchung eines vergangenen Jahres der 31.12. dieses Jahres vor, mit einem Hinweis unter dem Feld – „heute“ läge außerhalb des erlaubten Jahres.
- `/book?account=<id>` bzw. `/book?draft=<id>` **Buchen** (`finanzen.buchen`, Handy zuerst): Art, Konto, Tag (nicht in der Zukunft), Betrag (`inputmode="decimal"`), Text mit festem Hinweis, Kategorie nach Richtung und der **Bereichs-Chip**: vorbelegt mit `default_area` der Kategorie, sonst des Kontos, sonst leer und Pflicht; eine Wahl von Hand bleibt bei späterem Kategoriewechsel. „Aufteilen“ für 2–20 Positionen mit Summe; Umbuchung mit Zielkonto ohne Bereich. „Als Entwurf speichern“ (`POST`/`PUT /api/drafts`, auch unvollständig); Buchen aus dem Entwurf sendet `draft_id`. Nach `201` stehen die Belegnummern groß da.

Nach einer Wiederherstellung (`GET /api/restore` mit `locked`) steht auf jeder Seite ein Banner; Buchen, Storno und Buchen aus Entwurf sind gesperrt, Entwürfe speichern geht. Mit `finanzen.abschliessen` öffnet das Banner „Nächste Belegnummern bestätigen“ (je Paar aus `next_numbers` Konto, Jahr, Vorschlag und das Feld, vorbelegt mit dem Vorschlag, am Handy als Karte, nicht kleiner als der Vorschlag, höchstens 999999, dazu ein Pflicht-Häkchen zu den Papierbelegen) und sendet `POST /api/restore/ack`. `key_state` ≠ `ok` ist nur ein Hinweis. Fehlertexte für alle Codes der genutzten Routen stehen in `web/finanzen/src/lib/errors.ts` und den Locales, `cash_negative` mit seinem Tag. Konten, Kategorien, Kostenstellen, Einstellungen, Geschäftsjahre und der Einrichtungs-Assistent kommen mit F2a-ii. Hilfe: [docs/hilfe/de/finanzen.md](../../docs/hilfe/de/finanzen.md).

Entwicklung der Oberfläche: Modul auf `127.0.0.1:8080` starten (oder `VOS_FINANZEN_DEV_SERVER`), dann `cd web && pnpm --filter @vereinos/finanzen dev` (Vite auf Port 5178, `/api`, `/login`, `/callback` und `/logout` gehen ans Modul). Browserprüfung: `./scripts/browsercheck --module finanzen` (Abläufe unter `web/e2e/flows/finanzen/`; Jahr, Konten, Anfangsbestände und die Vorlage `SPORT` legen sie über die API an, bis F2a-ii die Einrichtung bringt).

## Rechtsrahmen

Das Modul zeichnet Einnahmen und Ausgaben als **Einnahmen-Überschuss-Rechnung** auf, getrennt nach den vier Bereichen (ideeller Bereich `IDEELL`, Vermögensverwaltung `VV`, Zweckbetrieb `ZB`, wirtschaftlicher Geschäftsbetrieb `WGB`) – die ordnungsmäßigen Aufzeichnungen nach § 63 Abs. 3 AO. Es kennt keine Bilanz und keine Umsatzsteuerfelder; die Einstellung `small_business` (Kleinunternehmer nach § 19 UStG) steht deshalb auf ja. Hinweis: Buchführungspflicht nach § 141 AO erst über dessen Grenzen – Steuerberatung fragen. Diese Annahmen prüft ein Mensch (Prüfpunkt R1 im [Verarbeitungsverzeichnis](../../docs/datenschutz/finanzen.md#prüfpunkt-r1)).

## Rechte

| Recht | Darf | Rollenvorschlag |
| --- | --- | --- |
| `finanzen.lesen` | Einstellungen, Geschäftsjahre, Konten, Anfangsbestände, Kategorien, Kostenstellen, Buchungen und die Hash-Kette ansehen | Kassenwart, Kassenprüfer, Vorstand |
| `finanzen.buchen` | buchen, stornieren, Entwürfe speichern; ab F3a zählen | Kassenwart |
| `finanzen.bestaetigen` | ab F4d: Freigaben als zweite Person bestätigen | Vorstand |
| `finanzen.abschliessen` | Wiederherstellung bestätigen; ab F4a Jahresabschluss und Haushalt | Kassenwart |
| `finanzen.pruefen` | ab F4b: Prüfseite, Prüfvermerk | Kassenprüfer |
| `finanzen.einrichten` | Einstellungen speichern, Geschäftsjahre eröffnen, Konten anlegen und ändern, Anfangsbestände setzen, Kategorien und Kostenstellen anlegen und ändern, Vorlagen anwenden | Kassenwart |

Alle setzen `finanzen.lesen` voraus. Die Rechte kommen nur aus dem ID-Token des Kerns; Gast-Rechte gibt es nicht. `finanzen.teilkasse` kommt mit F3b. Das Modul braucht `core.roles.read` (Rolle für Benachrichtigungen prüfen), `core.departments.read` (Abteilung einer Kostenstelle prüfen) und `core.notifications.send` (Monatsanker, Art `finanzen.anchor`); weitere Kern-Berechtigungen kommen mit den Jobs, die sie nutzen.

## API

JSON, Fehler als `{"error":"<code>"}`, Body höchstens 64 KiB (`413 too_large`), schreibende Anfragen nur mit dem `Origin` des Moduls (`403`) und als `application/json` (`415`). Ohne Sitzung `401`, ohne Recht `403`. Unbekannte Felder ergeben `400 invalid`.

- `GET /api/settings` (`finanzen.lesen`): `notify_role` (Vorgabe `vorstand`), `small_business` (Vorgabe `true`), `template` (zuletzt angewandte Vorlage der Kategorien, `null` vor der ersten), `created_at`, `updated_at`; dazu `key_state` (`ok`, `key_unavailable`, `key_changed`) und `restore_pending` (die Daten wurden nach der letzten Bestätigung aus einem Backup zurückgespielt; siehe „Wiederherstellung“).
- `PUT /api/settings` (`finanzen.einrichten`): `small_business` (Pflicht), `notify_role` (Kennung einer Rolle, `null` = `vorstand`). Eine `notify_role` prüft das Modul gegen das Rollenverzeichnis des Kerns: unbekannt `422 unknown_role`, Kern nicht erreichbar `503 core_unavailable`. Schreibt `SETTINGS_CHANGED`.
- `GET /api/years` (`finanzen.lesen`): alle Geschäftsjahre, ältestes zuerst: `year`, `state` (`OPEN`), `opened_at`.
- `POST /api/years` (`finanzen.einrichten`) `{"year": 2026}`: das Geschäftsjahr ist das Kalenderjahr. Das erste liegt zwischen 2000 und dem laufenden Jahr, jedes weitere ist genau das nächste und höchstens laufendes Jahr + 1 (sonst `400 invalid`; Lücke `409 year_not_next`; doppelt `409 year_exists`). „Heute“ ist der Tag in Europe/Berlin. Jahre werden nie gelöscht. Antwort `201`, schreibt `YEAR_OPENED`.
- `GET /api/accounts?year=2026` (`finanzen.lesen`): `{"year", "accounts"}`, die Konten nach Kürzel mit `id`, `code`, `name`, `kind`, `cash_mode`, `default_area`, `iban_last4`, `active`, `created_at` und `opening_cents` (Anfangsbestand in Cent zum 1.1. des Jahres, `null` ohne). Ohne `year` sind `year` und alle `opening_cents` `null`; ein Jahr, das kein Geschäftsjahr ist, ergibt `404 year_not_found`.
- `POST /api/accounts` (`finanzen.einrichten`): `code` (`^[A-Z][A-Z0-9]{0,4}$`, Präfix der Belegnummer), `name` (1–60 Zeichen, ohne Steuer- und Formatzeichen), `kind` (`BANK` oder `CASH`), `cash_mode` (bei `CASH` Pflicht: `LEDGER` Einzelaufzeichnung oder `OPEN_TILL` offene Ladenkasse; bei `BANK` nicht erlaubt), `default_area` (frei: `IDEELL`, `VV`, `ZB`, `WGB`; nur ein Vorschlag für Buchungen), `iban_last4` (frei, vier Ziffern, nur bei `BANK`). Doppeltes Kürzel `409 code_exists`, ab dem 51. Konto `409 too_many_accounts`. Antwort `201`, schreibt `ACCOUNT_CHANGED`/`CREATED`.
- `PATCH /api/accounts/{id}` (`finanzen.einrichten`): ändert nur `name`, `default_area`, `cash_mode`, `iban_last4` und `active`; `null` leert ein freies Feld. `code` und `kind` sind unveränderlich (`400 invalid`), Konten werden nie gelöscht, nur deaktiviert. Schreibt `ACCOUNT_CHANGED` mit `UPDATED`, `DEACTIVATED` oder `REACTIVATED`; ändert sich nichts, schreibt es nichts.
- `PUT /api/accounts/{id}/opening/{year}` (`finanzen.einrichten`) `{"amount_cents": 123456}`: Anfangsbestand zum 1.1. eines offenen Jahres, also der Bestand laut Kontoauszug bzw. Zählung vom 31.12. Eine Barkasse darf nicht negativ sein, ein Girokonto schon; |Betrag| ≤ 100.000.000.000 Cent (sonst `400 invalid`). Unbekanntes oder nicht offenes Jahr `404 year_not_found`, unbekanntes Konto `404 not_found`. Idempotent; jede Änderung schreibt `OPENING_SET`. Hat das Konto im Jahr schon Buchungen, ist der Anfangsbestand gesperrt (`409 opening_locked`), weil die Prüfung der Barkasse darauf rechnet.

### Kategorien

Kategorien sind die Einnahme- und Ausgabearten des Vereins. Jede hat einen festen Schlüssel (`key`, auch `category_hint` in `vos-ledger.v1`) und eine feste Richtung (`IN`, `OUT` oder `BOTH`), einen Vorgabe-Bereich (nur ein Vorschlag; der Bereich steht je Position einer Buchung) und zwei Merkmale für Einnahmen: `taxable_turnover` (zählt für die Grenze des § 19 UStG) und `sport_event` (sportliche Veranstaltung, § 67a AO). Die Annahmen der Vorlagen prüft ein Mensch ([Prüfpunkt R5](../../docs/datenschutz/finanzen.md#prüfpunkt-r5)). Kategorien werden nie gelöscht, nur deaktiviert.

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

### Buchungen (Stand F1b-ii)

Jede Buchung gehört zu einem Konto und dem Geschäftsjahr ihres Tages und ist **unveränderlich**: Die Datenbank bricht jedes Ändern und jedes Löschen vor dem Fristende ab, Korrekturen gehen nur per Storno. Die **Belegnummer** `<Kürzel>-<Jahr>-<Nummer>` (z. B. `K1-2026-0001`) zählt je Konto und Jahr lückenlos ab 1, auch für Storno und Umbuchung; der Papierbeleg trägt dieselbe Nummer. **Buchungstexte** können Namen enthalten und werden 10 Jahre aufbewahrt: Namen nur aufnehmen, wenn sie nötig sind – für Mitglieder genügt die Belegnummer.

- `POST /api/entries` (`finanzen.buchen`): `kind` (`IN` Einnahme, `OUT` Ausgabe, `TRANSFER` Umbuchung), `account_id`, `booked_on` (ISO-Tag, nicht in der Zukunft nach Europe/Berlin), `text` (1–140 Zeichen, ohne Steuer- und Formatzeichen), bei `IN`/`OUT` `lines` (1–20 Positionen mit `area` (Pflicht, keine Vorbelegung), `category_id`, frei `cost_center_id`, `amount_cents` > 0; der Betrag der Buchung ist die Summe, höchstens 100.000.000.000 Cent), bei `TRANSFER` `to_account_id` (ein anderes Konto) und `amount_cents`, ohne Positionen. Antwort `201 {"entries":[…]}`; eine Umbuchung ergibt zwei Buchungen `TRANSFER_OUT` und `TRANSFER_IN` mit je eigener Belegnummer und gemeinsamer `transfer_pair_id`. Fehler: Form `400 invalid` (auch `TAKINGS`, das mit F3a kommt), Konto unbekannt `422 unknown_account`, deaktiviert `409 account_inactive`, Jahr des Tages nicht eröffnet `422 year_not_open`, abgeschlossen `409 year_closed`, Kategorie bzw. Kostenstelle `422` mit `unknown_category`, `category_inactive`, `category_direction`, `unknown_cost_center`, `cost_center_inactive`. Mit `draft_id` bucht das Modul aus einem Entwurf und löscht ihn in derselben Transaktion; scheitert die Buchung, bleibt er (abgelaufen oder unbekannt `404 draft_not_found`).
- **Barkasse nie negativ:** Für jede betroffene Barkasse prüft das Modul den Bestand am Ende jedes Tages im Jahr der Buchung, ab ihrem Tag bis zum letzten Buchungstag (Anfangsbestand, fehlt er: 0, plus Einnahmen und Umbuchungen hinein, minus Ausgaben und Umbuchungen hinaus). Liegt er an einem Tag unter 0, antwortet es `409 {"error":"cash_negative","day":"YYYY-MM-DD"}` mit dem ersten solchen Tag und schreibt nichts – auch bei einer rückdatierten Ausgabe, einer Umbuchung aus der Kasse und einem Storno. Ein Girokonto darf negativ werden.
- **Wiederherstellung:** Solange eine Wiederherstellung nicht bestätigt ist (auch bei unlesbarer Markierung), antworten Buchen, Storno und Buchen aus Entwurf `409 restore_unconfirmed`; Entwürfe speichern geht weiter.
- `POST /api/entries/{id}/reverse` (`finanzen.buchen`) `{"booked_on", "reason"}`: Storno mit eigener Belegnummer, Gegenart (`IN` ↔ `OUT`), `reverses_id` und denselben Positionen (ohne erneute Prüfung von Richtung und Aktiv-Stand); `reason` (1–140) wird der Text. Die Hälfte einer Umbuchung storniert das Paar. Der Tag liegt im Jahr des Originals, nicht davor und nicht in der Zukunft (`400 invalid`). Ein Storno `409 is_reversal`, schon storniert `409 already_reversed`, Jahr abgeschlossen `409 year_closed`. Antwort `201 {"entries":[…]}`.
- `GET /api/entries?account_id=&year=[&after=<number>][&limit=]` (`finanzen.lesen`): `{"entries", "more"}`, nach Nummer, höchstens `limit` (Vorgabe 100, höchstens 500); `more` sagt, dass nach der letzten Nummer weitere folgen. `account_id` und `year` sind Pflicht.
- `GET /api/entries/{id}` (`finanzen.lesen`): eine Buchung.
- `GET /api/years/{year}/chain` (`finanzen.lesen`): prüft die Hash-Kette des Jahres: `state` (`complete` oder `broken`), `broken_at` (Stelle in der Kette, `chain_seq`), `head` (Hash der letzten Buchung), `count` und `gaps` (fehlende Belegnummern je Konto mit `from`, `to` und `after_restore`: die Lücke entstand beim Bestätigen einer Wiederherstellung).

Eine Buchung zeigt `id`, `account_id`, `year`, `number`, `doc_no`, `chain_seq`, `booked_on`, `kind`, `amount_cents`, `text`, `transfer_pair_id`, `reverses_id`, `reversed_by_id`, `source` (`MANUAL`; `IMPORT` ab F1c), `import_id`, `ledger_ref`, `line_key`, `created_at`, `prev_hash`, `hash`, `retain_until` (31.12. des Geschäftsjahres + 10 Jahre), `late` (Nachbuchung: bei einer Barkasse mehr als 1 Tag, unbar mehr als 10 Tage nach `booked_on` geschrieben, gezählt nach dem Tag in Europe/Berlin; bei `IMPORT` nie) und `lines`. `late` steht nicht in der Hash-Kette, weil es aus festen Feldern folgt. Das buchende Konto (`created_by_sub`) steht in der Datenbank, nicht in der Antwort.

**Hash-Kette:** je Geschäftsjahr in der Reihenfolge `chain_seq`; der Start ist SHA-256 von `vereinos finanzen entry chain v1 <Jahr>`, jeder `hash` SHA-256 von `prev_hash`, Zeilenumbruch und dem JSON (`encoding/json`) der Felder `v`, `id`, `year`, `chain_seq`, `account_id`, `number`, `doc_no`, `booked_on`, `kind`, `amount_cents`, `text`, `transfer_pair_id`, `reverses_id`, `source`, `import_id`, `ledger_ref`, `line_key`, `created_at` und `lines` (`line_no`, `area`, `category_id`, `cost_center_id`, `amount_cents`). `created_by_sub` und `retain_until` stehen nicht darin. Wer Schreibzugriff auf die Datei hat, kann die Kette neu berechnen; dagegen helfen der Monatsanker und Backups.

### Jahresübersicht und Kassenbericht (F1d)

Nur lesend, alle mit `finanzen.lesen`. Jahr 2000–9999 (sonst `400 invalid`), kein Geschäftsjahr `404 year_not_found`. Wie gerechnet wird (Zuflussprinzip, Stornos, Umbuchungen, Ampeln, Entwurf), steht in der [Verfahrensdokumentation, Abschnitt 10](../../docs/finanzen-verfahren.md#10-jahresübersicht-und-kassenbericht); die Grenzen je Jahr in `internal/limits`.

- `GET /api/years/{year}/overview`: `year`, `state`, `as_of` (heute, Europe/Berlin), `chain` (`head`, `count`, `broken_at`), `accounts` (`id`, `code`, `name`, `kind`, `opening_cents`, `opening_missing`, `in_cents`, `out_cents`, `closing_cents`; aktive Konten und solche mit Anfangsbestand oder Buchungen im Jahr), `areas` (immer `IDEELL`, `VV`, `ZB`, `WGB` mit `in_cents`, `out_cents`, `surplus_cents`), `categories` (`area`, `category_id`, `key`, `name_de`, `name_en`, `in_cents`, `out_cents`), `cost_centers` (`cost_center_id`, `name`, `in_cents`, `out_cents`; ohne Kostenstelle `null`, zuletzt), `totals`, `transfers_cents`, `lights` (`key` `wgb`, `sport_events`, `small_business_prior`, `small_business_current`, `timely_use`; `state` `green`, `yellow`, `red`, `grey`, `off`; `reason` `no_limits`, `prior_year_missing`, `next_year_no_small_business` oder `null`; `basis_cents`, `limit_cents`, `law`, `limits_year`) und `notes` (`no_tax_advice`, `no_depreciation`, `vat_not_in_module`). Alle Beträge in Cent; passt eine Summe nicht in 64 Bit, `500 internal`.
- `GET /api/years/{year}/report`: Kassenbericht als HTML zum Drucken, Deutsch, immer „Entwurf“; `Content-Security-Policy: default-src 'none'; style-src 'sha256-…'` (`printout.StyleSource`), `no-store`, `nosniff`, `Referrer-Policy: no-referrer`.
- `GET /api/years/{year}/overview.csv`: `jahresuebersicht-<year>.csv` als `attachment`, UTF-8 mit BOM, `;`, CRLF, Dezimalkomma, Spalten `Abschnitt;Bereich;Schlüssel;Name;Einnahmen;Ausgaben;Überschuss;Anfangsbestand;Endbestand` (die letzten beiden nur im Abschnitt `Konto`, fehlender Anfangsbestand `0,00`), Abschnitte `Konto`, `Bereich`, `Kategorie`, `Kostenstelle`, `Summe`; Formelschutz mit `'`. `Content-Security-Policy: default-src 'none'`, `no-store`.
- `GET /api/years/{year}/overview.html`: Jahresübersicht als HTML zum Drucken, Deutsch, „Arbeitsstand“ ohne Prüfvermerk: Bereiche, Gesamt, Umbuchungen, Kostenstellen, Ampeln (Zustand als Wort, Grundlage, Grenze, Anteil, Rechtsgrundlage, Grenzwerte-Jahr, Hinweis), Kettenkopf; keine Kategorien, kein Vorjahr. Header wie `report` (gleicher Style-Hash `printout.StyleSource`).

Bericht und CSV enthalten keine Einzelbuchungen, Buchungstexte, Belegnummern oder Personen; das Log der Routen nur Methode, Route, Status und Dauer.

### Entwürfe

Ein Entwurf ist eine Buchung vor dem Buchen, keine Aufzeichnung: kein Prüfprotokoll, keine fachliche Prüfung, er darf unvollständig sein. Alle Routen brauchen `finanzen.buchen`.

- `POST /api/drafts` `{"account_id", "payload"}`: `payload` hat die Form des Body von `POST /api/entries` (ohne `draft_id`, höchstens 16 KiB); unbekannte Felder `400 invalid`. Konto unbekannt `422 unknown_account`, mehr als 200 offene Entwürfe `409 too_many_drafts`. Antwort `201`.
- `PUT /api/drafts/{id}` ändert `account_id` und `payload` und setzt `updated_at`. Die Frist bleibt am Tag der Anlage; nur die Art des Kontos kann sie ändern.
- `GET /api/drafts` (alle offenen, nach Anlage), `GET /api/drafts/{id}`, `DELETE /api/drafts/{id}` (`204`). Ein Entwurf zeigt `id`, `account_id`, `payload`, `created_at`, `updated_at`, `expires_on` (letzter Tag: Barkasse der Tag der Anlage, sonst 10 Tage später) und `reminder` (Girokonto ab dem 3. Tag nach Anlage).
- Ein abgelaufener Entwurf ist für jede Route `404 draft_not_found`; der tägliche Lauf löscht ihn.

### Wiederherstellung

Spielt der Betreiber ein Backup zurück, schreibt der Supervisor eine Markierung (`VOS_RESTORED_AT_FILE`). Papierbelege können dann schon höhere Nummern tragen als die Datenbank kennt; deshalb ist das Buchen gesperrt, bis jemand die nächsten Nummern bestätigt.

- `GET /api/restore` (`finanzen.lesen`): `restored_at` (Zeitpunkt der Daten laut Markierung, `null` ohne oder bei unlesbarer Markierung), `acknowledged_at` (zuletzt bestätigte Markierung), `locked` und `next_numbers` (`[{account_id, code, year, next}]`, jedes Konto – auch deaktivierte – × jedes eröffnete Jahr vom Jahr der Markierung bis heute, Vorschlag ist die nächste Nummer der Datenbank).
- `POST /api/restore/ack` (`finanzen.abschliessen`) `{"restored_at", "confirm": true, "next_numbers": [{account_id, year, next}]}`: genau die Paare aus `GET /api/restore`, jedes `next` mindestens die nächste Nummer der Datenbank und höchstens 999999 (sonst `400 invalid`); `restored_at` muss die Markierung sein (`400 invalid`), ohne `confirm` `400 unconfirmed`, ohne Sperre `409 restore_not_pending`. Schreibt je Paar eine Untergrenze (`number_floors`), die Bestätigung und `RESTORE_ACK` in einer Transaktion und antwortet wie `GET /api/restore`. Die nächste Buchung trägt dann die Nummer `next`; die Lücke davor zeigt die Kette als `after_restore`.

### Täglicher Lauf

Beim Start und alle 24 Stunden löscht das Modul abgelaufene Entwürfe, Buchungen samt Positionen und Untergrenzen eines Jahres nach `retain_until` (ganzes Jahr in einer Transaktion, `RECORDS_PURGED` mit dem Jahr; das Geschäftsjahr bleibt) und Zeilen des Prüfprotokolls nach 10 Jahren. Einmal im Monat schickt es den **Monatsanker** an `notify_role`: eine Benachrichtigung `finanzen.anchor` mit Schlüssel `finanzen-anchor-<Monat>`, je Geschäftsjahr mit Buchungen eine Zeile `<Jahr>: <Anzahl> Buchungen, Kopf <Hash>`; bei unterbrochener Kette mit „Kette unterbrochen ab Nr. …“ und Wichtigkeit `high`. Erst wenn der Kern sie annimmt (`202`), merkt es den Monat und schreibt `ANCHOR_SENT`; sonst versucht es den nächsten Lauf. Passen nicht alle Jahre in die 300 Zeichen des Kerns, stehen unterbrochene Ketten und die neuesten Jahre vorn. Ohne Anmeldung beim Kern sendet es nichts. Das Log enthält nur Anzahlen.

### Prüfprotokoll

Das Prüfprotokoll `audit_log` enthält nur Zeitpunkt, Konto (`sub`), Aktion, Objekt und Art der Änderung – keine Texte, Beträge, Belegnummern oder Namen. Je Buchung schreibt das Modul `ENTRY_BOOKED` (`MANUAL` bzw. `IMPORT`), je Stornobuchung `ENTRY_REVERSED` (`REVERSED`), Objekt ist die Kennung der Buchung. Dazu `RESTORE_ACK` (`settings`, `CONFIRMED`), `RECORDS_PURGED` (Jahr, `DELETED`) und `ANCHOR_SENT` (Monat, `SENT`). Entwürfe stehen nicht darin.

## Fristen

Alle Fristen stehen als Konstanten in `internal/retention` und gelten ab Erhebung der jeweiligen Daten; der tägliche Lauf löscht danach. Buchungen, Zählungen, Abschluss und Prüfvermerk bis 31.12. des Geschäftsjahres + 10 Jahre, `audit_log` 10 Jahre taggenau, Kontoauszugsfelder 90 Tage nach Erledigung (höchstens 12 Monate nach Import), Freigaben und ignorierte Vorschläge 1 Jahr, Entwürfe bar bis Tagesende, sonst 10 Tage. `retain_until` ist inklusiv; „heute“ ist der Tag in Europe/Berlin.

## Datenschlüssel

`data_key: true`: Das Modul liest `VOS_DATA_KEY_FILE` ([Datenschlüssel](../../sdk/datenschluessel.md)) und schreibt beim ersten Start mit Schlüssel einen Prüfwert (`settings.key_check`, HKDF-Zweck `finanzen key check v1`). Danach ist der Zustand `ok`, `key_unavailable` (keine gültige Datei) oder `key_changed` (anderer `core.key`). Noch wird nichts verschlüsselt; Kontoauszugsfelder kommen mit F7a.

## Pflicht-Endpunkte

`/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`) hinter dem Aufruf-Token des Kerns. Für ein Konto nennt die Auskunft seine `*_by_sub`-Bezüge (ohne Beträge und Namen; Kategorien mit Kennung und Schlüssel, Kostenstellen nur mit Kennung), seine Buchungen (`id`, `doc_no`), seine offenen Entwürfe (`id`, `created_at`), die Untergrenzen, die es gesetzt hat, und seine Zeilen in `audit_log`; die Löschung löscht seine Entwürfe und leert die `*_by_sub`-Spalten außerhalb der Buchungen (auch `number_floors.set_by_sub`), `audit_log` und Buchungen bleiben bis zum Ende der Frist (`retained: ["audit_log", "entries"]`, Buchungen als Aufzeichnung nach § 147 AO, lit. c). Mitglieder (`subject_kind=member`) haben keine Daten.

## Betrieb

| Variable | Bedeutung |
| --- | --- |
| `FINANZEN_ADDR` | Adresse, Vorgabe `:8080` |
| `FINANZEN_DATA` | Ordner der Datenbank `finanzen.db`, Vorgabe `/data` |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE` | Anmeldung und Rückweg zum Kern |
| `VOS_DATA_KEY_FILE`, `VOS_RESTORED_AT_FILE` | Datenschlüssel und Restore-Markierung des Supervisors |

Image: `docker build -f modules/finanzen/Dockerfile -t vereinos-finanzen .` (aus der Wurzel des Repositorys; `scratch`, Nutzer 65532, read-only, mit der Oberfläche, `LICENSE-3RD-PARTY` und `sbom.cdx.json` samt npm-Paketen). Der Image-Test läuft mit `VOS_FINANZEN_IMAGE_TEST=1`.
