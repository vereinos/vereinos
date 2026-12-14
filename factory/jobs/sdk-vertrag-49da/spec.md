# SDK: Vertrag für `/vos/export`, `/vos/erase`, `/vos/records` (Teil a)

## Ziel
Imkerei und Chat liefern heute verschiedene Formen: Export mal mit `data`-Hülle (Chat), mal flach (Imkerei); Verarbeitungsverzeichnis mal je Tabelle (Imkerei), mal je Datenart mit einem Zweck (Chat); Fehler mal `{"error":"…"}`, mal `{statusCode,message,error}`. Der Kern kann so weder Auskunft (#23), Löschung mit Protokoll (#24) noch das Verarbeitungsverzeichnis (#25) einsammeln. Danach gibt es versionierte JSON-Schemas in `sdk/contracts/`, eine Beschreibung in `sdk/`, eine Konformitätsprüfung als Go-Paket in `sdk/`, und beide Module bestehen sie.

**Schnitt:** Dieser Job macht nur Teil a (Vertrag, Schema, Konformitätstest, beide Module angepasst). Teil b (gemeinsames Token-/OIDC-Paket) kommt später: Er berührt Anmeldung und Sitzungen beider Module (sicherheitskritisch, ca. 1 500 Zeilen mit Tests, verschiedene APIs `VerifyCall` vs. `CallGuard`, verschiedene ID-Token-Claims) und kollidiert mit dem parallelen Job imkerei-zeitzone-6290. Die DSGVO-Jobs #23–#25 brauchen nur Teil a.

## Umfang
- **Schemas** (JSON Schema 2020-12, `additionalProperties: false` in den Hüllen, Stil wie `tile.v1.json`):
  - `sdk/contracts/vos-export.v1.json`: `{"contract":"vos-export.v1","module":"<id>","data":{…},"files":[…]}`. `data` ist ein Objekt in freier Form des Moduls (Schlüssel camelCase oder snake_case egal, Inhalt nicht vom Kern geprüft). `files` optional: `[{"id":"<string>","name","type","size","sha256"}]`; der Inhalt kommt über `GET /vos/export/files/{id}?subject=…` (optional, nur wenn `files` nicht leer).
  - `sdk/contracts/vos-erase.v1.json`: Antwort `{"contract":"vos-erase.v1","module":"<id>","status":"erased","retained":["<record-id>",…]}`. `retained` (Pflicht, ggf. leer) nennt die IDs aus `/vos/records`, deren Daten zum Subject wegen gesetzlicher Pflicht bleiben (Art. 17 Abs. 3), ohne Inhalte.
  - `sdk/contracts/vos-records.v1.json`: `{"contract":"vos-records.v1","module":"<id>","records":[{"id","storage","purpose","data_categories","data_subjects","legal_basis","retention","retention_days","recipients"}]}`; Texte als `{"de","en"}` (beide Pflicht, nicht leer); `id` `^[a-z0-9][a-z0-9_.-]{0,63}$`, eindeutig; `storage` Tabelle oder `memory`/`browser`/`external`; `retention_days` ganze Zahl ≥ 0 oder `null` (ereignisgebunden).
  - `sdk/contracts/vos-error.v1.json`: `{"error":"<code>"}`, Codes `subject_required`, `not_found`, `method_not_allowed`, `internal`, `unavailable`. Nie Subject, Inhalt oder Grund im Text.
- **Regeln** (neuer Abschnitt „Formen der Antworten“ in `sdk/pflicht-endpunkte.md`):
  - Methoden: `GET /vos/export`, `POST /vos/erase` (ohne Body), `GET /vos/records`; andere Methode → `405` mit `Allow` und `method_not_allowed`. Unbekannter Pfad unter `/vos/` → `404 not_found`. Token-Prüfung bleibt zuerst (`401` wie bisher).
  - `subject`: genau ein Query-Parameter, 1–256 Zeichen, sonst `400 subject_required`. Unbekanntes oder unmöglich geformtes Subject: `200` mit derselben Form (leeres `data`-Gerüst bzw. `erased`, `retained: []`) – kein Rückschluss auf Existenz.
  - `erase` ist idempotent und synchron: `200` erst, wenn gelöscht ist; zweiter Aufruf liefert dieselbe Antwort. Bei Fehler `500 internal`, der Kern darf wiederholen. Danach liefert `export` nur noch die in `retained` genannten Daten.
  - Header: `Content-Type: application/json`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`.
  - Zeitlimits/Größen (Kern setzt sie in #23/#24 durch): Antwort binnen 30 s (`modcall.TotalTimeout`), Header binnen 15 s; Export-JSON höchstens 32 MiB, Records höchstens 1 MiB, Erase-Antwort höchstens 64 KiB.
  - Versionierung: Feld `contract` ist Pflicht; inkompatible Änderung = neues `…v2`-Schema daneben, `v1` bleibt gültig. Additive Felder nur in `data`.
- **Go-Paket `sdk/vosconform`** (nur Standardbibliothek, von Modulen importierbar): eingebettete Schemas (`embed` aus `sdk/contracts`), `Validate(contract string, body []byte) error` für die genutzte Schema-Teilmenge (Vorbild `checkSchema` in `core/internal/topbar/admin_test.go`, hierher übernommen, nicht dort entfernt) und `Run(t, Call, Options)`: führt die Prüfungen aus den Akzeptanzkriterien gegen ein Modul aus. `Call func(method, target string) *http.Response` stellt das Modul (signiert mit seinem Test-Helfer: Imkerei `vostest`, Chat `fakecore`/`vostoken`-Test); `Options` nennt ein Subject mit Testdaten und eines ohne.
- **Imkerei** (`modules/imkerei/internal/api/vos.go`, `vos_test.go`, README): Export-Felder unter `data` verschieben, `contract` setzen; Erase-Antwort auf `erased` + `retained` (`["medicine_record_holds"]`, wenn nach dem Löschen `heldMedicineRecords` des Exports nicht leer ist, sonst `[]` – über die bestehende `Store.Export`, **ohne Änderung am Paket `store`**); Records mit `contract` und `retention_days` (Zahl, wo fest, sonst `null`); `/vos/*`-Fehler auf `vos-error.v1`; `405` für falsche Methode.
- **Chat** (`modules/chat/internal/vos/vos.go`, `vos_test.go`, README): `contract` ergänzen; `files` aus den eigenen Uploads füllen (IDs als String); Erase `retained: []`; `RecordsDoc` auf `vos-records.v1` umstellen (eine Zeile je bisheriger `DataKind`, Zweck/Rechtsgrundlage/Empfänger je Zeile, `storage` passend, `retention_days` wie bisher bzw. `null`); `405` statt `404` bei falscher Methode.
- Je Modul ein Test, der `vosconform.Run` aufruft. Annahme: keine Kern-Änderung, keine Kern-Migration; `/vos/health` bleibt unverändert.

## Nicht im Umfang
Gemeinsames Token-/OIDC-Paket (Teil b); Einsammeln durch den Kern (#23/#24/#25, Issues bleiben offen); `/vos/health`-Schema; TypeScript-Variante; Pflichtprüfung in `vos module validate`; Imkerei-Stellen des Jobs imkerei-zeitzone-6290 (`markOverdue`, due-today, `Store.Location`, Paket `store`).

## Akzeptanzkriterien
1. Die vier Schemas sind gültiges JSON Schema 2020-12 mit `$id` unter `…/sdk/contracts/`; `vosconform.Validate` hat tabellengetriebene Tests mit je einem gültigen und mehreren ungültigen Beispielen (fehlendes `contract`, falsche Version, Zusatzfeld in der Hülle, `de` leer, doppelte Record-ID).
2. `vosconform.Run` prüft und beide Module bestehen: `GET /vos/records` passt zu `vos-records.v1`, `module` = Manifest-ID.
3. `GET /vos/export?subject=<mit Daten>` passt zu `vos-export.v1`, `data` nicht leer; mit unbekanntem und mit 300 Zeichen langem Subject: `200`/`400` wie spezifiziert, unbekanntes Subject gleiche Hüllenform.
4. `POST /vos/erase` zweimal hintereinander: beide `200`, Körper byteweise gleich, passt zu `vos-erase.v1`; jede ID in `retained` steht in `/vos/records`.
5. Nach `erase` enthält `export` keine Daten außer denen der `retained`-Records (Chat: `data` leer bzw. Gerüst; Imkerei: nur `heldMedicineRecords`, Test mit einer gesperrten Behandlung ergibt `retained: ["medicine_record_holds"]`).
6. Ohne `subject`, mit zwei `subject`: `400 {"error":"subject_required"}`; `GET /vos/erase` und `POST /vos/export`: `405` mit `Allow`; `/vos/unbekannt`: `404 not_found`; alle mit `vos-error.v1` und `Cache-Control: no-store`.
7. Chat: jede Datei in `files` ist über `/vos/export/files/{id}` abrufbar, eine fremde ID ergibt `404`.
8. `sdk/vosconform` importiert nichts aus `core/` oder `modules/`; kein Modul importiert `core/internal` (bestehende Prüfung bleibt grün).
9. `sdk/pflicht-endpunkte.md` und beide READMEs beschreiben die neuen Formen; Imkerei-README Zeile `/vos/export` zeigt die Hülle.

## Sicherheit & Datenschutz
- Formen verraten nicht, ob ein Subject existiert (gleiche Hülle, gleiche Statuscodes). Fehlertexte nur als Code.
- Logs: weiterhin nur Pfad ohne Query, nie Subject, Token oder Inhalte; Tests prüfen das nicht neu, Änderungen dürfen es nicht aufweichen.
- `retained` enthält nur Record-IDs, keine Daten oder Mengen.
- Export enthält wie bisher keine Kennungen anderer Personen (Imkerei-Helfer ohne `sub`).
- Modulgrenze: `sdk/vosconform` ist Teil des Vertrags; Module importieren nur `sdk/`.

## Vorbild
YunoHost-Paketprüfung (package_check): ein gemeinsamer Prüflauf, den jedes Paket bestehen muss, statt Prüfungen je Paket. Übernommen als `vosconform.Run`.

## Später
- Teil b: gemeinsames Go-Paket `sdk/vosauth` (Aufruf-Token nach `sdk/pflicht-endpunkte.md`, JWKS-Cache, ID-Token-Prüfung, OIDC-Code-Flow) gegen die Testvektoren `sdk/testdata/vos-call`; Imkerei `vosauth`/`session` und Chat `vostoken`/`login` darauf umstellen (nach imkerei-zeitzone-6290).
- TypeScript-Referenz für Validierung und Token-Prüfung.
- `/vos/health`-Schema (`status`, `version`) vereinheitlichen.
- `vos module validate` bzw. Repository-Aufnahme verlangt bestandene Konformität.
- Core-Tests (`topbar`) auf `sdk/vosconform.Validate` umstellen.
