# Modul Beiträge

Beitragssätze, Ermäßigungen und Zahler der Mitglieder – das Nebenbuch „Mitgliedsbeiträge“ nach dem [Konzept](../../docs/konzept-beitraege.md). Stand: **B1a**, das Gerüst mit Backend, **noch ohne Oberfläche** (die kommt mit B4a). Sollstellung (B1b), Mandate (B2a/B2b) und Einzug (B3a/B3b) folgen.

## Noch nicht im Release

Das Modul steht in [`packaging/unreleased-modules`](../../packaging/unreleased-modules). Solange es dort steht,

- nimmt `packaging/write-catalog` es nicht in den Modul-Katalog des Pakets auf (Vereine sehen es unter *Verwaltung → Module* nicht),
- baut und veröffentlicht `scripts/release` kein Image dafür, und `packaging/write-pins` verlangt (und duldet) keinen Digest in `packaging/module-images.json`.

`./scripts/check` prüft es trotzdem ganz: Manifest (`vos module validate`), Bau-Eingaben (`TestDockerfileInputs`), Go-Tests. Mit B4a wird die Zeile entfernt; dann baut der nächste Release das Image.

## Was es kann

- **Einstellungen** (`GET`/`PUT /api/settings`): anteilige Beiträge bei Eintritt (`proration`: `FULL`, `MONTHS` (Vorgabe), `NEXT`), Vorlauf des Einzugs in Bankarbeitstagen (`lead_days` 1–10, Vorgabe 2), Frist der Vorabankündigung (`prenotice_days` 1–60, Vorgabe 14), Präfix der Mandatsreferenzen (`mandate_prefix` `A–Z`/`0–9`, 1–10 Zeichen, oder `null`).
- **Beitragssätze** (`/api/fee-rates`): Betrag in Cent (0–10⁷) und Rhythmus (`YEAR`, `HALF`, `QUARTER`, `MONTH`) einer Beitragsart des Kerns ab einem Monatsersten, Fälligkeit in Tagen nach Beginn des Zeitraums (höchstens Länge − 1: 364, 180, 89, 27). Je Beitragsart und Stichtag ein Satz (`409 conflict`); eine Beitragsart, die der Kern nicht kennt, ergibt `422 unknown_fee_type`.
- **Ermäßigungen** (`/api/reductions`): Name (1–64 Zeichen), Prozent (1–100) oder fester Betrag in Cent (1–10⁷), ob ein Nachweis nötig ist. Eine Ermäßigung, die ein Mitglied hat, lässt sich nicht löschen (`409 in_use`); „Nachweis nötig“ lässt sich nicht abschalten, solange ein Mitglied ein Prüfdatum dazu hat (`409 in_use`).
- **Ermäßigungen je Mitglied** (`/api/member-reductions`, `?member=`): Mitglied (Pseudonym aus dem Register, sonst `422 unknown_member`), Ermäßigung (`422 unknown_reduction`), gültig von/bis (offen ohne `valid_to`), „Nachweis geprüft am“ nur bei Ermäßigungen mit Nachweis. Je Mitglied höchstens eine Ermäßigung zur gleichen Zeit (`409 overlap`).
- **Zahler** (`/api/payers`, `?member=`; `PUT`/`DELETE /api/payers/{member}`): ohne `payer_member` zahlt das Mitglied selbst, sonst ein anderes Mitglied; Zahlweg `DEBIT` oder `TRANSFER`. Ketten gibt es nicht (`409 payer_chain`): Wer für andere zahlt, hat selbst keinen Zahler. Gespeichert wird, welches Konto die Zeile zuletzt geändert hat (`updated_by_sub`).

Fehler kommen als `{"error":"<code>"}`. Lesen braucht `beitraege.lesen`, Schreiben `beitraege.verwalten`, `PUT /api/settings` `beitraege.einrichten`; `beitraege.einziehen` braucht erst B2a. Schreibende Anfragen müssen von der Adresse des Moduls kommen (`Origin`), Bodys sind höchstens 64 KiB groß. Andere Pfade als `/api`, `/vos`, `/login`, `/callback` und `/logout` ergeben `404`.

**Prüfung gegen den Kern:** Beitragsarten und Pseudonyme liest das Modul über den Rückweg (`GET /api/v1/module/departments` und `/register`, mit ETag, bei Bedarf, höchstens alle 30 Sekunden, ein unbekanntes Pseudonym frühestens nach 2 Sekunden neu). Ist der Kern nicht erreichbar, ergeben Anlegen und Ändern von Sätzen, Ermäßigungen je Mitglied und Zahlern `503 core_unavailable` und schreiben nichts; Lesen geht weiter. Ausnahme: Hat das Modul die betroffenen Kennungen in den letzten 30 Sekunden beim Kern bestätigt, gilt diese Bestätigung noch und das Schreiben geht durch. Ein gelöschtes Mitglied (`/vos/erase`) fällt sofort aus dieser Bestätigung heraus.

## Umgebung

| Variable | Bedeutung |
| --- | --- |
| `BEITRAEGE_ADDR` | Adresse des Servers, Standard `:8080` |
| `BEITRAEGE_DATA` | Ordner der Datenbank `beitraege.db`, Standard `/data` |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE`, `VOS_MODULE_ID`, `VOS_MODULE_VERSION` | vom Supervisor, siehe [Supervisor](../../docs/supervisor.md) |

Ohne Anmelde-Konfiguration antworten `/login` und `/api` mit `503 not_configured`.

## Daten

SQLite mit eigener Migrationstabelle `schema_migrations`, alle Tabellen `STRICT`, IDs als UUIDv4, Beträge in Cent. Zweck und Frist jeder Datenart: [Verarbeitungsverzeichnis](../../docs/datenschutz/beitraege.md). Mitglieder kennt das Modul nur unter ihrem Pseudonym.

## Image und Tests

```sh
docker build -f modules/beitraege/Dockerfile -t vereinos-beitraege .
./scripts/go-run go test ./modules/beitraege/...
# Image bauen und read-only als 65532 starten (Docker, Linux):
VOS_BEITRAEGE_IMAGE_TEST=1 go test -run TestImage ./modules/beitraege/cmd/beitraege
```
