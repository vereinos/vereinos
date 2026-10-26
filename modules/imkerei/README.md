# Modul Imkerei

Bestandsführung für Imkerinnen und Imker im Verein: Stände und Völker, ohne zweites Konto und ohne eigenen Stockkarte-Server. Fachliche Vorlage ist [Stockkarte](https://codeberg.org/oerm/stockkarte) (TypeScript: NestJS, React, Prisma), ein Fork von Hive-Pal; Herkunft und Lizenz stehen in [`NOTICE`](NOTICE).

Entscheidung 2026-10-26: Das Backend entsteht **neu in Go** (wie Kern und Chat), mit Stockkarte als Vorlage für Datenmodell, Regeln und Nachweise. Die React-Oberfläche von Stockkarte wird übernommen und entschlackt. Was der Kern schon kann, baut das Modul nicht nach: Konten und Anmeldung (OIDC des Kerns), Mitglieder, Rechte (`imkerei.*`), Mail, Benachrichtigungen, KI-Gateway, Backup, Transportweg, Monitoring.

## Stand: Etappe 1a

Das Modul meldet über den Kern an, erfüllt die Pflicht-Endpunkte und bedient Stände und Völker unter `/api` mit denselben Pfaden und JSON-Formen wie Stockkarte. Unter `/` steht nur eine Platzhalterseite („Angemeldet als …“, Abmelden); die Oberfläche kommt mit Etappe 2. Noch nicht für den Produktivbetrieb gedacht: Das Backup von SQLite-Modulen fehlt noch.

Etappen (siehe `factory/backlog.md`):

1. Go-Backend: 1a Anmeldung, Pflicht-Endpunkte, Stände und Völker (dieser Stand); 1b Helfer und Freigaben (braucht Mitglieder über die Kern-API); 1c Durchsichten und Zargen; 1d Behandlungen und Bestandsbuch.
2. Oberfläche aus Stockkarte, entschlackt, mit Design-Tokens aus `web/ui` und der oberen Leiste des Kerns.
3. Lager, Honig, Verkauf, alle Nachweise, Kalender, Königinnen, Ernten.
4. KI-Funktionen über das KI-Gateway des Kerns; Umzug bestehender Stockkarte-Daten.

Bis dahin läuft Stockkarte eigenständig weiter.

## Aufbau

Go-Pakete im Wurzel-`go.mod` (`codeberg.org/oerm/vereinos/modules/imkerei/...`); `./scripts/check` prüft sie mit. Abhängigkeiten: nur die Standardbibliothek und `modernc.org/sqlite` (SQLite ohne cgo). Ein Test (`cmd/imkerei/main_test.go`) hält das fest.

| Pfad | Inhalt |
| --- | --- |
| `cmd/imkerei` | Programm: Umgebung lesen, Datenbank öffnen, HTTP-Server mit Zeitlimits, geordnetes Beenden bei SIGTERM |
| `internal/vosauth` | Prüfung der Aufruf-Tokens (`/vos/*`) und ID-Tokens, JWKS-Cache |
| `internal/session` | Anmeldung (`/login`, `/callback`, `/logout`), Sitzungen im Speicher |
| `internal/store` | SQLite: Schema, Migrationen, Abfragen, immer auf den Eigentümer beschränkt |
| `internal/api` | HTTP-Handler für `/`, `/api` und `/vos` |
| `internal/ui` | Platzhalterseiten und ihre Texte (de, en) |
| `internal/vostest` | Schlüssel und Tokens für Tests |

**Datenbank:** `<IMKEREI_DATA>/imkerei.db` mit WAL, `foreign_keys=ON`, `busy_timeout=5000` und `secure_delete` (gelöschte Daten bleiben nicht in der Datei). Migrationen liegen als SQL in `internal/store/migrations/NNNN_name.sql`, laufen nur vorwärts und werden über `PRAGMA user_version` gezählt. Ist die Datenbank neuer als das Programm, bricht der Start mit einer klaren Meldung ab.

**Image:** `docker build -f modules/imkerei/Dockerfile .` aus der Wurzel des Repositorys. Mehrstufig von `golang:1-alpine` (per Digest festgeschrieben, Go 1.27.3; Aktualisieren siehe Kommentar im `Dockerfile`) nach `scratch`, ohne cgo, `-trimpath`, Benutzer `65532`, `/data` gehört `65532`, `GOMEMLIMIT=32MiB`. Läuft mit `--read-only` und dem Volume des Supervisors unter `/data`.

## Umgebung

| Variable | Bedeutung |
| --- | --- |
| `VOS_MODULE_ID` | Modul-ID, `aud` der Aufruf-Tokens (Standard `imkerei`) |
| `VOS_MODULE_VERSION` | Version für `/vos/health` |
| `VOS_CORE_URL` | Rückweg zum Kern (`http://core:8080`); nur dort ruft das Modul `/oidc/jwks` und `/oidc/token` auf |
| `VOS_MODULE_URL` | eigene Adresse; Callback `<VOS_MODULE_URL>/callback`, erlaubter `Origin` für schreibende Aufrufe |
| `VOS_OIDC_ISSUER` | Aussteller (`iss`) von ID-Tokens und Aufruf-Tokens |
| `VOS_OIDC_CLIENT_ID` | Client-ID der Anmeldung |
| `VOS_OIDC_CLIENT_SECRET_FILE` | Datei mit dem Client-Secret; das Secret steht nie in der Umgebung |
| `IMKEREI_ADDR` | Adresse des HTTP-Servers (Standard `:8080`) |
| `IMKEREI_DATA` | Ordner der Datenbank (Standard `/data`) |

Fehlt eine der `VOS_OIDC_*`-Variablen oder `VOS_MODULE_URL`, ist die Anmeldung nicht eingerichtet: `/login` und `/api/*` antworten `503` (`sign_in_not_configured`). `/vos/*` braucht nur `VOS_CORE_URL` und `VOS_OIDC_ISSUER`; ohne sie kann das Modul kein Aufruf-Token prüfen und lehnt jeden Aufruf mit `401` ab.

## Anmeldung

Authorization Code Flow mit PKCE (`S256`) gegen den Kern ([Anmeldung an Modulen](../../docs/module-anmeldung.md)): `/login` merkt sich `state`, `nonce` und Verifier unter einem eigenen Cookie (10 Minuten) und leitet auf `<VOS_OIDC_ISSUER>/oidc/authorize`. `/callback` prüft Cookie und `state`, löst den Code mit HTTP Basic an `<VOS_CORE_URL>/oidc/token` ein und prüft das ID-Token (ES256, Schlüssel nur aus dem JWKS, `iss`, `aud`, `nonce`, Zeit).

Die Sitzung liegt nur im Speicher: Kennung aus 32 Byte Zufall, Cookie `__Host-imkerei` (`HttpOnly`, `Secure`, `SameSite=Lax`), höchstens 60 Minuten, höchstens 10 000 Sitzungen. Über `http://` (lokale Entwicklung) heißt das Cookie `imkerei`, weil Browser ein `__Host-`-Cookie ohne `Secure` verwerfen. Anzeigename und Rechte stehen nur in der Sitzung. Nach Ablauf antwortet `/api` mit `401`; der nächste `/login` geht mit Sitzung im Kern ohne Zutun durch. `POST /logout` beendet die Sitzung, `/vos/erase` alle Sitzungen des Subjects.

Den JWKS lädt das Modul einmal und bei unbekanntem `kid` erneut, höchstens einmal je 60 Sekunden.

## API

Pfade und JSON wie in Stockkarte (`packages/shared-schemas/src/apiaries`, `…/hives`). Fehler in der Form von NestJS: `{"statusCode":404,"message":"Not Found","error":"Not Found"}`.

| Methode und Pfad | Recht | Antwort |
| --- | --- | --- |
| `GET /api/me` | lesen | `{"name","rights"}` |
| `GET /api/apiaries` | lesen | `{"apiaries":[…],"pendingMemberships":0}` |
| `POST /api/apiaries` | schreiben | `201`, der Stand |
| `GET`, `PATCH`, `DELETE /api/apiaries/{id}` | lesen, schreiben | der Stand; `DELETE` löscht die Völker mit |
| `GET /api/hives` | lesen | Liste der Völker |
| `POST /api/hives` | schreiben | `201`, `{"id","status"}` |
| `GET`, `PATCH /api/hives/{id}` | lesen, schreiben | das Volk |
| `DELETE /api/hives/{id}` | schreiben | das Volk, Status `ARCHIVED` |
| `DELETE /api/hives/{id}/permanent` | schreiben | `204`, endgültig gelöscht |

Rechte: „lesen“ ist `imkerei.staende.lesen`, „schreiben“ `imkerei.staende.schreiben`. Ohne Sitzung `401`, ohne Recht `403`. Wer einen Stand oder ein Volk nicht besitzt, bekommt `404` (nicht `403`), auch beim Anlegen eines Volks in einem fremden Stand.

- **Stand:** `id`, `name` (1–200 Zeichen), `location` (bis 500), `latitude` (−90…90), `longitude` (−180…180), `settings.inspectionType` (`subjective` oder `data_driven`, Standard `data_driven`), `hiveCount` (alle Völker, auch archivierte), `role` immer `OWNER`, `isShared` immer `false`, `featurePhotoId` und `featurePhotoUrl` immer `null`.
- **Volk:** `id`, `name`, `apiaryId` (Pflicht beim Anlegen, anders als in Stockkarte), `notes` (bis 10 000 Zeichen), `installationDate` (ISO 8601), `status` (`ACTIVE`, `INACTIVE`, `DEAD`, `SOLD`, `UNKNOWN`, `ARCHIVED`), `positionRow`, `positionCol` (0–1000), `settings` (`autumnFeeding` mit Monaten 1–12 und `amountKg`, `inspection` mit `frequencyDays` 1–365 und `calendarEnabled`), `updatedAt`. Ohne `settings` bekommt ein neues Volk die Vorgaben von Stockkarte; `PATCH` mit `settings` ersetzt sie ganz. Was noch nicht gebaut ist, kommt leer: `boxes:[]`, `alerts:[]`, `activeQueen:null`, `hiveScore:null`, `offspring:[]`.
- **Liste der Völker:** Filter `apiaryId` (Header `x-apiary-id` geht vor, `all` heißt alle Stände), `status`, `includeInactive`. Ohne `status` und ohne `includeInactive=true` nur `ACTIVE`, wie `findAll` in Stockkarte.
- **Eingaben:** unbekannte Felder ergeben `400`, Bodies höchstens 64 KiB (`413`). `PATCH` ändert nur die gesendeten Felder; `null` leert ein optionales Feld.
- **CSRF:** Schreibende Aufrufe brauchen `Origin` = `VOS_MODULE_URL` (sonst `403`) und bei `POST`/`PATCH` `Content-Type: application/json` (sonst `415`).
- **Header:** `Cache-Control: no-store` auf `/api` und `/vos`, `X-Content-Type-Options: nosniff` überall, CSP `default-src 'self'` auf HTML.

## Pflicht-Endpunkte

Alle prüfen zuerst das Aufruf-Token nach [Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md) und greifen erst danach auf Daten zu. Jede Ablehnung ist dieselbe `401`-Antwort, auch für falsche Methoden und unbekannte Pfade.

| Methode und Pfad | Antwort |
| --- | --- |
| `GET /vos/health` | `{"status":"ok","version":…}`, `503` mit `"status":"unavailable"`, wenn die Datenbank nicht antwortet |
| `GET /vos/export?subject=` | `{"module":"imkerei","apiaries":[{…,"hives":[…]}]}` mit allen Feldern und Zeitstempeln |
| `POST /vos/erase?subject=` | beendet alle Sitzungen des Subjects und löscht danach alle seine Stände samt Völkern; idempotent, immer `{"status":"ok"}` |
| `GET /vos/records` | `{"module":"imkerei","records":[…]}`: je Verarbeitung `id`, `storage` (Tabelle oder `memory`), `purpose`, `data_categories`, `data_subjects`, `legal_basis`, `retention`, `recipients`, jeweils `de` und `en` |

Ein unbekanntes Subject ergibt dieselbe Form mit leeren Listen.

## Datenarten

| Wo | Was | Zweck, Rechtsgrundlage | Löschung |
| --- | --- | --- | --- |
| Tabelle `apiaries` | `owner_sub` (pseudonyme Kennung je Modul aus der Anmeldung, nie Konto- oder Mitglieds-ID), Name, Ort, Koordinaten, Prüfart, Zeitstempel | Bestandsführung der eigenen Bienenhaltung; Art. 6 Abs. 1 lit. b und f DSGVO | durch die Halterin oder den Halter oder `/vos/erase` (Austritt, Art. 17) |
| Tabelle `hives` | Name, Notizen, Aufstellungsdatum, Status, Position, Einstellungen, Zeitstempel | wie oben | mit dem Stand oder einzeln |
| Speicher | Sitzung: pseudonyme Kennung, Anzeigename, Rechte | Anmeldung und Rechteprüfung | nach höchstens 60 Minuten, bei Abmeldung, `/vos/erase` oder Neustart |

Koordinaten sind oft der Wohnort; sie gehen nur an den Eigentümer und an `/vos/export`. Logs enthalten nur Methode, Routenmuster (ohne IDs und Query), Status und Dauer: kein Token, kein Subject, kein Name, kein Inhalt. Es gibt keine Fremdschlüssel über Modulgrenzen.
