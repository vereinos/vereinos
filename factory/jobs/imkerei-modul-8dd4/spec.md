# Imkerei Etappe 1a: Go-Backend mit Anmeldung, Pflicht-Endpunkten, Ständen und Völkern

## Ziel
Imkerinnen und Imker im Verein sollen ihre Stände und Völker in VereinOS führen, ohne zweites Konto und ohne eigenen Stockkarte-Server. Heute gibt es in `modules/imkerei` nur ein Manifest. Danach gibt es ein schlankes Go-Modul (SQLite, Leerlauf < 40 MB). Es meldet über den Kern an, erfüllt die Pflicht-Endpunkte und bedient Stände und Völker mit denselben Pfaden und JSON-Formen wie Stockkarte. So passt die React-Oberfläche in Etappe 2 mit wenig Änderung darauf.

## Umfang
Entscheidungen:
- **Schnitt:** Etappe 1 ist für einen Job zu groß. Das Bestandsbuch hängt in Stockkarte am Lager (Erwerb mit Lieferant und Charge), und für Helfer fehlt eine Kern-API: Der Rückweg (`sdk/kern-erreichen.md`) hat keinen Mitglieder-Endpunkt. Dieser Job ist 1a, der Rest steht unter „Später“.
- **Go-Paket im Wurzel-`go.mod`** (`codeberg.org/oerm/vereinos/modules/imkerei/...`): `go vet ./...` und `go test ./...` in `./scripts/check` prüfen das Modul dann ohne Änderung mit. Weil `modules/` außerhalb von `core/` liegt, verbietet schon der Compiler Importe aus `core/internal`. In `scripts/check` läuft `gofmt -l` zusätzlich über `modules`. Das Image wird mit der Repo-Wurzel als Kontext gebaut.
- **Datenbank SQLite** unter `/data/imkerei.db` (`modernc.org/sqlite`, schon in `go.mod`, ohne cgo), nicht PostgreSQL. Gründe: Ein eigener `db`-Container pro Modul kostet 30–60 MiB (`docs/supervisor.md`), die Tests laufen ohne Docker, und es kommt keine neue Abhängigkeit (pgx) dazu. Einstellungen: WAL, `foreign_keys=ON`, `busy_timeout`. Migrationen sind eingebettetes SQL, laufen nur vorwärts und werden über `PRAGMA user_version` gezählt. Backup kommt mit `sqlite-backup-0f24`. Bis dahin ist das Modul nicht für den Produktivbetrieb gedacht; das wird es ohnehin erst mit Etappe 2.
- **Keine neue Abhängigkeit:** OIDC (Code-Flow, PKCE S256, `client_secret_basic`) und die ES256-Prüfung von ID-Tokens und Aufruf-Tokens werden mit der Standardbibliothek gebaut. Vorlage sind `core/internal/oidc` und `core/internal/modcall` (gelesen, nicht importiert). Es gibt einen gemeinsamen JWKS-Cache aus `<VOS_CORE_URL>/oidc/jwks`. Bei unbekanntem `kid` lädt er höchstens einmal je 60 s neu.

Dateien unter `modules/imkerei/`:
- `cmd/imkerei/main.go`: liest die Konfiguration aus der Umgebung (`VOS_MODULE_ID`, `VOS_MODULE_VERSION`, `VOS_CORE_URL`, `VOS_MODULE_URL`, `VOS_OIDC_ISSUER`, `VOS_OIDC_CLIENT_ID`, `VOS_OIDC_CLIENT_SECRET_FILE`, `IMKEREI_ADDR` (Standard `:8080`), `IMKEREI_DATA` (Standard `/data`)). Dazu `net/http` mit Zeitlimits, `slog` und geordnetes Beenden bei SIGTERM. Fehlen die `VOS_OIDC_*`-Variablen, antworten `/login` und `/api/*` mit `503` (`sign_in_not_configured`); `/vos/*` funktioniert trotzdem.
- `internal/vosauth`: Aufruf-Token (Schritte 1–5 aus `sdk/pflicht-endpunkte.md`, Ablehnung Byte für Byte wie dort), ID-Token, JWKS.
- `internal/session`: `GET /login`, `GET /callback` (fest `<VOS_MODULE_URL>/callback`), `POST /logout`. Sitzungen liegen nur im Speicher: Kennung 32 Byte Zufall, Cookie `__Host-imkerei` (HttpOnly, `Secure` bei https, SameSite=Lax), höchstens 60 Minuten. Danach kommt `401`, und der nächste `/login` geht mit Kern-Sitzung ohne Zutun durch. `name` und `vos_rights` stehen nur in der Sitzung. Die Zahl der Sitzungen ist begrenzt, abgelaufene werden weggeräumt.
- `internal/store` (Schema, Migrationen, Abfragen) und `internal/api` (Handler).
- `GET /` liefert eine kleine Seite („Angemeldet als …, die Oberfläche folgt“, Abmelden). Ohne Sitzung leitet sie auf `/login` weiter.
- **Stände** wie Stockkarte (`packages/shared-schemas/src/apiaries`): `GET`/`POST /api/apiaries`, `GET`/`PATCH`/`DELETE /api/apiaries/{id}`. Die Liste ist `{"apiaries":[…],"pendingMemberships":0}`. Felder: `id` (UUID), `name`, `location`, `latitude`, `longitude`, `settings.inspectionType`, `hiveCount`, `role:"OWNER"`, `isShared:false`, `featurePhotoId`/`featurePhotoUrl: null`. Ein gelöschter Stand nimmt seine Völker mit (Kaskade).
- **Völker** wie Stockkarte (`…/src/hives`): `GET /api/hives` (Filter `apiaryId` oder Header `x-apiary-id`, `status`, `includeInactive`, Semantik wie `hive.service.ts` `findAll`), `POST /api/hives`, `GET`/`PATCH /api/hives/{id}`, `DELETE /api/hives/{id}` (setzt `ARCHIVED`), `DELETE /api/hives/{id}/permanent` (`204`). Felder: `id`, `name`, `apiaryId`, `notes`, `installationDate`, `status` (`ACTIVE|INACTIVE|DEAD|SOLD|UNKNOWN|ARCHIVED`), `positionRow`, `positionCol`, `settings` (`autumnFeeding`, `inspection`), `updatedAt`. Was noch nicht gebaut ist, kommt leer zurück (`boxes:[]`, `alerts:[]`, `activeQueen:null`, `hiveScore:null`, `offspring:[]`). Abweichung von Stockkarte: `apiaryId` ist Pflicht.
- Gemeinsames für `/api`: `GET /api/me` liefert `{"name","rights"}`. Unbekannte JSON-Felder ergeben `400`. Fehler haben die NestJS-Form `{"statusCode","message","error"}`. Bodies sind auf höchstens 64 KiB begrenzt, Längen und Wertebereiche werden geprüft (Koordinaten, Monate 1–12).
- **Pflicht-Endpunkte**. Alle prüfen zuerst das Aufruf-Token und greifen erst danach auf Daten zu. Methoden und Formen legen wir hier fest, weil das SDK sie noch nicht vorgibt:
  - `GET /vos/health` liefert `{"status":"ok","version":…}`, oder `503`, wenn die DB nicht antwortet.
  - `GET /vos/export?subject=` liefert `{"module":"imkerei","apiaries":[{…,"hives":[…]}]}`.
  - `POST /vos/erase?subject=` löscht alle Stände samt Völkern des Subjects. Der Aufruf ist idempotent und antwortet immer `{"status":"ok"}`.
  - `GET /vos/records` liefert eine Liste von Verarbeitungen mit Zweck, Datenarten, Betroffenen, Rechtsgrundlage und Löschfrist, jeweils de und en.
  - Ein unbekanntes Subject ergibt dieselbe Form mit leeren Listen.
- `module.json`:
  - `ingress.port` wird `8080`, `database` wird `sqlite`, `resources` wird `{memory_mb: 64, cpu: 0.5}`.
  - `permissions` wird `[]` (geringste Rechte; `core.members.read` kommt erst mit den Helfern).
  - `provides.rights` bleibt unverändert.
- `Dockerfile`: mehrstufig, `golang:1-alpine` → `scratch`, `CGO_ENABLED=0`, `-trimpath`, Benutzer `65532`, `/data` mit Eigentümer 65532, `GOMEMLIMIT=32MiB`.
- `NOTICE`: Herkunft „fachliche Vorlage Stockkarte, Fork von Hive-Pal“ mit den MIT-Copyright-Zeilen aus `stockkarte/LICENSE` und dem vollen MIT-Text.
- `README.md` (deutsch): Aufbau, Umgebung, API, Datenarten.
- **Kern-Tests:** `core/internal/supervisor/compose_test.go` und `core/cmd/vos-core/modules_wiring_test.go` lesen heute das echte Manifest und erwarten `postgres` und Port 3000. Sie bekommen den bisherigen Inhalt als feste Testdatei (`core/internal/supervisor/testdata/imkerei-postgres.json`, im Wiring-Test genauso). Am Kern-Code ändert sich nichts.

## Nicht im Umfang
Durchsichten, Behandlungen, Bestandsbuch, Helfer und Freigaben, Zargen (`boxes`), Königinnen, Fotos, Ableger, Karte für Admins, Oberfläche (Etappe 2), Veröffentlichen des Images, Änderungen am Kern-Code, `modules/chat`.

## Akzeptanzkriterien
1. `./scripts/check` ist grün, einschließlich `gofmt` über `modules/` und der angepassten Kern-Tests. Ein Test liest die Importe aller `.go`-Dateien unter `modules/imkerei` (`go/parser`) und lässt nur Standardbibliothek, `modernc.org/sqlite` und eigene Pakete zu.
2. `vosauth`: Alle Fälle aus `sdk/testdata/vos-call/cases.json` mit `jwks.json` treffen `valid` (tabellengetriebener Test, festes `now`).
3. `/vos/*` ohne Token, mit ID-Token statt Aufruf-Token, mit falschem `vos_path` oder mit falscher Methode ergibt `401` mit genau dem Body und den Headern aus der Spezifikation. Der Store wird dabei nachweislich nicht berührt (Store-Attrappe schlägt bei Zugriff fehl).
4. Mit gültigem Test-Token liefert `export` nur die Daten des Subjects. `erase` löscht nur dessen Stände und Völker, ein zweiter Aufruf antwortet gleich. Bei unbekanntem Subject sind Status und Form gleich (leere Listen). `records` nennt jede Tabelle mit personenbezogenen Daten.
5. OIDC gegen einen `httptest`-Kern:
   - `/login` leitet auf `<VOS_OIDC_ISSUER>/oidc/authorize` mit `client_id`, `redirect_uri`, `scope=openid`, S256-Challenge, `state` und `nonce`.
   - `/callback` löst den Code mit HTTP Basic (Secret aus der Datei) an `<VOS_CORE_URL>/oidc/token` ein.
   - Falscher `state`, falsches `iss`, `aud` oder `nonce`, ein abgelaufenes Token und `alg` ≠ ES256 ergeben jeweils keine Sitzung.
   - Im Erfolgsfall wird ein Cookie gesetzt, und `/api/me` zeigt `name` und `rights`.
6. Rechte: ohne Sitzung `401`. Ohne `imkerei.staende.lesen` ergibt jeder `GET /api/*` `403`. Ohne `imkerei.staende.schreiben` ergeben `POST`, `PATCH` und `DELETE` `403`.
7. Eigentum: Konto B sieht und ändert keinen Stand und kein Volk von A (`404`, nicht `403`). Ein Volk in einem fremden Stand anzulegen ergibt `404`.
8. API-Form: Golden-Tests (`testdata/*.json`) für Anlegen, Liste und Einzelabruf von Stand und Volk. Die Feldnamen sind die der Stockkarte-Schemas oben. Ein unbekanntes Feld ergibt `400`. `DELETE /api/hives/{id}` setzt `ARCHIVED`, `…/permanent` entfernt den Datensatz. Wird ein Stand gelöscht, verschwinden seine Völker.
9. CSRF: Ein schreibender Aufruf mit fremdem `Origin` oder ohne `Content-Type: application/json` ergibt `403` bzw. `415`.
10. Ein Log-Test fängt die `slog`-Ausgabe eines ganzen Ablaufs auf (Anmeldung, CRUD, Export, Erase). Darin stehen kein Subject, kein Name, kein Token, keine Koordinaten, keine Notizen und keine Stand-Namen.
11. Migrationen: Eine leere DB kommt auf die aktuelle Version, ein zweiter Start ändert nichts. Eine DB mit höherer `user_version` führt zum Abbruch mit klarer Meldung.
12. Manuell (Docker, nicht in `check`):
    - `docker build -f modules/imkerei/Dockerfile .` läuft durch.
    - Das Modul läuft mit `--read-only --user 65532 --tmpfs /tmp -v vol:/data`, und `/vos/health` antwortet mit Test-Token (`vos-core module-health imkerei`).
    - `docker stats` zeigt nach 1 Minute Leerlauf < 40 MiB.

## Sicherheit & Datenschutz
- **Gespeichert:** pro Stand `owner_sub` (die pseudonyme Kennung für dieses Modul aus OIDC, nie Konto- oder Mitglieds-ID), Name, Ort, Koordinaten und Notizen; pro Volk die Felder oben. Keine Namen von Personen: Der Anzeigename steht nur in der Sitzung im Speicher.
- **Zweck:** Bestandsführung der eigenen Bienenhaltung. Rechtsgrundlage: Art. 6 Abs. 1 lit. b und f DSGVO (Vereinsleistung). Gelöscht wird, wenn die Halterin oder der Halter löscht oder der Kern `/vos/erase` aufruft (Austritt, Art. 17). Das steht so in `/vos/records`.
- **Koordinaten** sind oft der Wohnort und damit personenbezogen. Sie gehen nur an den Eigentümer und an `export`.
- **Logs:** nur Methode, Routenmuster (ohne IDs und Query), Status und Dauer. Kein Token, kein Subject, kein Inhalt.
- **Härtung:**
  - Antwort-Header: `Cache-Control: no-store` auf `/api` und `/vos`, `X-Content-Type-Options: nosniff` und CSP `default-src 'self'` auf HTML.
  - Ein schreibender Aufruf braucht `Origin` = `VOS_MODULE_URL`.
  - Das Secret wird nur aus der Datei gelesen.
  - `egress: false`.
- **Modulgrenzen:** Das Modul ruft nur `/oidc/token` und `/oidc/jwks` über `VOS_CORE_URL` auf, nie die öffentliche Adresse. Es gibt keine Fremdschlüssel über Modulgrenzen.

## Bedienung
Nur die Platzhalterseite `/`. Die Texte stehen auf Deutsch und Englisch in einer kleinen Go-Tabelle, die Sprache folgt `Accept-Language`, die Seite hat keine Skripte. Assistenten, Material-Tokens und die obere Leiste kommen mit Etappe 2.

## Vorbild
- **Stockkarte:** Datenmodell `Apiary`/`Hive` (Prisma), Status-Enum, Archivieren gegenüber endgültigem Löschen, REST-Pfade und JSON unter `/api`, NestJS-Fehlerform.
- **Kern:** `core/internal/modcall` und `core/internal/oidc` als Referenz für die Prüfungen.
- **Home Assistant:** Modul hinter Ingress, ohne eigene Konten.

## Später
- [ ] Kern: Mitglieder für Module über den Rückweg, `GET /api/v1/module/members` mit pseudonymer Kennung und Anzeigename der Konten, die das Modul sehen dürfen (Recht `core.members.read`). Braucht auch der Chat (Direktgespräche).
- [ ] Imkerei 1b: Helfer. Stände für andere Mitglieder freigeben (OWNER/EDITOR/VIEWER wie `ApiaryMember`), Auswahl über die Kern-API oben, Manifest bekommt `core.members.read`.
- [ ] Imkerei 1c: Durchsichten (`Inspection`, Notizen, Beobachtungen, Aktionen) und Zargen (`boxes`) in Stockkarte-Form.
- [ ] Imkerei 1d: Behandlungen und Bestandsbuch.
  - Mittel-Katalog (`TreatmentProduct`, Wirkstoffe, Wartezeit `withdrawalPeriodDays`), Erwerb (Lieferant, Charge, Ablaufdatum), Anwendung mit Charge.
  - Bestandsbuch nach Art. 108 VO (EU) 2019/6 als HTML mit Print-CSS. Druck und PDF laufen über den Browser wie in Stockkarte, ohne PDF-Bibliothek; dazu CSV je Jahr.
  - Art. 108 verlangt Name und Anschrift nicht ausdrücklich, das Buch muss aber dem Betrieb zuzuordnen sein. Deshalb liegen Betriebsdaten (Registriernummer, Tierseuchenkasse, Veterinäramt) im Modul; Name und Anschrift des Halters holt das Modul erst zur Druckzeit aus dem Kern und speichert sie nicht.
  - Aufbewahrung mindestens 5 Jahre: `/vos/erase` sperrt Bestandsbuch-Einträge bis Fristende, statt sie zu löschen (Art. 17 Abs. 3 lit. b DSGVO).
- [ ] SDK: Formen von `/vos/export`, `/vos/erase` und `/vos/records` als Vertrag festschreiben; das Token-Prüfpaket für Go-Module (Imkerei, Chat) nach `sdk/` ziehen.
