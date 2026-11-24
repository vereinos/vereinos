# Modul Spenden

Zuwendungsbestätigungen für den Verein nach dem [Konzept](../../docs/konzept-spenden.md). Stand: **S1a**, noch ohne Oberfläche – Vereinsdaten, Bescheide des Finanzamts mit der Fristregel nach § 63 Abs. 5 AO, Benachrichtigung vor Ablauf, die Fristen aller späteren Belege und die Pflicht-Endpunkte. Spender und Zuwendungen kommen mit S1b, Bestätigungen mit S2a, die Oberfläche mit S4a/S4b. Datenschutz: [Verarbeitungsverzeichnis](../../docs/datenschutz/spenden.md).

Noch nicht freigegeben: `spenden` steht in `packaging/unreleased-modules`, kommt also nicht in den Katalog und bekommt bei `scripts/release` kein Image.

## Rechte

| Recht | Darf | Rollenvorschlag |
| --- | --- | --- |
| `spenden.lesen` | Einstellungen, Bescheide und ihren Stand ansehen | Kassenwart, Vorstand, `spenden-lesen` |
| `spenden.verwalten` | ab S1b: Spender und Zuwendungen erfassen | Kassenwart |
| `spenden.bestaetigen` | ab S2a: Bestätigungen ausstellen | Kassenwart |
| `spenden.einrichten` | Vereinsdaten speichern, Bescheide eintragen und löschen | Kassenwart, Vorstand |

Alle setzen `spenden.lesen` voraus. Die Rechte kommen nur aus dem ID-Token des Kerns; Gast-Rechte gibt es nicht.

## API

JSON, Fehler als `{"error":"<code>"}`, Body höchstens 64 KiB (`413 too_large`), schreibende Anfragen nur mit dem `Origin` des Moduls (`403`). Ohne Sitzung `401`, ohne Recht `403`.

- `GET /api/settings` (`spenden.lesen`): `club_name`, `club_address` (`street`, `postcode`, `city`), `tax_office`, `tax_number`, `signer_name`, `notify_role` (Vorgabe `vorstand`), `updated_at`; dazu `key_state` (`ok`, `key_unavailable`, `key_changed`) und `restore_pending` (die Daten wurden nach der letzten Bestätigung aus einem Backup zurückgespielt; bestätigt wird ab S2a). Ungespeicherte Felder sind `null`.
- `PUT /api/settings` (`spenden.einrichten`): Pflicht sind `club_name` (1–200 Zeichen), `club_address` (je 1–100) und `tax_office` (1–100); frei `tax_number` (1–30), `signer_name` (1–100) und `notify_role` (Kennung einer Rolle, `null` = `vorstand`). Texte werden getrimmt, Steuerzeichen und unbekannte Felder ergeben `400 invalid`. Eine `notify_role` prüft das Modul gegen das Rollenverzeichnis des Kerns: unbekannt `422 unknown_role`, Kern nicht erreichbar `503 core_unavailable`. Jede Änderung schreibt `SETTINGS_CHANGED` ins Prüfprotokoll.
- `GET /api/exemptions` (`spenden.lesen`): alle Bescheide, neueste zuerst: `id`, `kind` (`FREISTELLUNG`, `ANLAGE_KST`, `FESTSTELLUNG_60A`), `office`, `issued_on`, `period_to` (letzter Veranlagungszeitraum, ein Jahr), `purposes`, `created_at`.
- `POST /api/exemptions` (`spenden.einrichten`): `kind`, `office` (1–100), `issued_on` (nicht in der Zukunft, Tag in Europe/Berlin), `period_to` (frei, nicht nach dem Jahr von `issued_on`), `purposes` (1–20 Texte, je 1–200 Zeichen); sonst `400 invalid`. Antwort `201` mit dem Bescheid.
- `DELETE /api/exemptions/{id}` (`spenden.einrichten`): für Erfassungsfehler; `204`, unbekannt `404`. Ab S2a `409 in_use`, wenn eine Bestätigung den Bescheid nutzt.
- `GET /api/exemptions/status` (`spenden.lesen`): `state` (`missing`, `ok`, `expiring`, `expired`), `valid_until` (letzter Tag, an dem Bestätigungen gehen), `warn_from` (Beginn von `expiring`) und `basis_id` (der Bescheid, auf dem es beruht); ohne Bescheid alle drei `null`. Die Regel steht im [Verarbeitungsverzeichnis](../../docs/datenschutz/spenden.md#fristregel-des-bescheids-63-abs-5-ao) und in `internal/exemption`.

Bescheide und Vereinsdaten erscheinen im Prüfprotokoll ohne Inhalte (`EXEMPTION_CHANGED`/`CREATED`, `DELETED`; `SETTINGS_CHANGED`/`CREATED`, `CHANGED`).

## Täglicher Lauf

Beim Start und dann alle 24 Stunden:

- Ist der Stand `expiring` oder `expired`, sendet das Modul `spenden.exemption` an die Rolle `notify_role` mit dem Schlüssel `spenden-exemption-<Zustand>-<valid_until>` (bei `expired` mit Wichtigkeit `high`), aber nur, wenn sich der Schlüssel vom zuletzt gesendeten (`notice_key`) unterscheidet. Erst nach `2xx` merkt es sich den Schlüssel; nach einem Fehler versucht es der nächste Lauf erneut.
- Er löscht Einträge im Prüfprotokoll, die älter als 2 Jahre sind (`internal/retention`).
- Im Log stehen nur Zustand, Statuscodes und Anzahlen.

## Datenschlüssel

`data_key: true`: Das Modul liest `VOS_DATA_KEY_FILE` ([Datenschlüssel](../../sdk/datenschluessel.md)) und schreibt beim ersten Start mit Schlüssel einen Prüfwert (`settings.key_check`, HKDF-Zweck `spenden key check v1`). Danach ist der Zustand `ok`, `key_unavailable` (keine gültige Datei) oder `key_changed` (anderer `core.key`). S1a verschlüsselt noch nichts; die Sperren kommen mit S2a. Bis `sdk/vosdatakey` (Job X1a) auf `main` ist, steht dieselbe Schnittstelle (`Load`, `New`, `Check`) in `internal/datakey`.

## Pflicht-Endpunkte

`/vos/health`, `/vos/export`, `/vos/erase`, `/vos/records` (`vos-records.v2`) hinter dem Aufruf-Token des Kerns. Für ein Konto nennt die Auskunft die eingetragenen Bescheide (Kennung, Art, Datum), wann es die Vereinsdaten zuletzt gespeichert hat und seine Zeilen im Prüfprotokoll; die Löschung leert `created_by_sub` und `updated_by_sub`, das Prüfprotokoll bleibt bis zum Ende der Frist (`retained: ["audit"]`). Mitglieder (`subject_kind=member`) haben noch keine Daten.

## Betrieb

| Variable | Bedeutung |
| --- | --- |
| `SPENDEN_ADDR` | Adresse, Vorgabe `:8080` |
| `SPENDEN_DATA` | Ordner der Datenbank `spenden.db`, Vorgabe `/data` |
| `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE` | Anmeldung und Rückweg zum Kern |
| `VOS_DATA_KEY_FILE`, `VOS_RESTORED_AT_FILE` | Datenschlüssel und Restore-Markierung des Supervisors |

Image: `docker build -f modules/spenden/Dockerfile -t vereinos-spenden .` (aus der Wurzel des Repositorys; `scratch`, Nutzer 65532, read-only, mit `LICENSE-3RD-PARTY` und `sbom.cdx.json`). Der Image-Test läuft mit `VOS_SPENDEN_IMAGE_TEST=1`.
