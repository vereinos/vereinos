# Modul Imkerei

Bestandsführung für Imkerinnen und Imker im Verein: Stände und Völker, ohne zweites Konto und ohne eigenen Stockkarte-Server. Fachliche Vorlage ist [Stockkarte](https://codeberg.org/oerm/stockkarte) (TypeScript: NestJS, React, Prisma), ein Fork von Hive-Pal; Herkunft und Lizenz stehen in [`NOTICE`](NOTICE).

Entscheidung 2026-10-26: Das Backend entsteht **neu in Go** (wie Kern und Chat), mit Stockkarte als Vorlage für Datenmodell, Regeln und Nachweise. Die React-Oberfläche von Stockkarte wird übernommen und entschlackt. Was der Kern schon kann, baut das Modul nicht nach: Konten und Anmeldung (OIDC des Kerns), Mitglieder, Rechte (`imkerei.*`), Mail, Benachrichtigungen, KI-Gateway, Backup, Transportweg, Monitoring.

## Stand: Etappe 1b

Das Modul meldet über den Kern an, erfüllt die Pflicht-Endpunkte und bedient Stände und Völker unter `/api` mit denselben Pfaden und JSON-Formen wie Stockkarte. Seit 1b gibt eine Halterin oder ein Halter einen Stand an Helfer aus dem Verein frei (siehe [Freigaben](#freigaben)). Unter `/` steht nur eine Platzhalterseite („Angemeldet als …“, Abmelden); die Oberfläche kommt mit Etappe 2. Noch nicht für den Produktivbetrieb gedacht: Das Backup von SQLite-Modulen fehlt noch.

Etappen (siehe `factory/backlog.md`):

1. Go-Backend: 1a Anmeldung, Pflicht-Endpunkte, Stände und Völker; 1b Helfer und Freigaben über das Mitgliederverzeichnis des Kerns (dieser Stand); 1c Durchsichten und Zargen; 1d Behandlungen und Bestandsbuch.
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
| `internal/store` | SQLite: Schema, Migrationen, Abfragen; jede Abfrage ermittelt die Rolle des Aufrufers in SQL (Eigentümer oder gültige Freigabe) |
| `internal/directory` | Mitgliederverzeichnis des Kerns: Abruf mit `ETag`, Zwischenspeicher im Arbeitsspeicher, Abgleich der Freigaben |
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
| `VOS_OIDC_CLIENT_SECRET_FILE` | Datei mit dem Client-Secret; das Secret steht nie in der Umgebung. Es dient auch dem Abruf des Mitgliederverzeichnisses |
| `IMKEREI_ADDR` | Adresse des HTTP-Servers (Standard `:8080`) |
| `IMKEREI_DATA` | Ordner der Datenbank (Standard `/data`) |

Fehlt eine der `VOS_OIDC_*`-Variablen oder `VOS_MODULE_URL`, ist die Anmeldung nicht eingerichtet: `/login` und `/api/*` antworten `503` (`sign_in_not_configured`), und Freigaben zählen nie. `/vos/*` braucht nur `VOS_CORE_URL` und `VOS_OIDC_ISSUER`; ohne sie kann das Modul kein Aufruf-Token prüfen und lehnt jeden Aufruf mit `401` ab.

## Anmeldung

Authorization Code Flow mit PKCE (`S256`) gegen den Kern ([Anmeldung an Modulen](../../docs/module-anmeldung.md)): `/login` merkt sich `state`, `nonce` und Verifier unter einem eigenen Cookie (10 Minuten) und leitet auf `<VOS_OIDC_ISSUER>/oidc/authorize`. `/callback` prüft Cookie und `state`, löst den Code mit HTTP Basic an `<VOS_CORE_URL>/oidc/token` ein und prüft das ID-Token (ES256, Schlüssel nur aus dem JWKS, `iss`, `aud`, `nonce`, Zeit).

Die Sitzung liegt nur im Speicher: Kennung aus 32 Byte Zufall, Cookie `__Host-imkerei` (`HttpOnly`, `Secure`, `SameSite=Lax`), höchstens 60 Minuten, höchstens 10 000 Sitzungen. Über `http://` (lokale Entwicklung) heißt das Cookie `imkerei`, weil Browser ein `__Host-`-Cookie ohne `Secure` verwerfen. Anzeigename und Rechte stehen nur in der Sitzung. Nach Ablauf antwortet `/api` mit `401`; der nächste `/login` geht mit Sitzung im Kern ohne Zutun durch. `POST /logout` beendet die Sitzung, `/vos/erase` alle Sitzungen des Subjects.

Den JWKS lädt das Modul einmal und bei unbekanntem `kid` erneut, höchstens einmal je 60 Sekunden.

## API

Pfade und JSON wie in Stockkarte (`packages/shared-schemas/src/apiaries`, `…/hives`). Fehler in der Form von NestJS: `{"statusCode":404,"message":"Not Found","error":"Not Found"}`.

| Methode und Pfad | Recht | Antwort |
| --- | --- | --- |
| `GET /api/me` | lesen | `{"name","rights"}` |
| `GET /api/apiaries` | lesen | `{"apiaries":[…],"pendingMemberships":0}`, eigene und freigegebene Stände |
| `POST /api/apiaries` | schreiben | `201`, der Stand |
| `GET`, `PATCH`, `DELETE /api/apiaries/{id}` | lesen, schreiben | der Stand; `DELETE` löscht Völker und Freigaben mit |
| `GET /api/hives` | lesen | Liste der Völker aller lesbaren Stände |
| `POST /api/hives` | schreiben | `201`, `{"id","status"}` |
| `GET`, `PATCH /api/hives/{id}` | lesen, schreiben | das Volk |
| `DELETE /api/hives/{id}` | schreiben | das Volk, Status `ARCHIVED` |
| `DELETE /api/hives/{id}/permanent` | schreiben | `204`, endgültig gelöscht |
| `GET /api/apiaries/{id}/members` | lesen | `[ApiaryMember]`, die gültigen Freigaben |
| `POST /api/apiaries/{id}/members` | schreiben | `201`, `ApiaryMember`; Body `{"userId","role"}` |
| `PATCH /api/apiaries/{id}/members/{memberId}` | schreiben | `ApiaryMember`; Body `{"role"}`, `status` nur als `ACTIVE` |
| `DELETE /api/apiaries/{id}/members/{memberId}` | schreiben | `204` |
| `DELETE /api/apiaries/{id}/members/me` | lesen | `204`: ein Helfer verlässt den Stand |
| `GET /api/directory` | schreiben | `{"members":[{"userId","name"}]}`, die Auswahl für Freigaben |

Rechte: „lesen“ ist `imkerei.staende.lesen`, „schreiben“ `imkerei.staende.schreiben`. Ohne Sitzung `401`, ohne Recht `403`. Die Rechte des Kerns gelten zuerst, danach die [Rolle am Stand](#rollen). Wer einen Stand oder ein Volk gar nicht erreicht, bekommt `404` (nicht `403`), auch beim Anlegen eines Volks in einem fremden Stand.

- **Stand:** `id`, `name` (1–200 Zeichen), `location` (bis 500), `latitude` (−90…90), `longitude` (−180…180), `settings.inspectionType` (`subjective` oder `data_driven`, Standard `data_driven`), `hiveCount` (alle Völker, auch archivierte), `role` (`OWNER`, `EDITOR` oder `VIEWER`: die Rolle des Aufrufers), `isShared` (`true` für einen fremden, freigegebenen Stand), `featurePhotoId` und `featurePhotoUrl` immer `null`.
- **Volk:** `id`, `name`, `apiaryId` (Pflicht beim Anlegen, anders als in Stockkarte), `notes` (bis 10 000 Zeichen), `installationDate` (ISO 8601), `status` (`ACTIVE`, `INACTIVE`, `DEAD`, `SOLD`, `UNKNOWN`, `ARCHIVED`), `positionRow`, `positionCol` (0–1000), `settings` (`autumnFeeding` mit Monaten 1–12 und `amountKg`, `inspection` mit `frequencyDays` 1–365 und `calendarEnabled`), `updatedAt`. Ohne `settings` bekommt ein neues Volk die Vorgaben von Stockkarte; `PATCH` mit `settings` ersetzt sie ganz. Was noch nicht gebaut ist, kommt leer: `boxes:[]`, `alerts:[]`, `activeQueen:null`, `hiveScore:null`, `offspring:[]`.
- **Liste der Völker:** Filter `apiaryId` (Header `x-apiary-id` geht vor, `all` heißt alle Stände), `status`, `includeInactive`. Ohne `status` und ohne `includeInactive=true` nur `ACTIVE`, wie `findAll` in Stockkarte.
- **Eingaben:** unbekannte Felder ergeben `400`, Bodies höchstens 64 KiB (`413`). `PATCH` ändert nur die gesendeten Felder; `null` leert ein optionales Feld.
- **CSRF:** Schreibende Aufrufe brauchen `Origin` = `VOS_MODULE_URL` (sonst `403`) und bei `POST`/`PATCH` `Content-Type: application/json` (sonst `415`).
- **Header:** `Cache-Control: no-store` auf `/api` und `/vos`, `X-Content-Type-Options: nosniff` überall, CSP `default-src 'self'` auf HTML.

## Freigaben

Die Halterin oder der Halter gibt einen Stand an andere Mitglieder frei. Anders als in Stockkarte gibt es keine Einladungslinks: Die Person kommt aus dem [Mitgliederverzeichnis](#verzeichnis) des Kerns, und die Freigabe gilt sofort (`status` immer `ACTIVE`, `pendingMemberships` immer `0`).

- **`ApiaryMember`:** `{id, userId, userName, role, status, joinedAt}`. `userId` ist die pseudonyme Kennung (`sub`) des Helfers, keine UUID; `userName` kommt zur Laufzeit aus dem Verzeichnis (`null`, wenn es ihn gerade nicht kennt). `userEmail` aus Stockkarte entfällt.
- **Hinzufügen:** `POST …/members` mit `{"userId","role"}`. Ein `sub`, das nicht im Verzeichnis steht, ergibt `400`; ist es unbekannt, ruft das Modul das Verzeichnis vorher neu ab (höchstens alle 30 Sekunden). Sich selbst oder eine Person zum zweiten Mal: `409`. `role` ist `EDITOR` oder `VIEWER`, alles andere `400`. Ohne frisches Verzeichnis: `503` (`directory_unavailable`).
- **Ändern und Entfernen:** nur die Halterin oder der Halter. Eine `memberId` eines anderen Stands ergibt `404`.
- **Verlassen:** `DELETE …/members/me`; wer dort kein Helfer ist, bekommt `404`. Dafür reicht das Recht „lesen“, weil es nur Zugriff wegnimmt.
- **Was der Helfer sieht:** den Stand mit Ort und Koordinaten (oft der Wohnort der Halterin oder des Halters) und alle Völker. Das entscheidet die Halterin oder der Halter mit der Freigabe.

## Rollen

| Aktion | `OWNER` | `EDITOR` | `VIEWER` |
| --- | --- | --- | --- |
| Stand und Völker lesen | ja | ja | ja |
| Volk anlegen, ändern, archivieren | ja | ja | `403` |
| Volk in einen anderen Stand umziehen | Rolle an Quelle **und** Ziel, nur zwischen Ständen derselben Halterin oder desselben Halters | wie `OWNER` | `403` |
| Stand ändern oder löschen, Volk endgültig löschen | ja | `403` | `403` |
| Freigaben ansehen und verwalten | ja | `403` | `403` |

`OWNER` ist `apiaries.owner_sub`; Freigaben haben `EDITOR` oder `VIEWER`. Wer den Stand nicht erreicht, bekommt immer `404`. `403` heißt bei `VIEWER` „You have view-only access to this apiary“, bei `EDITOR` „Only the owner of this apiary can do this“. Ein Umzug zu einem Stand mit anderer Halterin oder anderem Halter ist für alle Rollen `403` („A hive can only move between apiaries of the same owner“): Sonst könnte eine Helferin ein Volk in ihren eigenen Stand holen und dort endgültig löschen, oder die Daten gingen an Menschen, denen die Halterin den Stand nie freigegeben hat. Endgültiges Löschen ist strenger als in Stockkarte (dort dürfen Editoren), weil es nicht umkehrbar ist und Daten der Halterin oder des Halters betrifft.

Die Rolle ermittelt jede Abfrage in SQL (`internal/store/access.go`): eigene Stände, und freigegebene nur, wenn Freigaben gerade zählen und `missing_since` leer ist.

## Verzeichnis

Das Manifest verlangt `core.members.read`. Das Modul liest `GET <VOS_CORE_URL>/api/v1/module/members` ([Mitgliederverzeichnis](../../sdk/kern-erreichen.md#mitgliederverzeichnis)) mit HTTP Basic (Client-ID und Secret), ohne Query-Parameter, mit `If-None-Match`/`ETag`, Zeitlimit 5 Sekunden und Antworten bis 4 MiB.

- **Wann:** nur bei Bedarf und höchstens alle 5 Minuten; ein unbekanntes `sub` beim Hinzufügen erzwingt höchstens alle 30 Sekunden einen Abruf. Gleichzeitige Anfragen teilen sich einen Abruf. Stündlich läuft ein Abgleich im Hintergrund.
- **Was bleibt:** `sub` und Anzeigename aller aktiven Konten, nur im Arbeitsspeicher bis zum nächsten Abruf oder Neustart. Scheitern Abrufe, verwirft das Modul Liste und `ETag`, sobald der letzte erfolgreiche Abruf älter als 15 Minuten ist (geprüft jede Minute, auch ohne Anfragen); antwortet der Kern `401` oder `403`, sofort. Danach ist `userName` in der Liste der Freigaben `null`. Namen kommen nie in die Datenbank.
- **Abgleich:** Nach jedem erfolgreichen Abruf bekommen Freigaben eines fehlenden `sub` (gesperrt, ausgetreten, gelöscht) `missing_since`. Ab dann wirken sie nicht mehr und fehlen in der Mitgliederliste und in `GET /api/directory`. Taucht das `sub` wieder auf, wird `missing_since` gelöscht und die Freigabe wirkt wieder. 30 Tage nach `missing_since` wird die Zeile gelöscht: Eine kurze Sperre oder eine fehlerhafte, etwa leere Antwort des Kerns soll nicht alle Freigaben des Vereins vernichten.
- **Im Zweifel geschlossen:** Ist der letzte erfolgreiche Abruf älter als 15 Minuten (Kern weg, Anmeldung nicht eingerichtet), antwortet der Kern `401` oder `403` (etwa ohne Berechtigung; dann sofort) oder scheitert der Abgleich, zählen Freigaben nicht. Dann sehen und ändern nur Halterinnen und Halter ihre eigenen Stände; die Liste der Freigaben und das Entfernen gehen weiter, das Hinzufügen und `GET /api/directory` antworten `503` (`directory_unavailable`).
- **`GET /api/directory`:** die Auswahl ohne den Aufrufer, nach Name sortiert; Recht „schreiben“.

## Pflicht-Endpunkte

Alle prüfen zuerst das Aufruf-Token nach [Pflicht-Endpunkte](../../sdk/pflicht-endpunkte.md) und greifen erst danach auf Daten zu. Jede Ablehnung ist dieselbe `401`-Antwort, auch für falsche Methoden und unbekannte Pfade.

| Methode und Pfad | Antwort |
| --- | --- |
| `GET /vos/health` | `{"status":"ok","version":…}`, `503` mit `"status":"unavailable"`, wenn die Datenbank nicht antwortet |
| `GET /vos/export?subject=` | `{"module":"imkerei","apiaries":[{…,"hives":[…],"members":[{role,status,joinedAt}]}],"memberships":[{apiaryId,role,status,joinedAt,missingSince}]}` mit allen Feldern und Zeitstempeln; `members` ohne das `sub` der Helfer, `memberships` sind die Freigaben fremder Stände an das Subject |
| `POST /vos/erase?subject=` | beendet alle Sitzungen des Subjects und löscht danach alle seine Stände samt Völkern und Freigaben sowie seine Freigaben an fremden Ständen; idempotent, immer `{"status":"ok"}` |
| `GET /vos/records` | `{"module":"imkerei","records":[…]}`: je Verarbeitung `id`, `storage` (Tabelle oder `memory`), `purpose`, `data_categories`, `data_subjects`, `legal_basis`, `retention`, `recipients`, jeweils `de` und `en` |

Ein unbekanntes Subject ergibt dieselbe Form mit leeren Listen.

## Datenarten

| Wo | Was | Zweck, Rechtsgrundlage | Löschung |
| --- | --- | --- | --- |
| Tabelle `apiaries` | `owner_sub` (pseudonyme Kennung je Modul aus der Anmeldung, nie Konto- oder Mitglieds-ID), Name, Ort, Koordinaten, Prüfart, Zeitstempel | Bestandsführung der eigenen Bienenhaltung; Art. 6 Abs. 1 lit. b und f DSGVO | durch die Halterin oder den Halter oder `/vos/erase` (Austritt, Art. 17) |
| Tabelle `hives` | Name, Notizen, Aufstellungsdatum, Status, Position, Einstellungen, Zeitstempel | wie oben | mit dem Stand oder einzeln |
| Tabelle `apiary_members` | `member_sub` (pseudonyme Kennung des Helfers), Stand, Rolle, Status, `joined_at`, `missing_since`; kein Name, keine E-Mail | Freigabe eines Stands an Helfer; Art. 6 Abs. 1 lit. b und f DSGVO | durch die Halterin oder den Halter, beim Verlassen, mit dem Stand, `/vos/erase` (sofort) oder 30 Tage nach dem Fehlen im Verzeichnis |
| Speicher | Sitzung: pseudonyme Kennung, Anzeigename, Rechte | Anmeldung und Rechteprüfung | nach höchstens 60 Minuten, bei Abmeldung, `/vos/erase` oder Neustart |
| Speicher | Verzeichnis: pseudonyme Kennung und Anzeigename aller aktiven Konten | Auswahl der Helfer, Namen der Helfer, Ende von Freigaben ausgeschiedener Konten | beim nächsten Abruf; scheitern Abrufe, spätestens 16 Minuten nach dem letzten erfolgreichen; bei `401`/`403` des Kerns oder Neustart sofort |

Empfänger von Ständen und Völkern sind die Halterin oder der Halter und die von ihr oder ihm freigegebenen Helfer. Koordinaten sind oft der Wohnort; sie gehen nur an diese und an `/vos/export`. Logs enthalten nur Methode, Routenmuster (ohne IDs und Query), Status und Dauer, beim Verzeichnis nur Status oder Fehler und beim Abgleich nur Anzahlen: kein Token, kein Secret, kein Subject, keine Mitglieds-ID, kein Name, kein Inhalt. Es gibt keine Fremdschlüssel über Modulgrenzen.
