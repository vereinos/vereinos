## Runde 1
Status: FERTIG
Commits: 0da5a3e sdk: contract for /vos/export, /vos/erase and /vos/records
Geändert:
- `sdk/contracts/vos-export.v1.json`, `vos-erase.v1.json`, `vos-records.v1.json`, `vos-error.v1.json`: die vier Schemas (2020-12, `$id` unter `…/sdk/contracts/`, Hüllen mit `additionalProperties: false`, Stil wie `tile.v1.json`).
- `sdk/contracts/contracts.go`: neues Paket `contracts` mit `//go:embed *.json`, weil `go:embed` nicht aus `sdk/vosconform` nach `../contracts` greifen kann (Muster wie `docs/hilfe`).
- `sdk/vosconform/validate.go`: `Validate(contract, body)` für die genutzte Schema-Teilmenge (aus `checkSchema` in `core/internal/topbar/admin_test.go` übernommen und erweitert: `$ref`, `const`, `enum`, Typ-Listen, `minLength`/`maxLength`, `uniqueItems`, `maximum` …); ein Schema mit unbekanntem Schlüsselwort wird abgelehnt statt ungeprüft durchgelassen; bei `vos-records` zusätzlich eindeutige IDs. Fehler nennen Stelle und Regel, keine Werte. `checkSchema` im Kern bleibt unverändert.
- `sdk/vosconform/run.go`: `Run(t, Call, Options)` mit allen Prüfungen aus den Akzeptanzkriterien 2–7 (Records, Export bekannt/unbekannt mit gleicher Hülle und gleichen `data`-Schlüsseln, 400/405/404 mit `vos-error.v1`, Header, zweimal Erase byteweise gleich, `retained` ⊆ Records-IDs und = erwartet, Export danach nur mit den Schlüsseln der `retained`-Records, Dateien aus `files` mit Größe und SHA-256, fremde ID 404).
- `sdk/vosconform/*_test.go`: tabellengetriebene Validate-Tests (je gültig und ungültig: fehlendes `contract`, falsche Version, Zusatzfeld, `de` leer, doppelte Record-ID u. a.), Schema-Kopf-Test, Import-Test (nichts aus `core/`/`modules/`), Referenzmodul, das `Run` besteht.
- `sdk/pflicht-endpunkte.md`: neuer Abschnitt „Formen der Antworten“ (Tabelle, Regeln, Methoden/Fehler, Header, Zeiten/Größen, Versionierung, Konformitätsprüfung); `docs/architektur.md`: ein Satz mit Verweis.
- `modules/imkerei/internal/api/vos.go`: Export unter `data` mit `contract`; Erase → `erased` + `retained` (`medicine_record_holds`, wenn `Store.Export` nach dem Löschen `HeldRecords` hat; Paket `store` unverändert); Records mit `contract` und `retention_days` (30 für `inspection_deletions`, 0 für `directory`/`sessions`, sonst `null`); `vosError`/`vosFail`/`vosMethod` für `vos-error.v1` und 405. Record-Texte nicht angefasst.
- `modules/imkerei/internal/api/server.go`: Routen unter `/vos/` ohne Methode im Muster, Methode prüft `vosMethod` (sonst schreibt ServeMux eine Text-405); unbekannter Pfad → `not_found`.
- `modules/imkerei/internal/api/env_test.go` + 11 Testdateien: Helfer `vosExport(sub)` prüft die Hülle und gibt nur `data` zurück; die Aufrufstellen wurden mechanisch umgestellt. Golden-Dateien `testdata/vos-export*.json` verlieren nur die Zeile `"module"` (bewusst `data` als Golden, damit parallele Jobs kaum Konflikte bekommen).
- `modules/imkerei/internal/api/vos_test.go`: Erwartungen an neue Formen, `TestVosConformance` (ohne Sperre und mit gesperrter Behandlung → `retained: ["medicine_record_holds"]`, danach nur `heldMedicineRecords`), `TestVosErrors` (405/404/400, 500 `internal` bei geschlossener DB), `retention_days` in `TestVosRecords`.
- `modules/chat/internal/vos/vos.go`: `contract`, `files` (fertige eigene Uploads, ID als String, SHA-256; immer da, sonst `[]`), Erase `retained: []`, Subject genau einmal und ≤ 256 Zeichen, 405 mit `Allow` statt 404, Fehlercodes über `writeError`.
- `modules/chat/internal/vos/records.go`: `RecordsDoc` auf `vos-records.v1` (eine Zeile je bisheriger `DataKind`, Zweck/Rechtsgrundlage/Empfänger je Zeile, `storage` Tabelle bzw. `memory`, `retention_days` wie bisher).
- `modules/chat/internal/store/files.go`: `ExportAttachment.SHA256` (`json:"-"`, nicht Teil von `data`) für die `files`-Liste.
- `modules/chat/internal/files/files.go`: `Download.NoStore`, damit `/vos/export/files/{id}` `Cache-Control: no-store` statt `private, no-cache` sendet.
- `modules/chat/internal/vos/vos_test.go`: neue Erwartungen, `TestConformance` mit Nachricht und Datei.
- `modules/chat/cmd/vos-chat/imports_test.go`, `modules/imkerei/cmd/imkerei/main_test.go`: Import-Prüfungen erlauben `codeberg.org/oerm/vereinos/sdk/…` (Spec: „Module importieren nur sdk/“); `core/` und andere Module bleiben verboten.
- `modules/chat/README.md`, `modules/imkerei/README.md`: neue Formen; Imkerei-Zeile `/vos/export` zeigt die Hülle.
Prüfungen: ./scripts/check – grün (gofmt, vet, Tests, Manifeste, shellcheck per Docker; web übersprungen, kein pnpm/node_modules)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `Validate` ist bewusst eine Teilmenge; `tile.v1` (nutzt `oneOf`) wird abgelehnt statt falsch geprüft – Test „schema with an unsupported keyword“. Der Kern nutzt weiter seinen eigenen `checkSchema` (Umstellung steht in „Später“).
- `Run` prüft „nach Erase nur retained-Daten“ generisch über Top-Level-Schlüssel von `data`: nicht leere Schlüssel müssen in `Options.RetainedData[id]` für ein zurückgemeldetes `retained` stehen. „Leer“ = `null`, `false`, `0`, `""`, `[]` oder Objekt nur daraus (`isEmpty`).
- Imkerei-Erase liest nach dem Löschen einmal `Store.Export`, um `retained` zu bestimmen (kein Eingriff in `store`). Die Antwort ist idempotent, solange die Sperre besteht; nach Ablauf der Sperre wird `retained` leer – das ist gewollt.
- `retention_days` der Imkerei: nur wirklich feste Fristen als Zahl; `offline-queue` (Löschen erst beim nächsten Öffnen), `map-tiles`/`geocoder` (Frist beim Dritten unbekannt) und `medicine_record_holds` (Jahresende + 5 Jahre) bleiben `null`.
- Nebenwirkung: `HEAD /vos/health` (vorher über das `GET`-Muster erlaubt) und `POST /vos/health` geben jetzt `405`; `/vos/health` selbst ist unverändert.
- Konfliktgefahr mit den parallelen Jobs: in `modules/imkerei/internal/api/vos.go` nur Hülle/Erase/Fehler und drei Record-Kopfzeilen (`inspection_deletions`, `directory`, `sessions`) geändert; in den Imkerei-Tests nur einzeilige Ersetzungen `vosCall("GET","/vos/export?subject="+x)` → `vosExport(x)`.
- Chat-Records: neue kurze Texte für Zweck/Betroffene/Empfänger je Zeile (`directory`, `presence`, `sessions`, `attachments*`) aus den bisherigen Angaben abgeleitet; bitte fachlich gegenlesen.

## Runde 2
Status: FERTIG
Commits: 47b7fde sdk: no leading dot in export file ids, no key names in errors
Geändert:
- `sdk/contracts/vos-export.v1.json` – `files[].id` jetzt `^[A-Za-z0-9_-][A-Za-z0-9_.-]{0,63}$` (kein `.`/`..`, kein führender Punkt), Beschreibungen für `id` (Pfadsegment) und `name` (freier Text, nie Pfad).
- `sdk/vosconform/validate.go` – Fehler bei Zusatzfeld nennt den Schlüssel nicht mehr („a property not in the contract“), Pfad im inneren Fehler als `.*`.
- `sdk/vosconform/validate_test.go` – Fälle für `id` `.`, `..`, `.hidden`, `a/b` (abgelehnt) und `a.b-1_c` (erlaubt); `TestErrorsHoldNoValues` prüft, dass ein Zusatzschlüssel nicht in der Meldung steht.
- `sdk/pflicht-endpunkte.md` – Muster für `id`; Kern escapt `id` als Pfadsegment und nimmt `name` nie ungeprüft als Dateipfad oder ZIP-Eintrag; `/vos/health` nur `GET`, sonst `405`.
Prüfungen: ./scripts/check – grün (Web übersprungen, pnpm/node_modules fehlt)
Review-Punkte:
- Security 1 (`files[].id`/`name`) – behoben.
- Security 2 (Schlüsselname in Fehlermeldung) – behoben, Name ganz weggelassen.
- Code 1 (405 auf `/vos/health`) – Satz in `sdk/pflicht-endpunkte.md` ergänzt, sonst keine Änderung.
- Code 2 (zusätzlicher Export-Lesezugriff bei Erase) – laut Review keine Änderung nötig.
Hinweise für Reviewer: Chat liefert numerische Datei-IDs, die das neue Muster erfüllen; kein Modul-Code geändert.
