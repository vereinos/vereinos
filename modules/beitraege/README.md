# Modul Beiträge

Beitragssätze, Ermäßigungen und Zahler der Mitglieder – das Nebenbuch „Mitgliedsbeiträge“ nach dem [Konzept](../../docs/konzept-beitraege.md). Stand: **B4a**, Backend mit Sollstellung, Storno/Korrektur, Zahlungen von Hand und offenen Posten, dazu die Oberfläche für Sollliste, Sollstellung, Beitragssätze, Ermäßigungen und Zahler. Zahlungen und offene Posten in der Oberfläche und der Einrichtungs-Assistent kommen mit B4b, Mandate (B2a/B2b) und Einzug (B3a/B3b) danach.

## Oberfläche

Die Oberfläche (`web/beitraege`, React, gebaut nach `internal/webui/static`) läuft unter der Adresse des Moduls, mit der Leiste und dem Modul-Menü des Kerns (`<vos-topbar>`, `<vos-nav>`), am Handy als Karten, ab 840 px als Tabellen:

- **Sollliste** (`/`): je Mitglied, Beitragsart und Zeitraum Soll, Ist, Saldo und Fälligkeit, gefiltert nach Zeitraum (Jahr, Halbjahr, Quartal, Monat; ein Jahr zeigt auch die kürzeren Zeiträume darin), Abteilung, Beitragsart und Stand, je 100 Zeilen mit „Mehr laden“. Namen kommen live aus dem Register; ein unbekanntes oder gesperrtes Pseudonym erscheint als „gelöschtes Mitglied“.
- **Sollstellung** (`/charge-run`, nur `beitraege.verwalten`): Vorschau mit Anzahl, Summe, Summen je Abteilung und Hinweisen mit Namen, dann ein Bestätigungsdialog und der Lauf mit `expect` aus der Vorschau. Bei `409 preview_changed` legt sie nichts an, sagt das und zeigt die neue Vorschau, die wieder bestätigt werden muss.
- **Beitragssätze** (`/rates`), **Ermäßigungen** (`/reductions`) und **Zahler** (`/payers`): Anlegen, Ändern und Löschen in Dialogen; Fehler (`409 conflict`, `in_use`, `overlap`, `payer_chain`, `422`, `503 core_unavailable`) stehen mit eigenem Text im Dialog, der offen bleibt. Beträge werden in Euro mit Komma eingegeben und als Cent gesendet.

Ohne `beitraege.verwalten` zeigen die Seiten nur Daten, ohne `beitraege.lesen` „Kein Zugriff“; geprüft wird jede Route auf dem Server. Jede Seite verlinkt ihren Abschnitt der Hilfe des Kerns (`docs/hilfe/<sprache>/beitraege.md`). Texte gibt es auf Deutsch und Englisch. Der Service Worker hält nur die Hülle (index.html, `assets/`, Symbol), nie eine Antwort von `/api`; ohne Netz lädt und speichert die Oberfläche nichts. Die Hülle ist `no-store`, `assets/` `immutable`; Hülle und App-Routen tragen eine CSP ohne fremde Hosts (nur der Kern für Leiste und Menü) und ohne `unsafe-inline`. `/api`, `/vos`, `/login`, `/callback` und `/logout` fallen nie auf die Hülle zurück; ohne Build antwortet `/` mit `404 ui_not_built`.

### Entwicklung der Oberfläche

```sh
cd web && pnpm install                                # einmalig
cd web && pnpm --filter @vereinos/beitraege dev       # Vite auf http://localhost:5176
cd web && pnpm build                                  # baut alle Oberflächen, die Beiträge nach modules/beitraege/internal/webui/static/
./scripts/browsercheck --module beitraege             # Browserprüfung (docs/browserpruefung.md)
```

Der Dev-Server leitet `/api`, `/login`, `/callback` und `/logout` an das Modul weiter (`VOS_BEITRAEGE_DEV_SERVER`, Standard `http://127.0.0.1:8080`). Nach `pnpm build` das Modul neu übersetzen und starten: Es bettet `static/` ein. `./scripts/check` prüft über `pnpm -r` Typen und Tests mit (vitest mit jsdom, `fetch` gegen ein nachgebautes Modul in `src/test/fake-server.ts`).

## Was es kann

- **Für die Seiten** (alle mit `beitraege.lesen`): `GET /api/me` (Rechte der Sitzung und Adresse des Kerns, keine Namen), `GET /api/fee-types` (Beitragsarten des Kerns mit Abteilungsname und dem Satz, der heute gilt, `current_rate`, sonst `null`), `GET /api/members` (`member`, `given_name`, `family_name`, `member_number` aus dem Register, live aus dem Zwischenspeicher im Arbeitsspeicher, nichts wird gespeichert; ist der Kern nicht erreichbar oder antwortet mit 5xx, antwortet der Zwischenspeicher höchstens 15 Minuten nach dem letzten erfolgreichen Abruf; danach, bei jeder anderen Fehlerantwort des Kerns (etwa 401, 403) und mit leerem Zwischenspeicher `503 core_unavailable`, und der Zwischenspeicher wird verworfen).

- **Einstellungen** (`GET`/`PUT /api/settings`): anteilige Beiträge bei Eintritt (`proration`: `FULL`, `MONTHS` (Vorgabe), `NEXT`), Vorlauf des Einzugs in Bankarbeitstagen (`lead_days` 1–10, Vorgabe 2), Frist der Vorabankündigung (`prenotice_days` 1–60, Vorgabe 14), Präfix der Mandatsreferenzen (`mandate_prefix` `A–Z`/`0–9`, 1–10 Zeichen, oder `null`).
- **Beitragssätze** (`/api/fee-rates`): Betrag in Cent (0–10⁷) und Rhythmus (`YEAR`, `HALF`, `QUARTER`, `MONTH`) einer Beitragsart des Kerns ab einem Monatsersten, Fälligkeit in Tagen nach Beginn des Zeitraums (höchstens Länge − 1: 364, 180, 89, 27). Je Beitragsart und Stichtag ein Satz (`409 conflict`); eine Beitragsart, die der Kern nicht kennt, ergibt `422 unknown_fee_type`.
- **Ermäßigungen** (`/api/reductions`): Name (1–64 Zeichen), Prozent (1–100) oder fester Betrag in Cent (1–10⁷), ob ein Nachweis nötig ist. Eine Ermäßigung, die ein Mitglied hat, lässt sich nicht löschen (`409 in_use`); „Nachweis nötig“ lässt sich nicht abschalten, solange ein Mitglied ein Prüfdatum dazu hat (`409 in_use`).
- **Ermäßigungen je Mitglied** (`/api/member-reductions`, `?member=`): Mitglied (Pseudonym aus dem Register, sonst `422 unknown_member`), Ermäßigung (`422 unknown_reduction`), gültig von/bis (offen ohne `valid_to`), „Nachweis geprüft am“ nur bei Ermäßigungen mit Nachweis. Je Mitglied höchstens eine Ermäßigung zur gleichen Zeit (`409 overlap`).
- **Zahler** (`/api/payers`, `?member=`; `PUT`/`DELETE /api/payers/{member}`): ohne `payer_member` zahlt das Mitglied selbst, sonst ein anderes Mitglied; Zahlweg `DEBIT` oder `TRANSFER`. Ketten gibt es nicht (`409 payer_chain`): Wer für andere zahlt, hat selbst keinen Zahler. Gespeichert wird, welches Konto die Zeile zuletzt geändert hat (`updated_by_sub`).

- **Sollstellung** (`POST /api/charge-runs/preview {period}`, dann `POST /api/charge-runs {period, expect:{count, total_cents}}`): `period` ist `2027`, `2027-H1`, `2027-Q2` oder `2027-03`, das Jahr von 2000 bis zwei Jahre nach heute (Zeitzone des Vereins), sonst `400 invalid`. Je Beitragsart entstehen alle Zeiträume des Rhythmus ihres Satzes, die ganz im angefragten Zeitraum liegen (ein Jahressatz bei einem angefragten Quartal ergibt nichts); es gilt der Satz am ersten Tag des Zeitraums. Dabei ist jedes Mitglied mit einer Zugehörigkeit dieser Beitragsart im Zeitraum (`department_id` kommt aus der Zugehörigkeit; bei mehreren gilt die mit dem frühesten Beginn, ihr Beginn ist der Eintritt). Eintritt nach dem ersten Tag: `FULL` voll, `MONTHS` Betrag × Monate ab Eintrittsmonat / Monate des Zeitraums (kaufmännisch gerundet), `NEXT` kein Posten; ein Austritt im Zeitraum zählt voll. Die Ermäßigung, die am ersten Tag der Mitgliedschaft im Zeitraum gilt, wird abgezogen (Prozent: Anteil kaufmännisch gerundet; fester Betrag; nie unter 0). Fällig ist der spätere Tag aus Beginn + `due_offset_days` und Eintritt. Die Vorschau liefert `count`, `total_cents`, Summen je Abteilung und Hinweise (`fee_type_without_rate`, `member_without_payer_row`, `proof_missing_or_old` – Nachweis fehlt oder ist mehr als 12 Monate vor Beginn geprüft –, `held_skipped`) mit Anzahl und Pseudonymen. Der Lauf legt in einer Transaktion nur Schlüssel (Mitglied, Beitragsart, Zeitraum) an, die noch gar keinen Posten haben; weicht das Ergebnis von `expect` ab, kommt `409 preview_changed` und nichts wird angelegt. Ein stornierter Schlüssel entsteht nicht neu, ein Satzwechsel ändert bestehende Posten nicht. Beide lesen die Zugehörigkeiten (`GET /api/v1/module/memberships`) und das Register frisch beim Kern; Kern nicht erreichbar: `503 core_unavailable`. Fehlen von den Mitgliedern mit Posten (ohne gesperrte) mehr als 20 % und mindestens 5 in Zugehörigkeiten und Register: `409 pseudonyms_unresolved`.
- **Sollposten** (`GET /api/charges?member=&period=&fee_type_id=`, `GET /api/charges/{id}` mit Zahlungen): unveränderlich. `POST /api/charges/{id}/cancel {}` legt das Storno an (gleiche Revision, Betrag negativ; `409 already_cancelled`, `409 is_cancellation`). `POST /api/charges/{id}/correct {amount_cents, due_on?}` (`due_on` vom 2000-01-01 bis zwei Jahre nach Ende des Zeitraums) legt Storno und Neuposten mit `revision + 1` an, nur auf der höchsten nicht stornierten Revision (`409 not_latest`); der Neuposten hat `amount_cents` als Grundbetrag und keine Ermäßigung.
- **Zahlungen** (`POST /api/payments {charge_id, amount_cents, paid_on, method, note?}`): `method` `TRANSFER`, `CASH` oder `OTHER`, Betrag 1–10⁷ Cent, `paid_on` vom 2000-01-01 bis ein Jahr nach heute, Notiz höchstens 200 Zeichen; nicht auf ein Storno (`409 is_cancellation`), unbekannter Posten `422 unknown_charge`. **Verrechnung** (`POST /api/offsets {from_charge_id, to_charge_id, amount_cents}`): Zahlungspaar `OFFSET` −x/+x mit heutigem Datum (Zeitzone des Vereins) zwischen zwei Posten desselben Mitglieds (`409 different_members`); am Ursprung muss Guthaben, am Ziel Offenes von mindestens x sein (`409 insufficient`). **Erstattung** (`POST /api/refunds {charge_id, amount_cents, paid_on}`): negative Zahlung `REFUND`, `paid_on` wie bei Zahlungen, Guthaben ≥ Betrag (`409 insufficient`).
- **Offene Posten** (`GET /api/open-items?state=open|credit|all&department=&period=&within=&fee_type_id=&member=&limit=&after=`, Vorgabe `open`): je Schlüssel Soll (`charged_cents`), Ist (`paid_cents`), Saldo (`balance_cents`, > 0 offen, < 0 Guthaben), `due_on`, `department_id` und `current_charge_id` (höchste nicht stornierte Revision, `null` wenn alles storniert ist). Zahlungen auf älteren Revisionen zählen mit. `period` nimmt genau diesen Zeitraum, `within` jeden Zeitraum, der ganz darin liegt (`2027` auch `2027-Q2` und `2027-03`). Alle Filter wirken in SQL. Die Antwort ist `{items, next}`, sortiert nach Fälligkeit, Mitglied, Beitragsart und Zeitraum, je Seite `limit` Zeilen (1–500, Vorgabe 100, sonst `400 invalid`); `next` ist der Cursor für `after` der nächsten Seite, `null` auf der letzten.
- **Gesperrte Mitglieder:** Löscht der Kern ein Mitglied mit Posten (`/vos/erase`), bleiben Posten und Zahlungen, und das Mitglied ist gesperrt: Die Sollstellung überspringt es, eine Korrektur ergibt `409 member_held`; Storno, Zahlung, Verrechnung und Erstattung bleiben möglich.
- **Aufbewahrung:** Posten und Zahlungen bekommen beim Anlegen `retain_until` (31.12. des Jahres, das `RetainYears` Jahre nach dem spätesten Datum aus Erstellung und Fälligkeit bzw. Zahltag liegt; Prüfpunkt R6 im [Verarbeitungsverzeichnis](../../docs/datenschutz/beitraege.md#prüfpunkt-r6)). Trigger in der Datenbank verhindern jede Änderung (außer `created_by_sub` → `NULL` bei Löschung des Kontos) und jedes Löschen vor dieser Frist. Ein täglicher Fristlauf löscht einen Schlüssel samt Zahlungen erst, wenn alle seine Zeilen abgelaufen sind, danach Sperren ohne Posten.

Beträge rechnet der Server als `int64` mit Überlaufprüfung. Fehler kommen als `{"error":"<code>"}`. Lesen braucht `beitraege.lesen`, Schreiben und die Vorschau der Sollstellung `beitraege.verwalten`, `PUT /api/settings` `beitraege.einrichten`; `beitraege.einziehen` braucht erst B2a. Schreibende Anfragen müssen von der Adresse des Moduls kommen (`Origin`), Bodys sind höchstens 64 KiB groß. Unbekannte Pfade unter `/api`, `/vos`, `/login`, `/callback` und `/logout` ergeben `404`; alle anderen gehören der Oberfläche.

**Prüfung gegen den Kern:** Beitragsarten und Pseudonyme liest das Modul über den Rückweg (`GET /api/v1/module/departments` und `/register`, mit ETag, bei Bedarf, höchstens alle 30 Sekunden, ein unbekanntes Pseudonym frühestens nach 2 Sekunden neu). Ist der Kern nicht erreichbar, ergeben Anlegen und Ändern von Sätzen, Ermäßigungen je Mitglied und Zahlern `503 core_unavailable` und schreiben nichts; Lesen geht weiter. Ausnahme: Hat das Modul die betroffenen Kennungen in den letzten 30 Sekunden beim Kern bestätigt, gilt diese Bestätigung noch und das Schreiben geht durch. Ein gelöschtes Mitglied (`/vos/erase`) fällt sofort aus dieser Bestätigung heraus. Die Zugehörigkeiten (`/memberships`, `core.memberships.read`) liest die Sollstellung bei jeder Vorschau und jedem Lauf vollständig neu und behält sie nicht zwischen zwei Läufen, darum ohne ETag; das Register liest sie dabei ebenfalls neu (mit ETag je Seite).

## Umgebung

| Variable | Bedeutung |
| --- | --- |
| `BEITRAEGE_ADDR` | Adresse des Servers, Standard `:8080` |
| `BEITRAEGE_DATA` | Ordner der Datenbank `beitraege.db`, Standard `/data` |
| `VOS_TIMEZONE` | Zeitzone des Vereins als IANA-Name (Standard `Europe/Berlin`, wie im Kern); darin zählt „heute“ (Datum der Verrechnung, spätester Zahltag). Ein ungültiger Name oder `Local` bricht den Start ab, es gibt keinen Rückfall auf UTC. Die Zone steht in der Log-Zeile `listening` (`zone=…`) |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE`, `VOS_MODULE_ID`, `VOS_MODULE_VERSION` | vom Supervisor, siehe [Supervisor](../../docs/supervisor.md) |

Ohne Anmelde-Konfiguration antworten `/login` und `/api` mit `503 not_configured`.

## Daten

SQLite mit eigener Migrationstabelle `schema_migrations`, alle Tabellen `STRICT`, IDs als UUIDv4, Beträge in Cent. Zweck und Frist jeder Datenart: [Verarbeitungsverzeichnis](../../docs/datenschutz/beitraege.md). Mitglieder kennt das Modul nur unter ihrem Pseudonym.

## Image und Tests

```sh
docker build -f modules/beitraege/Dockerfile -t vereinos-beitraege .
./scripts/go-run go test ./modules/beitraege/...
# Image bauen (mit Oberfläche) und read-only als 65532 starten (Docker, Linux):
VOS_BEITRAEGE_IMAGE_TEST=1 go test -run TestImage ./modules/beitraege/cmd/beitraege
```
