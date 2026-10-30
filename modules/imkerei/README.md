# Modul Imkerei

Bestandsführung für Imkerinnen und Imker im Verein: Stände und Völker, ohne zweites Konto und ohne eigenen Stockkarte-Server. Fachliche Vorlage ist [Stockkarte](https://codeberg.org/oerm/stockkarte) (TypeScript: NestJS, React, Prisma), ein Fork von Hive-Pal; Herkunft und Lizenz stehen in [`NOTICE`](NOTICE).

Entscheidung 2026-10-26: Das Backend entsteht **neu in Go** (wie Kern und Chat), mit Stockkarte als Vorlage für Datenmodell, Regeln und Nachweise. Die React-Oberfläche von Stockkarte wird übernommen und entschlackt. Was der Kern schon kann, baut das Modul nicht nach: Konten und Anmeldung (OIDC des Kerns), Mitglieder, Rechte (`imkerei.*`), Mail, Benachrichtigungen, KI-Gateway, Backup, Transportweg, Monitoring.

## Stand: Etappe 2b-i

Das Modul meldet über den Kern an, erfüllt die Pflicht-Endpunkte und bedient Stände und Völker unter `/api` mit denselben Pfaden und JSON-Formen wie Stockkarte. Seit 1b gibt eine Halterin oder ein Halter einen Stand an Helfer aus dem Verein frei (siehe [Freigaben](#freigaben)). Seit 1c-i führt das Modul die Stockkarte eines Volks: [Zargen](#zargen) und [Durchsichten](#durchsichten) mit Beobachtungen und Notizen. Seit 1c-ii-a hält sie auch fest, was getan wurde: [Aktionen](#aktionen) wie Fütterung, Rähmchen und Pflege, an Durchsichten oder einzeln, und ein Protokoll der Zargen. Seit 1c-ii-b rechnet das Modul die [Bewertung](#bewertung) einer Durchsicht und eines Volks aus den Beobachtungen, mit Warnungen wie „keine Brut“ oder „Schwarmvorbereitung“. Seit 1c-ii-c geht ein ganzer Stand in einem Zug: [Sammel-Durchsichten](#sammel-durchsicht) mit Warteschlange und Fortschritt, der [Stand-Modus](#stand-modus) mit Vorbelegung aus der letzten Durchsicht und die [Schnellkontrolle](#schnellkontrolle) für kurze Beobachtungen im Vorbeigehen. Seit 1c-ii-d hält die Stockkarte fest, wann und warum sich der Status eines Volks ändert ([Statuswechsel](#statuswechsel)), und ein [Ableger](#ableger) entsteht in einem Schritt mit Herkunft und Rückgängig. Seit 1d-i hält das Modul [Behandlungen](#behandlungen) mit Mittel, Charge und Wartezeit fest, führt ein [Lager](#lager) für Tierarzneimittel mit Erwerb, Lieferant und Charge und liefert die Daten des [Bestandsbuchs](#bestandsbuch) nach Art. 108 VO (EU) 2019/6; gelöschte Einträge bleiben bis fünf Jahre nach dem Jahr des letzten Eintrags [gesperrt](#sperre). Seit 1c-ii-e legt eine Person eigene [Futtersorten](#futtersorten) mit Dichte und Zuckergehalt an; Fütterungen rechnen damit und behalten eine Kopie. Seit 1d-ii gibt das Modul das Bestandsbuch eines Kalenderjahres als [Druckansicht](#druckansicht) (A4 quer, auch aus dem Dunkelmodus) und als [CSV](#csv) aus; Name, Anschrift und Registriernummer für den Kopf trägt die Person selbst als [Betriebsdaten](#betriebsdaten) ein. Seit 2a hat das Modul eine [Oberfläche](#oberfläche) im Browser, auch als installierte PWA: Stände, Völker und Durchsichten anlegen, ansehen, bearbeiten und löschen, mit der oberen Leiste des Kerns. Seit 2b-i pflegt die Oberfläche auch die Zargen eines Volks und die Aktionen Fütterung, Rähmchen, Pflege, Notiz und Statuswechsel, an der Durchsicht und einzeln. Seit 2b-ii-a verwaltet sie die eigenen Futtersorten, zeigt archivierte Völker am Stand mit „Wiederherstellen“, löscht ein archiviertes Volk als Halterin oder Halter endgültig und zeigt die Herkunft eines Volks. Alles Weitere (Ableger, Planen, Sammel-Durchsicht, Behandlungen, Freigaben, Diagramme) folgt in eigenen Etappen der Oberfläche. Noch nicht für den Produktivbetrieb gedacht: Das Backup von SQLite-Modulen fehlt noch.

Etappen (siehe `factory/backlog.md`):

1. Go-Backend: 1a Anmeldung, Pflicht-Endpunkte, Stände und Völker; 1b Helfer und Freigaben über das Mitgliederverzeichnis des Kerns; 1c-i Zargen und Durchsichten; 1c-ii-a Aktionen und Zargen-Protokoll; 1c-ii-b Bewertung; 1c-ii-c Sammel-Durchsicht, Stand-Modus und Schnellkontrolle; 1c-ii-d Statuswechsel und Ableger; 1c-ii-e eigene Futtersorten (nach 1d-i umgesetzt); 1d-i Behandlungen, Lager für Tierarzneimittel und Daten des Bestandsbuchs; 1d-ii Ausgabe des Bestandsbuchs (Druck, CSV, Betriebsdaten).
2. Oberfläche aus Stockkarte, entschlackt, mit Design-Tokens aus `web/ui` und der oberen Leiste des Kerns: 2a Gerüst, Stände, Völker und Durchsichten (dieser Stand); danach Zargen und Aktionen, Arbeit am Stand, Behandlungen und Bestandsbuch, Freigaben, Übersicht und Verläufe, Offline-Erfassung.
3. Lager, Honig, Verkauf, alle Nachweise, Kalender, Königinnen, Ernten.
4. KI-Funktionen über das KI-Gateway des Kerns; Umzug bestehender Stockkarte-Daten.

Bis dahin läuft Stockkarte eigenständig weiter.

## Aufbau

Go-Pakete im Wurzel-`go.mod` (`codeberg.org/oerm/vereinos/modules/imkerei/...`); `./scripts/check` prüft sie mit. Abhängigkeiten: nur die Standardbibliothek und `modernc.org/sqlite` (SQLite ohne cgo). Ein Test (`cmd/imkerei/main_test.go`) hält das fest.

| Pfad | Inhalt |
| --- | --- |
| `cmd/imkerei` | Programm: Umgebung lesen, Datenbank öffnen, HTTP-Server mit Zeitlimits, abgelaufene [Sperren](#sperre) beim Start und stündlich löschen, geordnetes Beenden bei SIGTERM |
| `internal/vosauth` | Prüfung der Aufruf-Tokens (`/vos/*`) und ID-Tokens, JWKS-Cache |
| `internal/session` | Anmeldung (`/login`, `/callback`, `/logout`), Sitzungen im Speicher |
| `internal/store` | SQLite: Schema, Migrationen, Abfragen; jede Abfrage ermittelt die Rolle des Aufrufers in SQL (Eigentümer oder gültige Freigabe) |
| `internal/directory` | Mitgliederverzeichnis des Kerns: Abruf mit `ETag`, Zwischenspeicher im Arbeitsspeicher, Abgleich der Freigaben |
| `internal/api` | HTTP-Handler für `/api`, `/vos` und die Anmeldung; jeder andere Pfad geht an `internal/webui` |
| `internal/webui` | Auslieferung der Oberfläche aus `static/` (gebaut aus `web/imkerei`, nur `.gitkeep` in Git), Kopie von `modules/chat/internal/webui` |
| `internal/score` | Bewertung aus den Beobachtungen (wie `score-calculator.ts` von Stockkarte), ohne Datenbank |
| `internal/ui` | Seiten der Anmeldung (de, en) und Druckansicht des Bestandsbuchs |
| `internal/vostest` | Schlüssel und Tokens für Tests |

**Datenbank:** `<IMKEREI_DATA>/imkerei.db` mit WAL, `foreign_keys=ON`, `busy_timeout=5000` und `secure_delete` (gelöschte Daten bleiben nicht in der Datei). Migrationen liegen als SQL in `internal/store/migrations/NNNN_name.sql`, laufen nur vorwärts und werden über `PRAGMA user_version` gezählt. Ist die Datenbank neuer als das Programm, bricht der Start mit einer klaren Meldung ab.

**Image:** `docker build -f modules/imkerei/Dockerfile .` aus der Wurzel des Repositorys. Die erste Stufe (`node:22-alpine`, per Digest festgeschrieben) installiert mit `pnpm install --frozen-lockfile --filter "@vereinos/imkerei..."` nur, was die Oberfläche braucht, und baut sie; `Dockerfile.dockerignore` lässt dafür nur die Workspace-Dateien unter `web/`, `web/*/package.json`, `web/ui/src` und `web/imkerei` durch, ohne `node_modules` und Tests. Danach mehrstufig von `golang:1-alpine` (per Digest festgeschrieben, Go 1.27.3; Aktualisieren siehe Kommentar im `Dockerfile`) nach `scratch`, ohne cgo, `-trimpath`, Benutzer `65532`, `/data` gehört `65532`, `GOMEMLIMIT=32MiB`. Läuft mit `--read-only` und dem Volume des Supervisors unter `/data`.

## Oberfläche

`web/imkerei` (Paket `@vereinos/imkerei`): React 19, React Router 7 als Bibliothek (SPA, kein SSR), Tailwind 4 mit den Material-3-Tokens aus `web/ui`, i18next mit `de` und `en` (Sprache nach dem Browser), `@tanstack/react-query` über einen kleinen `fetch`-Client, Formulare mit `react-hook-form` und `zod`. Übernommen aus Stockkarte und entschlackt; jede übernommene Datei nennt ihre Vorlage im Kopf. Mobil zuerst, ohne Seitenleiste: oben die [Leiste des Kerns](../../sdk/topbar.md) (`<vos-topbar current="imkerei">`, geladen von `coreUrl` aus `GET /api/me`), darunter Brotkrumen Stand › Volk › Durchsicht.

| Weg | Inhalt |
| --- | --- |
| `/` | leitet auf `/apiaries` um |
| `/apiaries` | eigene und freigegebene Stände mit Rolle; ohne Stände „Ersten Stand anlegen“; im Kopf „Futtersorten“ |
| `/feed-types` | eigene Futtersorten (`GET /api/users/feed-types` ohne `apiaryId`, Schlüssel `['feed-types','own']`) mit Form, Zuckergehalt und Dichte oder „fest“, darunter „Archiviert“; ohne Sorten „Noch keine eigenen Futtersorten – die 10 eingebauten stehen immer zur Wahl“. „Sorte anlegen“/„Bearbeiten“ im Dialog: Name (getrimmt, 1–80), Form (8 Werte), Zuckergehalt 0–100, Dichte größer 0 bis 2 nur bei `SYRUP`, `INVERT_SYRUP`, `HONEY`, `OTHER` (leer oder feste Form: `null`); `POST` ohne `archived`, `PUT` mit `label`, `form`, `density`, `sugarContent`. Archivieren/Wiederherstellen ist `PUT {archived}`, Löschen nach Bestätigung `DELETE` (`204`). `409` steht am Feld Name. Jede Änderung macht `['feed-types']` ungültig, also auch die Listen je Stand der Fütterung. Knöpfe nur mit `imkerei.staende.schreiben` |
| `/apiaries/create`, `/apiaries/:id/edit` | Name, Ort, Breite, Länge, Art der Durchsicht |
| `/apiaries/:id` | Stand mit seinen Völkern (`GET /api/hives?apiaryId=&includeInactive=true`): oben alle nicht archivierten mit Status (auch tote und verkaufte), darunter eingeklappt „Archivierte Völker (n)“ mit Link und, ab `EDITOR`, „Wiederherstellen“ (`PATCH /api/hives/{id}` mit `{status:'ACTIVE'}`, immer `ACTIVE`, weil der Server den Status vor dem Archivieren nicht kennt); Löschen nach Bestätigung (mit allen Völkern und Durchsichten) |
| `/hives/create?apiaryId=`, `/hives/:id/edit` | Name, Stand, Status, Aufstelldatum, Notizen; der `PATCH` schickt nie `settings` oder `boxes` |
| `/hives/:id` | Volk: Status, Bewertung, Warnungen der letzten Durchsicht; Abschnitt **Zargen** als Stapel von oben nach unten (Art, Variante, Rähmchen) mit „Zargen bearbeiten“, ohne Zargen „Noch keine Zargen – Zargen einrichten“; Durchsichten; Abschnitt **Aktionen** (`GET /api/actions?hiveId=`, neueste zuerst) mit Datum, Verfasser und Link zur Durchsicht, „Aktion erfassen“, je Aktion Bearbeiten und Löschen nach Bestätigung (`POST`, `PUT`, `DELETE /api/actions/{id}`); Abschnitt **Herkunft** nur mit `parentHive` oder `offspring` („Ableger von“ mit Link und Status, Liste der Ableger); Archivieren (`DELETE /api/hives/{id}`). Ein archiviertes Volk ist nur zu lesen und hat im Kopf „Wiederherstellen“ (ab `EDITOR`) und „Endgültig löschen“ (nur `OWNER`, `DELETE /api/hives/{id}/permanent`, `204`): Die Bestätigung nennt Zargen, Durchsichten, Aktionen und Schnellkontrollen und dass Behandlungen gesperrt bleiben; danach geht es mit `replace` zum Stand. Endgültig löschen geht nur nach dem Archivieren |
| `/hives/:id/boxes` | Zargen von oben nach unten: Art, Variante (über der untersten nur die passenden), Rähmchenmaß (`GET /api/frame-sizes`, vorbelegt nach der Variante), Rähmchen, Höchstzahl, Absperrgitter, eingewintert; nach oben, nach unten, entfernen, hinzufügen (höchstens 20; eine neue übernimmt Variante und Maß der obersten, die erste beginnt mit Deutsch Normalmaß). „Speichern“ schickt `PUT …/boxes` mit allen Zargen, Positionen 0…n−1 ab unten, `color` unverändert; „Abbrechen“ verwirft, beim Verlassen des Browsers mit Änderungen fragt er nach |
| `/hives/:hiveId/inspections/create`, `/inspections/:id/edit` | Datum, Uhrzeit (leer: ganzer Tag), Status, Beobachtungen (bei `subjective` Einschätzung 0–10, bei `data_driven` Rähmchen zählen), Notizen, Aktionen (höchstens 50); der `POST` schickt die Aktionen mit, der `PATCH` nur, wenn sich der Abschnitt geändert hat (siehe unten) |
| `/inspections/:id` | Bewertung aus der Antwort, Beobachtungen, Notizen, Aktionen zum Lesen; Löschen nach Bestätigung, mit `FRAME`-Aktionen und dem Kästchen „Rähmchen von den Zargen zurücknehmen“ mit `?revertFrames=true` (Standard aus) |

Die Rechte prüft der Server; die Oberfläche blendet Knöpfe zum Anlegen, Bearbeiten und Löschen aus ohne `imkerei.staende.schreiben` oder bei Rolle `VIEWER` (Stand bearbeiten und löschen sowie Volk endgültig löschen nur als `OWNER`). `401` leitet einmal auf `/login`; kommt direkt danach wieder `401`, bleibt die Seite stehen und bietet „Anmelden“ an. `403` zeigt „Keine Berechtigung“, `404` „Nicht gefunden“, alles andere eine eigene Meldung, nie den Text des Servers. Bestätigungen kommen in einem nativen `<dialog>` mit dem Fokus auf „Abbrechen“, Aktionen in einem mit dem Fokus auf dem ersten Feld; Escape schließt beide. Ohne Netz sind Speichern und Löschen aus, der Knopf nennt den Grund (`aria-describedby`).

**Aktionen in der Oberfläche:** Bearbeiten lassen sich `FEEDING`, `FRAME`, `MAINTENANCE`, `NOTE` und `STATUS_CHANGE`; `TREATMENT`, `SPLIT`, `BOX_CONFIGURATION` und `OTHER` bleiben zum Lesen. Eine Fütterung wählt eine der 10 eingebauten Sorten, eine nicht archivierte Sorte aus `GET /api/users/feed-types?apiaryId=` (am fremden Stand die der Halterin oder des Halters) oder „Andere“ mit Freitext; sie schickt `feedType`, `feedTypeId`, `amount`/`unit` gleich `enteredAmount`/`enteredUnit` (`g`, `kg`, `ml`, `l`; Volumen nur mit bekannter Dichte), bei eingebautem Sirup dessen Verhältnis als `concentration`, bei eigener Sirup-Sorte eine optionale Konzentration, nie `density` oder `sugarContent`. Ein Statuswechsel bietet `ARCHIVED` nicht an (Archivieren hat einen eigenen Knopf); danach lädt das Volk neu, weil das Modul den Status nachrechnet.

**`actions` im `PATCH` einer Durchsicht:** Solange der Abschnitt „Aktionen“ unverändert ist, fehlt der Schlüssel `actions`, alle Aktionen bleiben. Wurde er geändert, schickt der `PATCH` die ganze Liste; bestehende Aktionen laufen durch `toActionInput()` (`src/lib/actions.ts`): nur Eingabefelder, bei Fütterung `amount`/`unit` aus `enteredAmount`/`enteredUnit` und ohne `density`, `sugarContent`, `amountG`, `sugarG`, beim Statuswechsel ohne `fromStatus`, bei Behandlungen ohne `withdrawalPeriodDays`. So behält das Modul sie mit `id` und Verfasser (`internal/api/ui_echo_test.go`); fremde Verfasserschaft ändert sich nicht. Das gilt auch für Behandlungen, deren Menge die Antwort gerundet oder in einer anderen Einheit zeigt (2000 ml als `2 L`, 12,34 g als `12.3 g`), für Fütterungen anderer Clients mit `amount` in einer anderen Einheit als `enteredAmount` oder mit eigener `density`/`sugarContent`, und für die nur lesbaren Arten `BOX_CONFIGURATION` und `OTHER`, die unverändert zurückgehen. `SPLIT` steht nie an einer Durchsicht (ein Ableger legt Aktionen ohne Durchsicht an, `POST`/`PATCH` lehnen `SPLIT` mit `400` ab) und kommt deshalb in dieser Liste nicht vor. Rähmchen erfasst die Oberfläche als Auswahl „hinzugefügt“/„entnommen“ und positive Anzahl (die Zahlentastatur des iPhones hat kein Minus) und schickt die Zahl mit Vorzeichen.

**PWA:** `manifest.webmanifest`, `icon.svg` und ein eigener Service Worker `sw.js` ohne Bibliothek. Er hält nur die App-Hülle im Cache `imkerei-<build>` (die Liste der Dateien und die Kennung trägt der Build ein) und löscht ältere beim Aktivieren. Navigationen gehen zuerst ans Netz, ohne Netz kommt die Hülle aus dem Cache und die Seite zeigt „Keine Verbindung“; Speichern geht dann nicht. `/api`, `/vos`, `/login`, `/callback`, `/logout`, Schreibaufrufe und fremde Origins (die Leiste vom Kern) fasst er nicht an. Registriert wird er nur im Produktions-Build.

**Auslieferung** (`internal/webui`): `index.html` und App-Routen mit `Cache-Control: no-store`, `assets/` unveränderlich (`immutable`), sonst `no-cache`; `.webmanifest` als `application/manifest+json`. `/api`, `/vos`, `/login`, `/callback`, `/logout` und fehlende Dateien bekommen nie die Hülle. Ohne Build antwortet `/` mit `404 {"error":"ui_not_built"}`. Eine eigene CSP setzt das Modul für die Oberfläche nicht: Es gilt die Standard-CSP des Ingress, die Skript und Abruf vom Kern erlaubt.

### Entwicklung der Oberfläche

```sh
cd web && pnpm install                              # einmalig
cd web && pnpm --filter @vereinos/imkerei dev       # Vite auf http://localhost:5175
cd web && pnpm build                                # baut alle Oberflächen, die Imkerei nach modules/imkerei/internal/webui/static/
```

Der Dev-Server leitet `/api`, `/login`, `/callback` und `/logout` an das Modul weiter (`VOS_IMKEREI_DEV_SERVER`, Standard `http://127.0.0.1:8080`). Für eine Anmeldung über den Dev-Server muss `VOS_MODULE_URL` dessen Adresse sein. Nach `pnpm build` das Modul neu übersetzen und starten: Es bettet `static/` ein. `./scripts/check` prüft über `pnpm -r` Typen und Tests mit (vitest mit jsdom, `fetch` gegen ein nachgebautes Modul in `src/test/fake-server.ts`).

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

Pfade und JSON wie in Stockkarte (`packages/shared-schemas/src/apiaries`, `…/hives`, `…/frame-sizes`, `…/inspections`, `…/actions`, `…/batch-inspections`, `…/quick-checks`, `…/today`, `…/treatments`, `…/inventory`). Fehler in der Form von NestJS: `{"statusCode":404,"message":"Not Found","error":"Not Found"}`.

| Methode und Pfad | Recht | Antwort |
| --- | --- | --- |
| `GET /api/me` | lesen | `{"name","rights","coreUrl"}`; `coreUrl` ist `VOS_OIDC_ISSUER`, die öffentliche Adresse des Kerns, von der die Oberfläche die obere Leiste lädt |
| `GET /api/apiaries` | lesen | `{"apiaries":[…],"pendingMemberships":0}`, eigene und freigegebene Stände |
| `POST /api/apiaries` | schreiben | `201`, der Stand |
| `GET`, `PATCH`, `DELETE /api/apiaries/{id}` | lesen, schreiben | der Stand; `DELETE` löscht Völker samt Zargen, Durchsichten und Aktionen, Sammel-Durchsichten, Schnellkontrollen und die Freigaben mit |
| `GET /api/hives` | lesen | Liste der Völker aller lesbaren Stände |
| `POST /api/hives` | schreiben | `201`, `{"id","status"}` |
| `GET`, `PATCH /api/hives/{id}` | lesen, schreiben | das Volk |
| `DELETE /api/hives/{id}` | schreiben | das Volk, Status `ARCHIVED` |
| `DELETE /api/hives/{id}/permanent` | schreiben | `204`, endgültig gelöscht, mit Zargen, Durchsichten, Aktionen, Schnellkontrollen und seinen Einträgen in Sammel-Durchsichten |
| `PUT /api/hives/{id}/boxes` | schreiben | das Volk wie bei `GET`; Body `{"boxes":[…]}` ersetzt alle Zargen und protokolliert die Änderung |
| `POST /api/hives/{id}/split` | schreiben | `201`, `{"splitId","sourceHiveId","newHiveId"}`; ein [Ableger](#ableger) |
| `DELETE /api/hives/{id}/splits/{splitId}` | schreiben | `200`, `{"success":true}`; nimmt den Ableger zurück, `?force=true` auch mit Einträgen der Tochter |
| `GET /api/frame-sizes` | lesen | `[FrameSize]`, die eingebauten Rähmchenmaße |
| `GET /api/inspections` | lesen | Durchsichten aller lesbaren Stände, neueste zuerst |
| `POST /api/inspections` | schreiben | `201`, `{"id","hiveId","status","date"}` |
| `GET /api/inspections/{id}` | lesen | die Durchsicht; unbekannt oder fremd `404` (Stockkarte: `null`) |
| `PATCH /api/inspections/{id}` | schreiben | `{"id","hiveId","status","date","isAllDay"}` |
| `DELETE /api/inspections/{id}` | schreiben | `200`, Text `Inspection #<id> has been successfully removed`; mit `?revertFrames=true` gehen die Rähmchen ihrer Aktionen zurück |
| `GET /api/inspections/status/overdue` | lesen | alle `OVERDUE`, älteste zuerst |
| `GET /api/inspections/status/due-today` | lesen | `SCHEDULED` des heutigen Tags (UTC), älteste zuerst |
| `GET /api/actions` | lesen | Aktionen aller lesbaren Stände, neueste zuerst |
| `POST /api/actions` | schreiben | `201`, die Aktion; Body `{"hiveId","date"?,"type","notes"?,"details"}` |
| `PUT /api/actions/{id}` | schreiben | die Aktion; Body `{"date"?,"type"?,"notes"?,"details"?}` |
| `DELETE /api/actions/{id}` | schreiben | `200`, `{"message":"Action deleted successfully"}` |
| `GET /api/batch-inspections` | lesen | Sammel-Durchsichten aller lesbaren Stände, neueste zuerst |
| `POST /api/batch-inspections` | schreiben | `201`, die Sammel-Durchsicht; Body `{"name","apiaryId","hiveIds"}` |
| `GET`, `PATCH`, `DELETE /api/batch-inspections/{id}` | lesen, schreiben | die Sammel-Durchsicht; `PATCH` mit `{"name"?}` nur bei `DRAFT`; `DELETE` in jedem Status, `200`, `{"message":"Batch inspection deleted successfully"}` |
| `PATCH /api/batch-inspections/{id}/reorder` | schreiben | die Sammel-Durchsicht; Body `{"hiveOrders":[{"hiveId","order"}]}`, nur bei `DRAFT` |
| `POST /api/batch-inspections/{id}/start` | schreiben | `201`, die Sammel-Durchsicht, jetzt `IN_PROGRESS` |
| `GET /api/batch-inspections/{id}/current` | lesen | `{"batchInspectionHive","position","hasNext","hasPrevious"}` |
| `POST /api/batch-inspections/{id}/skip` | schreiben | `201`, das neue `current` |
| `DELETE /api/batch-inspections/{id}/hives/{hiveId}` | schreiben | die Sammel-Durchsicht, das Volk ist `CANCELLED` |
| `POST /api/batch-inspections/{id}/inspect` | schreiben | `201`, `{"inspection":{"id","hiveId","status","date"},"next"}`; Body wie `POST /api/inspections` |
| `GET /api/today/round/{apiaryId}` | lesen | `{"apiary":{"id","name"},"hives":[…]}`, der [Stand-Modus](#stand-modus) |
| `GET /api/quick-checks` | lesen | Schnellkontrollen aller lesbaren Stände, neueste zuerst |
| `POST /api/quick-checks` | schreiben | `201`, die Schnellkontrolle; Body `{"hiveId"?,"apiaryId","date"?,"note"?,"tags"?}` |
| `GET /api/quick-checks/{id}` | lesen | die Schnellkontrolle |
| `DELETE /api/quick-checks/{id}` | schreiben | `204` |
| `GET /api/apiaries/{id}/members` | lesen | `[ApiaryMember]`, die gültigen Freigaben |
| `POST /api/apiaries/{id}/members` | schreiben | `201`, `ApiaryMember`; Body `{"userId","role"}` |
| `PATCH /api/apiaries/{id}/members/{memberId}` | schreiben | `ApiaryMember`; Body `{"role"}`, `status` nur als `ACTIVE` |
| `DELETE /api/apiaries/{id}/members/{memberId}` | schreiben | `204` |
| `DELETE /api/apiaries/{id}/members/me` | lesen | `204`: ein Helfer verlässt den Stand |
| `GET /api/directory` | schreiben | `{"members":[{"userId","name"}]}`, die Auswahl für Freigaben |
| `GET /api/users/feed-types` | lesen | `[UserFeedType]`, die eigenen [Futtersorten](#futtersorten), auch archivierte; mit `apiaryId` (oder `x-apiary-id`) eines fremden Stands stattdessen die der Halterin oder des Halters (ab Rolle `EDITOR`, ein `VIEWER` bekommt `[]`) |
| `POST /api/users/feed-types` | schreiben | `201`, die eigene Sorte |
| `PUT`, `DELETE /api/users/feed-types/{id}` | schreiben | die Sorte bzw. `204`; nur eigene |
| `GET /api/treatment-products` | lesen | `[TreatmentProduct]`, eingebaute und eigene Mittel; mit `apiaryId` (oder `x-apiary-id`) eines erreichbaren Stands ab Rolle `EDITOR` auch die der Halterin oder des Halters, siehe [Behandlungen](#behandlungen) |
| `POST /api/treatment-products` | schreiben | `201`, das eigene Mittel |
| `PUT`, `DELETE /api/treatment-products/{id}` | schreiben | das Mittel bzw. `{"success":true}`; nur eigene |
| `GET /api/veterinary-medicines` | lesen | `{"source","medicines"}`, der Katalog zugelassener Varroazide |
| `GET /api/inventory/items` | lesen | `[StockItem]`, das eigene [Lager](#lager); archivierte mit `?includeArchived=true` |
| `POST /api/inventory/items` | schreiben | `201`, der Lagerposten |
| `PATCH`, `DELETE /api/inventory/items/{id}` | schreiben | der Posten bzw. `204`; mit Bewegungen `409` |
| `GET`, `POST /api/inventory/items/{id}/movements` | lesen, schreiben | `[StockMovement]` (neueste zuerst) bzw. `201`, Erwerb oder Korrektur |
| `GET /api/inventory/items/{id}/lots` | lesen | `[{"lotNumber","expiryDate","quantity"}]`, Chargen mit Rest |
| `GET /api/inventory/medicine-records?from&to` | drucken | `{"acquisitions":[…],"administrations":[…]}`, die Daten des [Bestandsbuchs](#bestandsbuch) |
| `GET /api/inventory/medicine-records/{year}/print` | drucken | HTML, das Bestandsbuch des Kalenderjahres als [Druckansicht](#druckansicht) |
| `GET /api/inventory/medicine-records/{year}/csv` | drucken | `text/csv`, die Einträge des Kalenderjahres als [CSV](#csv) |
| `GET`, `PUT /api/users/keeper-profile` | drucken | `{"name","address","registrationNumber","updatedAt"}`, die eigenen [Betriebsdaten](#betriebsdaten); ohne Eintrag alle `null` |

Rechte: „lesen“ ist `imkerei.staende.lesen`, „schreiben“ `imkerei.staende.schreiben`, „drucken“ `imkerei.nachweise.drucken`. Ohne Sitzung `401`, ohne Recht `403`. Die Rechte des Kerns gelten zuerst, danach die [Rolle am Stand](#rollen). Wer einen Stand oder ein Volk gar nicht erreicht, bekommt `404` (nicht `403`), auch beim Anlegen eines Volks in einem fremden Stand.

- **Stand:** `id`, `name` (1–200 Zeichen), `location` (bis 500), `latitude` (−90…90), `longitude` (−180…180), `settings.inspectionType` (`subjective` oder `data_driven`, Standard `data_driven`), `hiveCount` (alle Völker, auch archivierte), `role` (`OWNER`, `EDITOR` oder `VIEWER`: die Rolle des Aufrufers), `isShared` (`true` für einen fremden, freigegebenen Stand), `featurePhotoId` und `featurePhotoUrl` immer `null`.
- **Volk:** `id`, `name`, `apiaryId` (Pflicht beim Anlegen, anders als in Stockkarte), `notes` (bis 10 000 Zeichen), `installationDate` (ISO 8601), `status` (`ACTIVE`, `INACTIVE`, `DEAD`, `SOLD`, `UNKNOWN`, `ARCHIVED`), `positionRow`, `positionCol` (0–1000), `settings` (`autumnFeeding` mit Monaten 1–12 und `amountKg`, `inspection` mit `frequencyDays` 1–365 und `calendarEnabled`), `boxes` (siehe [Zargen](#zargen)), `updatedAt`. Ohne `settings` bekommt ein neues Volk die Vorgaben von Stockkarte; `PATCH` mit `settings` ersetzt sie ganz. `POST` nimmt `boxes` an, `PATCH` prüft und ignoriert sie wie Stockkarte. Aus den letzten zwei `COMPLETED`-Durchsichten kommen `lastInspectionDate`, `lastInspectionStrength`, `lastInspectionTotalFrames`, `previousInspectionStrength` und die [Bewertung](#bewertung) der letzten: `hiveScore`, `lastInspectionOverallScore` und `lastInspectionWarnings`. `GET`, `PATCH`, `DELETE` und `PUT …/boxes` liefern außerdem die Herkunft: `parentHiveId`, `parentHive:{id,name,status}` (das Muttervolk) und `offspring:[{id,name,status}]` (die Ableger, nach Name). Ein Volk, das der Leser nicht erreicht, fehlt: `parentHiveId` und `parentHive` sind dann `null`, die Liste nennt es nicht. In der Liste der Völker fehlen `parentHiveId` und `parentHive`, `offspring` ist dort `[]`. Was noch nicht gebaut ist, kommt leer: `alerts:[]`, `activeQueen:null`.
- **Liste der Völker:** Filter `apiaryId` (Header `x-apiary-id` geht vor, `all` heißt alle Stände), `status`, `includeInactive`, `includeBoxes`. Ohne `status` und ohne `includeInactive=true` nur `ACTIVE`, wie `findAll` in Stockkarte. `boxes` nur mit `includeBoxes=true`. Die Liste braucht unabhängig von der Zahl der Völker gleich viele Abfragen.
- **Eingaben:** unbekannte Felder ergeben `400`, Bodies höchstens 64 KiB (`413`). `PATCH` ändert nur die gesendeten Felder; `null` leert ein optionales Feld.
- **CSRF:** Schreibende Aufrufe brauchen `Origin` = `VOS_MODULE_URL` (sonst `403`) und bei `POST`/`PATCH` `Content-Type: application/json` (sonst `415`). Nur `…/start` und `…/skip` einer Sammel-Durchsicht nehmen keinen Body; ohne Body brauchen sie keinen `Content-Type`.
- **Header:** `Cache-Control: no-store` auf `/api` und `/vos`, `X-Content-Type-Options: nosniff` überall, CSP `default-src 'self'` auf HTML.

## Freigaben

Die Halterin oder der Halter gibt einen Stand an andere Mitglieder frei. Anders als in Stockkarte gibt es keine Einladungslinks: Die Person kommt aus dem [Mitgliederverzeichnis](#verzeichnis) des Kerns, und die Freigabe gilt sofort (`status` immer `ACTIVE`, `pendingMemberships` immer `0`).

- **`ApiaryMember`:** `{id, userId, userName, role, status, joinedAt}`. `userId` ist die pseudonyme Kennung (`sub`) des Helfers, keine UUID; `userName` kommt zur Laufzeit aus dem Verzeichnis (`null`, wenn es ihn gerade nicht kennt). `userEmail` aus Stockkarte entfällt.
- **Hinzufügen:** `POST …/members` mit `{"userId","role"}`. Ein `sub`, das nicht im Verzeichnis steht, ergibt `400`; ist es unbekannt, ruft das Modul das Verzeichnis vorher neu ab (höchstens alle 30 Sekunden). Sich selbst oder eine Person zum zweiten Mal: `409`. `role` ist `EDITOR` oder `VIEWER`, alles andere `400`. Ohne frisches Verzeichnis: `503` (`directory_unavailable`).
- **Ändern und Entfernen:** nur die Halterin oder der Halter. Eine `memberId` eines anderen Stands ergibt `404`.
- **Verlassen:** `DELETE …/members/me`; wer dort kein Helfer ist, bekommt `404`. Dafür reicht das Recht „lesen“, weil es nur Zugriff wegnimmt.
- **Was der Helfer sieht:** den Stand mit Ort und Koordinaten (oft der Wohnort der Halterin oder des Halters) und alle Völker. Das entscheidet die Halterin oder der Halter mit der Freigabe.

## Zargen

Eine Zarge (`Box` in Stockkarte) ist `{id, position, frameCount, maxFrameCount, hasExcluder, color?, addedAt, type, variant?, frameSizeId?, frameSize?, winterized}`. `GET`, `PATCH` und `PUT …/boxes` liefern sie mit `frameSize`, die Liste der Völker nur mit `includeBoxes=true`.

- **Ersetzen:** `PUT /api/hives/{id}/boxes` mit `{"boxes":[…]}` ersetzt alle Zargen in einem Schritt (`updateBoxes`). Eine `id` einer bisherigen Zarge dieses Volks bleibt, sonst vergibt das Modul eine neue. Ohne `addedAt` bleibt der Zeitpunkt der bisherigen Zarge mit derselben `id`, sonst mit derselben `position`, sonst gilt jetzt.
- **Protokoll:** Ändern sich dabei die Zahl der Zargen oder die Summe der Rähmchen, legt dieselbe Transaktion eine Aktion `BOX_CONFIGURATION` an: `boxesAdded`, `boxesRemoved`, `framesAdded`, `framesRemoved`, `totalBoxes`, `totalFrames` und (neu gegenüber Stockkarte) `boxes:[{type,frameCount}]` nach Position, Notiz wie in Stockkarte englisch („Box configuration updated: +1 boxes +10 frames“), Datum jetzt, ohne Durchsicht und ohne Verfasser. Dieselben Zahlen noch einmal legen nichts an.
- **Prüfung:** Pflicht sind `position` (0–1000), `frameCount` (0–1000), `hasExcluder` und `type` (`BROOD`, `HONEY`, `FEEDER`); `maxFrameCount` 1–1000 (Standard 10), `variant` einer der 19 Werte von `BoxVariant`, `color` als `#rgb` oder `#rrggbb`, `addedAt` ISO 8601. Höchstens 20 Zargen, jede Position einmal. Eine Variante, die nicht zur Zarge an Position 0 passt (`isVariantCompatible`: gleiches System, `CUSTOM` passt immer), ergibt `400`.
- **Rähmchenmaße:** Nur die 31 eingebauten Maße aus Stockkarte (`GET /api/frame-sizes`, `isBuiltIn:true`, `status:"APPROVED"`, `createdByUserId:null`), fest im Code mit festen IDs. Eine andere `frameSizeId` ergibt `400`. Eigene Maße mit Freigabe kommen später.

## Durchsichten

Eine Durchsicht (`Inspection` in Stockkarte) ist `{id, hiveId, date, isAllDay, temperature, weatherConditions, notes, observations, status, score?, actions:[…], createdByUserName}`; `actions` sind ihre [Aktionen](#aktionen), älteste zuerst. Gewichte folgen später.

- **Anlegen:** Pflicht sind `hiveId` und `date` (ISO 8601 mit `Z` oder Versatz). Eine `id` des Clients muss eine UUID sein; ist sie vergeben, kommt `409`. `isAllDay` ist ohne Angabe `true`.
- **Status:** `SCHEDULED`, `OVERDUE`, `COMPLETED`, `CANCELLED`. Ohne `status` ist eine Durchsicht in der Zukunft `SCHEDULED`, sonst `COMPLETED`. Vor jedem lesenden Aufruf setzt das Modul alle `SCHEDULED` mit Datum vor heute 00:00 UTC auf `OVERDUE`; das ersetzt den Cron-Job von Stockkarte ohne Hintergrundjob und schreibt nur, wenn es etwas zu ändern gibt.
- **Ändern:** `PATCH` ändert nur die gesendeten Felder. `observations` ersetzt alle Beobachtungen, `notes` die Notiz; `notes:null` oder `""` löscht sie. `actions` ersetzt alle Aktionen der Durchsicht. Ein anderes `hiveId` folgt der Regel des Volk-Umzugs: Rolle `EDITOR` oder `OWNER` an Quelle und Ziel und dieselbe Halterin oder derselbe Halter, sonst `403`. Ändern sich `hiveId` oder `date`, ziehen die Aktionen der Durchsicht mit (Stockkarte lässt sie stehen).
- **Löschen:** `DELETE` löscht Beobachtungen und Aktionen mit. Mit `?revertFrames=true` nimmt dieselbe Transaktion vorher die Rähmchen ihrer `FRAME`-Aktionen von den Brutzargen zurück, ohne den Parameter bleiben die Zargen.
- **Liste:** Filter `hiveId`, `startDate`, `endDate`, `status` und der Stand wie bei Völkern (`x-apiary-id` oder `apiaryId`, fremd `404`); neueste zuerst.
- **Beobachtungen** wie `observationSchema`, gespeichert als Typ/Wert-Zeilen mit den Typnamen von Stockkarte (`strength`, `capped_brood`, `additional_calm`, `reminder_needs_super` …), damit ein späterer Import 1:1 passt. Ganze Zahlen: `uncappedBrood`, `cappedBrood`, `honeyStores`, `pollenStores` 0–10; `strength`, `queenCells` und die Rähmchenzahlen 0–1000. `broodPattern`, `additionalObservations` und `reminderObservations` nur mit ihren Werten; die Listen kommen in der Reihenfolge ihres Enums zurück, jeder Wert einmal.
- **Weitere Grenzen:** `temperature` −50…60 (nur von Hand, kein Wetterabruf), `weatherConditions` bis 50 Zeichen, `notes` bis 10 000 Zeichen, höchstens 50 `actions`. Nicht leere `weights` ergeben `400` („weights are not supported yet“), eine leere Liste ist erlaubt. Fehlertexte nennen nur das Feld, nie den Wert.
- **Bewertung:** `score` mit `overallScore`, `populationScore`, `storesScore`, `queenScore` (je 0–10 oder `null`) setzt Werte von Hand, die übrigen rechnet das Modul (siehe [Bewertung](#bewertung)).

### Verfasser

`inspections.created_by_sub` hält die pseudonyme Kennung dessen, der die Durchsicht angelegt hat; einen Namen speichert das Modul nie. `createdByUserName` entsteht beim Lesen: für die eigene Kennung aus der Sitzung, sonst aus dem [Verzeichnis](#verzeichnis), und ist `null`, wenn es die Person gerade nicht kennt oder nicht frisch ist.

Für [Aktionen](#aktionen) gilt dasselbe mit `actions.created_by_sub`, für [Schnellkontrollen](#schnellkontrolle) mit `quick_checks.created_by_sub`. Betroffene einer Durchsicht ist die Halterin oder der Halter: Durchsicht, Beobachtungen und Notizen gehören zur Stockkarte des Volks, auch wenn ein Helfer sie geschrieben hat. Für den Helfer ist nur die Verknüpfung personenbezogen. Sie endet (`created_by_sub = NULL`), wenn `/vos/erase` des Helfers läuft oder er 30 Tage im Verzeichnis fehlt und keine Freigabe mehr hat (im selben Abgleich, mit dem Verfall seiner Freigaben). Entfernt die Halterin oder der Halter einen Helfer, bleibt die Verknüpfung, damit die Stockkarte nachvollziehbar bleibt, solange er im Verzeichnis steht.

Der Abgleich löst die Verknüpfung über die Kennung, nicht über den Stand: Auch nach einem Umzug des Volks in einen anderen Stand, nach dem Verlassen des Stands (`members/me`) oder dem Entfernen durch die Halterin oder den Halter endet sie 30 Tage nach dem Fehlen im Verzeichnis. Der Abgleich und `/vos/erase` erfassen Durchsichten, Aktionen und Schnellkontrollen gemeinsam. Seit wann eine Verfasser-Kennung fehlt, hält die Tabelle `missing_authors` fest (beim ersten Fehlen eingetragen, beim Wiederauftauchen gelöscht; hatte der Helfer noch eine Freigabe, zählt deren `missing_since`). Durchsichten an eigenen Ständen behalten die Kennung bis zum `/vos/erase` der Halterin oder des Halters. Ohne frisch abgerufenes Verzeichnis läuft kein Abgleich, es wird also nichts gelöst.

## Bewertung

Die Bewertung (`scoreSchema` in Stockkarte) ist `{overallScore, populationScore, storesScore, queenScore, warnings, confidence}`. Das Modul rechnet sie wie `score-calculator.ts` von Stockkarte aus den Beobachtungen und speichert nichts davon: Sie entsteht bei jedem Lesen neu.

- **Volk** (`populationScore`): Stärke ×2, verdeckelte Brut ×1, offene Brut ×1. Mit `totalFrames` über 0 und Bruträhmchen (`eggsFrames`, `uncappedBroodFrames`, `cappedBroodFrames`) zählt stattdessen ihr Anteil an allen Rähmchen ×10, höchstens 10. Die Stärke wird wie in Stockkarte nicht auf 10 begrenzt.
- **Futter** (`storesScore`): Honig ×2, Pollen ×1, mit `totalFrames` über 0 und Futterrähmchen (`honeyFrames`, `nectarFrames`, `pollenFrames`) ihr Anteil ×10.
- **Königin** (`queenScore`): 10 − Weiselzellen (höchstens 10) ×2, verdeckelte Brut ×2, offene Brut ×2, Schwarmzellen (ja 0, nein 10) ×1, Nachschaffungszellen (ja 0, nein 10) ×1, Königin gesehen (ja 10, nein 0) ×1.
- **Gesamt** (`overallScore`): Volk ×2, Futter ×1, Königin ×1, aus den ungerundeten Teilwerten.
- Jeder Wert ist das gewichtete Mittel der beobachteten Größen, `null`, wenn keine beobachtet ist. Gerundet wird auf zwei Stellen wie `toFixed(2)`: Der genaue Wert der Gleitkommazahl entscheidet, 0.125 ergibt 0.13, 2.675 ergibt 2.67.
- **Warnungen** in dieser Reihenfolge: `no_brood` (alle angegebenen Bruträhmchen zusammen 0, ohne Bruträhmchen verdeckelte und offene Brut beide 0), `swarm_preparation` (Schwarmzellen und mehr als 0 Weiselzellen), `supersedure` (Nachschaffungszellen und mehr als 0 Weiselzellen). Die Texte dazu kommen mit der Oberfläche.
- **`confidence`:** Anteil der Teilwerte Volk, Futter und Königin, die nicht `null` sind (0, ⅓, ⅔ oder 1).
- **Von Hand gesetzt:** `score` beim Anlegen oder Ändern speichert Werte, die vor den berechneten gelten (`getStoredOrCalculatedScore`); `warnings` und `confidence` sind immer berechnet (anders als Stockkarte, die nach einem `PATCH` nur mit `score` die Konfidenz 0 speichert). Ein `PATCH` mit `observations` ohne `score` setzt die gespeicherten Werte zurück, die Bewertung ist dann wieder ganz berechnet; maßgeblich ist der Stand vor dem `PATCH`.
- **Durchsicht:** Jede Durchsicht an einem Stand, der nicht `subjective` ist, hat `score`, bei jedem Status und auch ohne Beobachtungen (dann alle Werte `null`, `warnings:[]`, `confidence:0`). An einem `subjective` Stand fehlt `score`, gespeicherte Werte bleiben auch bei neuen Beobachtungen stehen und erscheinen wieder, wenn der Stand umgestellt wird.
- **Volk:** `hiveScore` ist die Bewertung der letzten `COMPLETED`-Durchsicht (nach `date`, dann `id`), `lastInspectionOverallScore` ihr Gesamtwert und `lastInspectionWarnings` ihre Warnungen. Ohne solche Durchsicht und an `subjective` Ständen ist `hiveScore` `{overallScore:null, populationScore:null, storesScore:null, queenScore:null, warnings:[], confidence:0}` und `lastInspectionWarnings` `[]`; `lastInspectionOverallScore` zeigt an `subjective` Ständen den von Hand gesetzten Wert. Die Liste der Völker lädt dafür die Beobachtungen aller letzten Durchsichten mit einer Abfrage.
- `/vos/export` enthält nur die von Hand gesetzten Werte; die berechneten lassen sich aus den Beobachtungen ableiten.

## Aktionen

Eine Aktion (`Action` in Stockkarte) hält fest, was an einem Volk getan wurde: `{id, hiveId, inspectionId, harvestId:null, date, type, notes?, details, createdByUserName}`. `details.type` ist immer gleich `type`, `notes` fehlt, wenn leer. Eine Aktion gehört zu einer Durchsicht (`inspectionId`, dann mit deren Volk und Datum) oder steht für sich (`inspectionId:null`).

- **Arten:** `FEEDING`, `TREATMENT`, `FRAME`, `BOX_CONFIGURATION`, `MAINTENANCE`, `NOTE`, `STATUS_CHANGE`, `SPLIT` und `OTHER`. `HARVEST` ergibt `400` („HARVEST actions are not supported yet“); die Tabelle kennt die Art schon. `SPLIT` entsteht nur über einen [Ableger](#ableger): über `/api/actions`, an Durchsichten und in `inspect` kommt `400` („SPLIT actions are created by splitting a hive“; Stockkarte legt dort eine Aktion ohne Details an). Weichen `type` und `details.type` ab, fehlt `details` oder enthält es unbekannte Felder oder Werte, kommt `400`.
- **Fütterung** (`feedingActionDetailsSchema`): Pflicht sind `feedType` (1–100 Zeichen), `amount` (größer 0 bis 1 000 000) und `unit` (bis 20 Zeichen); dazu `concentration` (bis 20), `feedTypeId`, `enteredAmount` (wie `amount`), `enteredUnit` (`g`, `kg`, `ml`, `l`), `density` (größer 0 bis 2), `sugarContent` (0–100), `waterAddedMl` (0 bis 1 000 000). Die 10 eingebauten Futtersorten von Stockkarte (`SYRUP_1_1` … `PROTEIN_CANDY`) stehen fest im Code (`store/feeding.go`); `feedTypeId` ist eine davon oder die UUID einer eigenen [Futtersorte](#futtersorten) der Halterin oder des Halters, alles andere `400`. Wie `builtinFeedTypeId` erkennt das Modul eine eingebaute Sorte auch an `feedType` (`SYRUP_2_1`, „Syrup 2:1“ oder `SYRUP` mit `concentration` `3:2`), danach eine eigene Sorte am Namen, und setzt dann `feedTypeId`. `amountG` und `sugarG` rechnet das Modul immer selbst, in derselben Transaktion wie das Schreiben (`deriveFeeding`, `density` und `sugarContent` des Clients gehen vor): Werte des Clients werden überschrieben, auch wo sich nichts rechnen lässt (Volumen ohne Dichte, freie Sorte), dann fehlen sie. In der Antwort stehen Mengen in `L` oder `ml` wie in Stockkarte mit metrischen Einheiten: unter 1 L in ganzen `ml`, sonst in `L` mit zwei Nachkommastellen. Imperiale Einheiten gibt es noch nicht.
- **Rähmchen** (`FRAME`): `quantity` ist eine ganze Zahl von −1000 bis 1000. Nur Aktionen an Durchsichten ändern die Zargen: Die Summe geht auf die Brutzargen des Volks, von der obersten abwärts, innerhalb `maxFrameCount` und nie unter 0 (`applyFrameDeltaToBroodBoxes`). Was nicht passt, kommt auf die oberste Brutzarge, höchstens bis 1000; was unter 0 ginge, verfällt. Ein `PATCH` der Durchsicht mit `actions` wendet nur die Differenz (neu − alt) an, auf das Volk, das die Durchsicht danach hat. Ändert oder löscht `PUT`/`DELETE /api/actions/{id}` eine Aktion an einer Durchsicht, zieht dieselbe Transaktion die Zargen genauso nach (neu − alt, beim Löschen −alt); so bleibt die Summe der gespeicherten `FRAME`-Aktionen einer Durchsicht das, was die Zargen bekommen haben, und `revertFrames` nimmt genau das zurück (Stockkarte lässt die Zargen dabei stehen). Einzelne Aktionen ohne Durchsicht ändern keine Zargen, auch nicht beim Ändern oder Löschen.
- **`BOX_CONFIGURATION`:** sechs ganze Zahlen 0–20 000 und optional `boxes:[{type,frameCount}]` (höchstens 20); das Modul legt sie selbst bei `PUT …/boxes` an (siehe [Zargen](#zargen)).
- **`MAINTENANCE`:** `component` (`BOX`, `BOTTOM_BOARD`, `COVER`) und `status` (`CLEANED`, `REPLACED`).
- **`NOTE`:** `content` (1–10 000 Zeichen) steht in `notes` und kommt als `details.content` zurück (`actionNotes`).
- **`TREATMENT`:** siehe [Behandlungen](#behandlungen).
- **`STATUS_CHANGE`:** siehe [Statuswechsel](#statuswechsel).
- **An der Durchsicht:** `POST` und `PATCH /api/inspections` nehmen `actions:[{type,notes?,details}]` an, höchstens 50, ohne `hiveId` und `date`. Beim `PATCH` ersetzt `actions` alle Aktionen der Durchsicht: Eine bisherige Aktion mit gleicher Art, Notiz und gleichen Details bleibt mit `id` und Verfasser stehen, die übrigen fallen weg, neue bekommen den Aufrufer als Verfasser. Ein Statuswechsel ohne `fromStatus` gilt dabei als gleich mit jedem `fromStatus`. Eine Behandlung gilt als gleich, wenn ihre Menge der gespeicherten entspricht oder der, die die Antwort für sie zeigt (`ShownTreatmentQuantity`); dann bleibt die gespeicherte, genaue Menge. Eine Fütterung vergleicht die eingegebene Menge (`enteredAmount`/`enteredUnit`, ohne sie aus `amount`/`unit`); `density` und `sugarContent` zählen nur, wenn der Client sie sendet. Dieselbe Liste noch einmal zu senden, auch so, wie die Antwort sie zeigt, ändert also nichts.
- **Einzeln:** `POST /api/actions` legt eine Aktion ohne Durchsicht an (ohne `date` gilt jetzt). `PUT /api/actions/{id}` ändert `date`, `type`, `notes` und `details`; `details` ersetzt die alten, eine neue Art braucht ihre `details`, `hiveId` ergibt `400`. Das geht auch für Aktionen an Durchsichten; deren Rähmchen ziehen die Zargen nach (siehe oben). Eine unbekannte oder fremde Aktion ergibt `404` (Stockkarte: `403`).
- **Liste:** Filter `hiveId`, `type`, `startDate`, `endDate` und der Stand wie bei Durchsichten (`x-apiary-id` oder `apiaryId`, fremd `404`); nach `date` absteigend, dann `id`. Die Liste braucht unabhängig von der Zahl der Aktionen gleich viele Abfragen.
- **Verfasser:** wie bei [Durchsichten](#verfasser) in `actions.created_by_sub`, `createdByUserName` beim Lesen; das Protokoll der Zargen hat keinen Verfasser.

## Futtersorten

Wer mit einem bestimmten Fertigfutter arbeitet, legt es als eigene Sorte an (`UserFeedType` in Stockkarte, `userFeedTypeSchema`): `{id, label, form, density, sugarContent, archived}`, ohne `userId`. Sorten gehören der Person, nicht dem Verein: persönliche Bezugsdaten wie in Stockkarte.

- **Verwalten** (`/api/users/feed-types`): `GET` liefert die eigenen Sorten nach `label`, auch archivierte. `POST` braucht `label` (1–80 Zeichen, getrimmt, je Person einmalig, sonst `409`), `form` (`SYRUP`, `INVERT_SYRUP`, `FONDANT`, `CANDY`, `DRY_SUGAR`, `HONEY`, `PROTEIN`, `OTHER`), `sugarContent` (0–100, Prozent nach Gewicht) und `density` (`null` für feste Sorten, sonst größer 0 bis 2 g/ml); `archived` geht nur per `PUT`. `PUT /{id}` ändert die gesendeten Felder, `DELETE /{id}` antwortet `204` und setzt `feedTypeId` betroffener Fütterungen auf `null`; die Kopie bleibt. Fremde oder unbekannte Sorten ergeben `404`. Fehlertexte nennen Felder, nie Werte.
- **Am fremden Stand:** Mit `apiaryId` (oder `x-apiary-id`) eines fremden Stands liefert `GET` **statt** der eigenen die Sorten der Halterin oder des Halters, denn nur die sind dort nutzbar; das gilt ab Rolle `EDITOR`, ein `VIEWER` bekommt `[]`. Ein Stand, den der Aufrufer nicht erreicht, ergibt `404`; `all` oder kein Stand die eigenen.
- **Fütterung mit eigener Sorte** (`resolveFeeding`, einzeln, an Durchsichten, beim `PATCH`, bei `PUT /api/actions/{id}` und in `inspect`): Eine `feedTypeId` als UUID muss eine Sorte der Halterin oder des Halters des Volks sein, auch archiviert (wie Stockkarte per `id`), sonst `400` („Unknown feed type“): Ein Helfer bringt keine eigenen Sorten in eine fremde Stockkarte (Muster der [Mittel](#behandlungen)). Ohne `feedTypeId` und ohne eingebauten Treffer wird `feedType` mit den nicht archivierten Sorten der Halterin oder des Halters verglichen (getrimmt, Groß/Klein egal, `sameFeedLabel`) und `feedTypeId` gesetzt.
- **Kopie beim Schreiben** (neu gegenüber Stockkarte, wie bei Mitteln): `feedType` wird das `label` der Sorte, `density` und `sugarContent` kommen aus der Sorte, sofern der Client sie nicht selbst sendet; danach rechnet das Modul `amountG` und `sugarG`. Ändern, Archivieren oder Löschen der Sorte und `/vos/erase` ändern Fütterungen nicht. Beim `PATCH`-Vergleich an Durchsichten und bei `PUT` ohne geänderte Details zählen die abgeleiteten Werte nicht, bei gleicher eigener `feedTypeId` auch das kopierte `feedType` nicht; `density` und `sugarContent` zählen nur, wenn der Client sie selbst sendet (auch bei eingebauten Sorten und freien Namen): Dieselbe Liste noch einmal zu senden ändert also nichts, auch nach einer Änderung der Sorte.
- **Beispiel:** Sorte „Mein Sirup“ (`INVERT_SYRUP`, Dichte 1,3, Zucker 70 %) mit 2 `l` ergibt `amountG` 2600 und `sugarG` 1820; eine feste Sorte (`density:null`) mit `ml` ergibt kein `amountG`.
- **Lager:** `feedTypeId` an Lagerposten ergibt weiterhin `400`; die Kategorie `FEED` kommt mit Etappe 3.

## Behandlungen

Eine Aktion `TREATMENT` (`treatmentActionDetailsSchema`) hält eine Behandlung fest, einzeln, an Durchsichten und in `inspect`: `details` ist `{type, product, productId?, lotNumber?, quantity, unit, duration?, miteCountMethod?, miteCountBefore?, miteCountAfter?, miteSampleSize?}`.

- **Felder:** `product` 1–200 Zeichen, `productId` (UUID oder `null`), `quantity` größer 0 bis 1 000 000 oder `null`, `unit` (`ml`, `l`, `L`, `g`, `pcs`), `lotNumber` (getrimmt, bis 100, leer wird `null`), `duration` bis 100, `miteCountMethod` (`NATURAL_DROP`, `SUGAR_ROLL`, `ALCOHOL_WASH`, `CO2`, `OTHER`), `miteCountBefore`/`miteCountAfter` 0–1 000 000, `miteSampleSize` ganze Zahl 1–100 000. Fehlertexte nennen Felder, nie Werte.
- **Mittel:** `productId` muss ein eingebautes Mittel sein oder eines der Halterin oder des Halters des Stands, sonst `400` („Unknown treatment product“): Ein Helfer bringt keine eigenen Mittel in eine fremde Stockkarte (Stockkarte erlaubt auch die des Helfers). `GET /api/treatment-products?apiaryId=` zeigt die Mittel der Halterin oder des Halters nur Helfern ab Rolle `EDITOR` (`keeperFor` in `store/access.go`, wie bei [Futtersorten](#futtersorten)); ein `VIEWER` kann nicht behandeln und sieht nur eingebaute und eigene.
- **Kopie beim Schreiben** (neu gegenüber Stockkarte): Mit `productId` werden der Name des Mittels als `product` und seine Wartezeit in die Behandlung kopiert. Spätere Änderungen oder das Löschen des Mittels ändern das Bestandsbuch nicht. Ein `PUT` ohne geänderte Details (etwa nur `notes`) und der `PATCH`-Vergleich an Durchsichten behalten die Kopie; geänderte Details kopieren das Mittel neu.
- **Ausgabe** wie Stockkarte metrisch: `ml`/`L` nach der Regel der Fütterung, `g` auf 0,1 gerundet, `pcs` und `l` unverändert (`store.ShownTreatmentQuantity`). Anders als Stockkarte bleibt eine Menge über 0, die gerundet 0 ergäbe (0,4 ml, 0,04 g), wie gespeichert: Eine Dosis erscheint nie als nichts, und zurückgeschickt bleibt sie gültig. Leere optionale Felder fehlen, `quantity` ist ohne Menge `null` (wie Stockkarte). Die kopierte Wartezeit steht nur im Export (`details.withdrawalPeriodDays`).
- **Verbrauch** (`syncActionConsumption`): Jedes Schreiben einer Behandlung mit `productId` ersetzt in derselben Transaktion ihre `CONSUMPTION`-Bewegung, auch wenn sich das Datum der Durchsicht ändert. Gebucht wird auf den nicht archivierten Lagerposten der Halterin oder des Halters mit diesem Mittel, wer auch immer behandelt, umgerechnet wie `toStockQuantity` (Masse und Volumen über die Dichte des Mittels) und mit der Charge. Ohne passenden Posten oder Einheit wird nichts gebucht. Mit der Aktion verschwindet die Bewegung.
- **Mittel** (`/api/treatment-products`, `treatmentProductSchema`): `{id, userId, name, physicalForm, applicationMethod, defaultUnit, density, withdrawalPeriodDays, isBuiltIn, ingredients:[], createdAt, updatedAt}`, sortiert nach `isBuiltIn` absteigend, dann `name`. Die 12 eingebauten Mittel der Migration `add_treatment_products` von Stockkarte (`VarroMed` … `Fumigation`) stehen mit festen UUIDs, Werten und Wartezeiten im Code (`userId:null`). `userId` ist bei eigenen Mitteln das `sub` des Lesers, bei denen der Halterin oder des Halters `null` (ihre Kennung geht Helfer nichts an). Anlegen: `name` 2–120 Zeichen (je Person einmalig, sonst `409`), `physicalForm` (`LIQUID`, `POWDER`, `GEL`, `STRIP`, `GASEOUS`), `applicationMethod` (`TRICKLE`, `SPRAY`, `SUBLIMATE`, `EVAPORATE`, `INSERT`, `OTHER` oder `null`), `defaultUnit` bis 16, `density` größer 0 bis 10, `withdrawalPeriodDays` 0–365 oder `null`. `PUT` ändert die gesendeten Felder. Eingebaute Mittel ergeben `403`, fremde oder unbekannte `404`. `DELETE` setzt `productId` in Behandlungen und Lagerposten auf `null`; `product` und die Wartezeit der Behandlung bleiben.
- **Wirkstoffe** gibt es noch nicht: `ingredients` ist immer `[]`, eine nicht leere Liste ergibt `400` („ingredients are not supported yet“).
- **Katalog:** `GET /api/veterinary-medicines` liefert `VETERINARY_MEDICINES_DE` von Stockkarte (20 Mittel) mit `source` (Universität Leipzig / VETIDATA, Stand 2023-10-05), fest im Code, ohne Zusammensetzung. Wartezeiten stehen dort nicht; sie kommen aus der Packungsbeilage.

## Lager

Das Lager (`inventory.schema.ts`) führt vorerst nur Tierarzneimittel. Ein Lagerposten gehört der Person (`owner_sub`), nicht einem Stand: Andere sehen ihn nie (`404`).

- **Lagerposten** (`stockItemResponseSchema`): `{id, name, category, unit, feedTypeId:null, treatmentProductId, catalogId, withdrawalPeriodDays, minQuantity, notes, archived, honeyType:null, jarTypeId:null, salePriceGross:null, vatRate:null, quantity, lastMovementAt, createdAt}`. `quantity` ist die Summe der Bewegungen, `lastMovementAt` das Datum der letzten, `withdrawalPeriodDays` die des Mittels. `name` 1–100 Zeichen (getrimmt), `unit` `g`, `ml` oder `pcs`, `minQuantity` ab 0, `notes` bis 1000. `category` nur `TREATMENT`; andere Kategorien ergeben `400` („<category> items are not supported yet“), ebenso `feedTypeId`, `salePriceGross` und `vatRate`. Name und Mittel sind je Person einmalig (`409`).
- **Aus dem Katalog** (`resolveCatalogProduct`): Mit `catalogId` legt das Modul ein eigenes Mittel mit dem Katalognamen an oder nimmt das vorhandene; die Einheit des Katalogs steht fest, und `withdrawalPeriodDays` geht an dieses Mittel. Ein unbekannter Eintrag ergibt `400`, `withdrawalPeriodDays` ohne `catalogId` ebenso. Sonst muss `treatmentProductId` eingebaut oder eigen sein.
- **Ändern** wie `updateStockItemSchema` (ohne `unit` und `catalogId`, mit `archived`): Das Mittel eines Katalog-Postens bleibt (`400`); `archived:true` löst das Mittel, damit der Posten nichts mehr verbraucht. `DELETE` geht nur ohne Bewegungen, sonst `409` („archive it instead“).
- **Bewegungen** (`createStockMovementSchema`): `PURCHASE` braucht `quantity > 0`, `supplier` und `lotNumber` (sonst `400` „A treatment purchase needs a supplier and a lot number“), `ADJUSTMENT` eine Menge ungleich 0. Dazu `date`, `expiryDate`, `totalPrice` (ab 0), `note` (bis 1000); Lieferant (bis 200) und Charge (bis 100) werden getrimmt. Mengen bis ±10⁹. Auf archivierte Posten wird nicht gebucht (`400`). Bewegungen haben keine Verfasser-Kennung und lassen sich nicht löschen; `CONSUMPTION` kommt nur aus [Behandlungen](#behandlungen).
- **Chargen:** `…/lots` listet Chargen mit einem Rest über 10⁻⁶, die zuerst ablaufende zuerst (ohne Ablaufdatum zuletzt).

## Bestandsbuch

`GET /api/inventory/medicine-records?from&to` (Recht `imkerei.nachweise.drucken`) liefert die Daten des Bestandsbuchs (`medicineRecordsResponseSchema`) für den Zeitraum, beide Enden eingeschlossen, aufsteigend nach Datum. `from > to` ergibt `400`.

- **Inhalt:** Erwerb und Korrekturen der eigenen `TREATMENT`-Posten (`{id, date, type, itemName, quantity, unit, supplier, lotNumber, expiryDate, note}`) und die Behandlungen an Völkern eigener Stände (`{actionId, date, product, quantity, unit, lotNumber, apiaryName, hiveId, hiveName, withdrawalPeriodDays, withdrawalUntil, duration, administeredBy}`), mit oder ohne Lager. `duration` ist die Behandlungsdauer (Art. 108 Abs. 2 lit. i, Freitext der Behandlung), bei gesperrten Einträgen die gesperrte Kopie. Helfer sehen hier nichts von fremden Ständen. Dazu kommen die eigenen [gesperrten](#sperre) Einträge mit `held:true`.
- **Wartezeit:** `withdrawalUntil` ist das Datum plus die kopierte Wartezeit in Tagen, ohne Wartezeit `null`.
- **`administeredBy`:** der Anzeigename aus der Sitzung oder dem Verzeichnis, sonst `null`; nie die Kennung.
- **Mengen** sind die gespeicherten, ungerundet.
- Die Tierärztin oder der Tierarzt verschreibungspflichtiger Mittel (Art. 108 Abs. 2 lit. g) wird noch nicht erfasst; Druck und CSV haben dafür eine leere Spalte.

### Druckansicht

`GET /api/inventory/medicine-records/{year}/print` (Recht „drucken“) rendert das eigene Bestandsbuch eines Kalenderjahres serverseitig als HTML (`internal/ui/medicinerecord.go`, `html/template`); gedruckt wird über den Browser, ohne PDF-Bibliothek. Inhalt sind dieselben Daten wie oben vom 1. Januar 00:00 bis 31. Dezember 23:59:59.999 UTC, also nur Stände der Person, nie fremde. `{year}` sind genau vier Ziffern von 2000 bis zum laufenden Jahr (UTC), sonst `400` („year must be four digits from 2000 to …“). Die Sprache folgt `Accept-Language` (de, en).

- **Hinweis (nur am Bildschirm):** oben ein Kasten, wie man über das Browsermenü druckt oder als PDF sichert und dass Fehlendes von Hand ausgefüllt wird; fehlen Betriebsdaten, außerdem, dass sie künftig unter „Betriebsdaten“ hinterlegt werden (Übergang: bis zur Oberfläche in Etappe 2 gibt es dafür nur die API unten). Im Druck ist der Kasten ausgeblendet. Einen Druckknopf gibt es nicht, weil die Seite kein Skript hat.
- **Kopf:** „Bestandsbuch über Tierarzneimittel <Jahr>“ und die [Betriebsdaten](#betriebsdaten) Name, Anschrift (mehrzeilig) und Registriernummer. Was fehlt, steht als Linie zum Ausfüllen da (für Screenreader mit dem Text „zum Ausfüllen von Hand“).
- **Erwerb:** Erwerb und Korrekturen mit Datum, Art, Mittel, Menge und Einheit, Lieferant, Charge, Ablaufdatum.
- **Anwendung:** Datum, Mittel, Menge und Einheit, Charge, Stand und Volk, Dauer, Wartezeit in Tagen, Wartezeit bis, angewendet von, Tierärztin/Tierarzt (immer eine Linie). Fehlen Menge, Dauer oder Wartezeit, steht dort eine Linie, nie „0“; eine Wartezeit von 0 Tagen erscheint als `0`.
- **Gesperrte Einträge** tragen „*“ mit der Fußnote „Quelle gelöscht, aufbewahrt nach Art. 108 Abs. 4“. Ein leerer Abschnitt zeigt „Keine Einträge“. Notizen erscheinen nicht.
- **Fuß:** „Erstellt am <Datum>“ und der Hinweis, die Erwerbsbelege getrennt aufzubewahren.
- **Formate:** de `TT.MM.JJJJ` mit Dezimalkomma, en `YYYY-MM-DD`; Mengen auf höchstens drei Nachkommastellen ohne Nullen am Ende. Daten in UTC.
- **Gestaltung:** am Bildschirm `color-scheme: light dark` mit Systemfarben, im Druck immer hell mit schwarzer Schrift und ohne Hintergründe, A4 quer mit 12 mm Rand, Tabellenköpfe auf jeder Seite, Zeilen ohne Umbruch. Am Bildschirm liegen die Tabellen in Rollbereichen (`role="region"`, per Tastatur erreichbar), damit sie auf dem Handy seitlich rollen statt die Seite zu sprengen; im Druck rollt nichts. Tabellen haben eine (unsichtbare) `<caption>` und `scope="col"` an den Kopfzellen. Keine Bilder, keine Schriften von außen, kein Skript.
- **Header:** `Cache-Control: no-store`, `nosniff` und die CSP `default-src 'none'; style-src 'sha256-…'`: Der einzige erlaubte Inhalt ist das eingebettete `<style>`, dessen Hash beim Start berechnet wird (kein `unsafe-inline`).

### CSV

`GET /api/inventory/medicine-records/{year}/csv` (Recht „drucken“, `{year}` wie oben) liefert die Einträge des Jahres als eine Datei `bestandsbuch-<Jahr>.csv` (`Content-Disposition: attachment`): erst Erwerb und Korrekturen, dann Anwendungen, unterschieden durch die erste Spalte „Art“ (Erwerb, Korrektur, Anwendung). Danach folgen Datum, Mittel, Menge, Einheit, Lieferant, Charge, Ablaufdatum, Stand, Volk, Dauer, Wartezeit (Tage), Wartezeit bis, angewendet von, Tierärztin/Tierarzt (leer) und `aufbewahrt` (ja/nein). Die Betriebsdaten und Notizen stehen nicht darin.

- **Format nach Sprache:** de mit `;`, Dezimalkomma und deutscher Kopfzeile; en mit `,`, Punkt und englischer Kopfzeile. Immer UTF-8 mit BOM, CRLF, Quoting nach RFC 4180, Datum `YYYY-MM-DD` (UTC), Mengen ungerundet.
- **CSV-Injection:** Textzellen, die mit `=`, `+`, `-`, `@`, Tab oder CR beginnen, auch nach führenden Leerzeichen, bekommen ein `'` vorangestellt (ein Lieferant `=HYPERLINK(…)` wird `'=HYPERLINK(…)`). Zahlen bleiben, wie sie sind (`-5`).
- **Header:** `text/csv; charset=utf-8`, `no-store`, `nosniff`, CSP `default-src 'none'`.

### Betriebsdaten

Name, Anschrift und Registriernummer der Halterin oder des Halters für den Kopf des Bestandsbuchs (Tabelle `keeper_profiles`, je Person eine Zeile). Recht „drucken“, immer nur die eigenen Daten (`owner_sub` der Sitzung); Helfer sehen sie nie, einen Kern-Endpunkt oder Stammdaten aus dem Kern gibt es dafür nicht.

- **`GET /api/users/keeper-profile`** liefert `{"name","address","registrationNumber","updatedAt"}`; ohne Eintrag sind alle Felder `null` (Status `200`).
- **`PUT /api/users/keeper-profile`** ersetzt den ganzen Eintrag (ein fehlendes Feld ist `null`): `name` bis 200 Zeichen, `address` mehrzeilig bis 500, `registrationNumber` bis 50. Zeilenumbrüche `\r\n` und `\r` in `address` (aus Formularen) werden zu `\n`. Werte werden getrimmt, leer wird `null`. Steuerzeichen (in `address` außer `\n`) und unbekannte Felder ergeben `400`; die Fehlertexte nennen Felder, nie Werte. Sind alle Felder `null`, wird die Zeile gelöscht. Es gelten die Regeln schreibender Aufrufe (`Origin`, `Content-Type: application/json`).
- **Nicht gesperrt:** Die Betriebsdaten werden mit dem Bestandsbuch nicht [gesperrt](#sperre), weil Art. 108 Abs. 2 sie nicht als Eintrag verlangt (Datensparsamkeit). Nach `/vos/erase` lassen sich die gesperrten Einträge weiter drucken, mit Linien im Kopf.
- **Offen:** Ob § 8 TAMG und die deutsche Nachweis-Verordnung für Bienen weitere Angaben verlangen (etwa die Registriernummer nach ViehVerkV, die Charge oder eine Unterschrift), ist nicht geprüft; die Registriernummer ist deshalb freiwillig. Ebenso offen ist, ob der Lieferant als Freitext für Name und Anschrift (lit. d) reicht. Vor einer Bewerbung als „vollständig“ prüft das ein Mensch.

### Sperre

Art. 108 Abs. 4 VO (EU) 2019/6 verlangt, die Aufzeichnungen und die zugehörigen Erwerbsbelege mindestens fünf Jahre vorzuhalten. Nach Vorgabe des Maintainers (2026-10-27) beginnt die Frist am Ende des Kalenderjahres, in dem der letzte Eintrag vorgenommen wurde; danach wird gelöscht. Das Bestandsbuch einer Person (`owner_sub`) endet also am **1. Januar Y+6, 00:00 UTC**, wobei Y das Kalenderjahr (UTC) ihres jüngsten Eintrags ist: Behandlungen an Völkern ihrer Stände, Erwerb und Korrekturen ihrer Tierarzneimittel, lebende und gesperrte Einträge zusammen (`holdEnd`). Statt Einträge zu löschen, sperrt das Modul sie in `medicine_record_holds`, in derselben Transaktion vor dem Löschen, und zwar alle, solange das Buch noch nicht abgelaufen ist (ist es abgelaufen, wird nichts gesperrt):

- bei `/vos/erase` Erwerb, Korrekturen und Behandlungen der Person,
- bei `DELETE /api/apiaries/{id}`, `DELETE /api/hives/{id}/permanent` und beim Rückgängig eines Ablegers mit `force` die Behandlungen dort.

Gespeichert wird nur, was Art. 108 Abs. 2 verlangt: Halterin oder Halter (`owner_sub`), Art, Quelle (`UNIQUE(kind, source_id)`, ein zweites Sperren legt nichts doppelt an), Datum, Art der Bewegung, Mittel, Menge, Einheit, Charge, Lieferant, Ablaufdatum, Volk (Kennung und Name) und Name des Stands, Wartezeit, Dauer; keine Notizen, kein Verfasser, keine Koordinaten. Löscht man einzelne Aktionen oder Durchsichten oder ersetzt man ihre Aktionen per `PATCH`, gilt das als Korrektur der Halterin oder des Halters und sperrt nichts.

Führt die Person ihr Buch nach einer Sperre weiter (etwa nach dem Löschen eines Volks), verlängert der neue Eintrag die Frist aller ihrer gesperrten Einträge auf das Ende seines Jahres plus fünf Jahre. Die Frist wird deshalb nicht beim Sperren festgeschrieben, sondern beim Löschen ermittelt: Das Aufräumen (beim Start und stündlich, eigener Ticker in `cmd/imkerei`, unabhängig vom Verzeichnis) rechnet je Person das Fristende aus allen Einträgen neu, zieht `held_until` nach und löscht die gesperrten Einträge der Personen, deren Buch abgelaufen ist. `held_until` ist damit höchstens eine Stunde alt und nie zu früh wirksam. Gesperrte Einträge sieht über `/api` nur die Person selbst (im Bestandsbuch mit `held:true`); `/vos/export` gibt sie heraus (`heldMedicineRecords`, mit `heldUntil`), auch nach `/vos/erase`. Rechtsgrundlage: Art. 6 Abs. 1 lit. c DSGVO i. V. m. Art. 108 Abs. 4 VO (EU) 2019/6; die Löschung ist nach Art. 17 Abs. 3 lit. b ausgesetzt, die Verarbeitung eingeschränkt (Art. 18). Frist nach Vorgabe des Maintainers: Ende des Kalenderjahres des letzten Eintrags plus fünf Jahre, danach Löschung.

## Statuswechsel

Eine Aktion `STATUS_CHANGE` (`statusChangeActionDetailsSchema`) hält fest, dass ein Volk etwa eingegangen oder verkauft ist: `details` ist `{type, fromStatus?, toStatus}`, beide Werte einer der sechs Status eines Volks. Fehlt `fromStatus`, speichert das Modul den Status, den das Volk gerade hat (`createActionDetails`); beim `PUT` ohne `fromStatus` bleibt der bisherige (Stockkarte nimmt auch dort den aktuellen, der dann oft schon `toStatus` ist). Ein Statuswechsel geht einzeln (`/api/actions`), an Durchsichten und in `inspect` einer Sammel-Durchsicht.

- **Status des Volks** (`recomputeHiveStatusFromChanges`): `status` ist `toStatus` des neuesten Statuswechsels (nach `date`, dann `id`). Das rechnet dieselbe Transaktion nach jedem Anlegen, Ändern, Löschen und Ersetzen, an dem ein Statuswechsel beteiligt ist, auch bei `DELETE`/`PATCH /api/inspections` und bei `PUT /api/actions/{id}`, das die Art in einen oder aus einem Statuswechsel ändert. Ein zurückdatierter Wechsel ändert also nichts. `updatedAt` ändert sich nur, wenn sich der Status ändert.
- **Umzug:** Zieht eine Durchsicht zu einem anderen Volk, werden beide Völker neu berechnet (ihre Aktionen ziehen mit, anders als in Stockkarte).
- **Keiner mehr:** Bleibt kein Statuswechsel übrig, bleibt der Status, wie er ist (wie Stockkarte). `PATCH /api/hives` mit `status` schreibt keine Aktion.

## Ableger

Ein Ableger (`split.service.ts` in Stockkarte) bucht Bruträhmchen eines Volks in ein neues Volk um: `POST /api/hives/{id}/split` mit `{date, newHiveName, apiaryId?, framesMoved:[{boxId,count}], queenDisposition, queenId?, followUpDays?, notes?}`.

- **Prüfung:** `date` ISO 8601, `newHiveName` wie der Name eines Volks, `notes` bis 10 000 Zeichen. `framesMoved` hat 1–20 Einträge, keine `boxId` zweimal (Stockkarte prüft das nicht, dann ginge eine Zarge unter 0), `count` ist eine ganze Zahl 1–1000, die Summe höchstens 1000. Jede Zarge muss eine Brutzarge des Muttervolks mit genug Rähmchen sein, sonst `400` mit dem Text von Stockkarte ohne IDs und Zahlen („Box does not belong to the source hive“, „Frames can only be moved from brood boxes“, „Cannot move more frames from a box than it has“).
- **`queenDisposition`:** `STAYED_WITH_SOURCE`, `MOVED_TO_NEW` oder `NEW_IS_QUEENLESS`; nur gespeichert, Königinnen kommen mit Etappe 3. `queenId` ergibt `400` („queens are not supported yet“).
- **`followUpDays`:** ganze Zahl 0–365 oder `null`, geprüft und verworfen; die Erinnerung kommt mit dem Kalender oder den Benachrichtigungen des Kerns.
- **Ablauf** in einer Transaktion: neues Volk mit Status `ACTIVE`, `installationDate = date`, `parentHiveId` = Muttervolk und den `settings` der Mutter; eine Brutzarge an Position 0 mit der Summe der Rähmchen, `maxFrameCount`, `variant` und `frameSizeId` der untersten Brutzarge der Mutter, ohne Absperrgitter; die Zargen der Mutter verlieren die Rähmchen (ohne `BOX_CONFIGURATION`, wie Stockkarte); zwei `SPLIT`-Aktionen mit gemeinsamer `splitId`, Rolle `SOURCE` an der Mutter und `NEW` an der Tochter, `counterpartHiveId`, `framesMoved`, `queenDisposition`, `notes`, dem Aufrufer als Verfasser und `inspectionId:null`. Scheitert ein Schritt, ändert sich nichts.
- **Ziel-Stand:** ohne `apiaryId` der Stand der Mutter. Ein anderer Stand folgt der Regel des Umzugs: `EDITOR` oder `OWNER` dort und dieselbe Halterin oder derselbe Halter, sonst `403` („A split can only go to an apiary of the same owner“). Ein Stand, den der Aufrufer nicht erreicht, ergibt `404`.
- **`SPLIT`-Aktion** (`splitActionDetailsSchema`): `details` ist `{type, splitId, role, counterpartHiveId?, framesMoved, queenDisposition}`. `counterpartHiveId` fehlt, wenn das andere Volk gelöscht ist oder der Leser es nicht erreicht. `PUT /api/actions/{id}` ändert nur `date` und `notes` (`updateSplitActionPair`); `details` wird ignoriert wie in Stockkarte, ein anderes `type` ergibt `400`. Ein neues `date` geht auch auf die Gegen-Aktion und auf `installationDate` der Tochter. `DELETE` löscht beide Hälften; Völker, Zargen und die Herkunft bleiben. Ändern und Löschen brauchen eine schreibende Rolle an den Ständen beider Völker, sonst `403` („A split needs write access to the apiaries of both hives“).
- **Rückgängig:** `DELETE /api/hives/{id}/splits/{splitId}` mit der Mutter als `{id}`. Die Rähmchen gehen zurück auf die unterste Brutzarge der Mutter (höchstens 1000), danach werden beide Aktionen und die Tochter gelöscht, mit allem wie bei `…/permanent`. Unbekannte `splitId` (oder eine Mutter, die der Aufrufer nicht erreicht) `404` „Split not found“, eine andere `{id}` `400` „Split does not belong to this hive“. Hat die Tochter eigene Einträge (Durchsichten, andere Aktionen, Schnellkontrollen, eigene Ableger), kommt ohne `force=true` `409` „The new hive already has records; pass force=true to undo anyway.“ Ohne Einträge reicht `EDITOR` an beiden Ständen; mit `force` und Einträgen braucht es `OWNER`, weil das endgültiges Löschen ist (strenger als Stockkarte).

## Sammel-Durchsicht

Eine Sammel-Durchsicht (`BatchInspection` in Stockkarte) ist eine Warteschlange von Völkern eines Stands, die nacheinander durchgesehen werden: `{id, name, apiaryId, status, startedAt, completedAt, createdAt, updatedAt, hives:[…], progress}`. Ein Eintrag in `hives` ist `{id, hiveId, order, status, inspectionId, completedAt, skippedCount, hive:{id, name, status, apiaryId}}`, sortiert nach `order`, dann `id`. Eine Sammel-Durchsicht hat keinen Verfasser (wie Stockkarte).

- **Status:** `DRAFT` → `start` → `IN_PROGRESS` → `COMPLETED`, sobald kein Eintrag mehr `PENDING` ist (`checkAndCompleteIfDone`, auch bei `DRAFT`, wenn alle Völker abgebrochen sind). `CANCELLED` setzt kein Endpunkt. Einträge sind `PENDING`, `COMPLETED` oder `CANCELLED`.
- **Anlegen:** `name` 1–200 Zeichen, `apiaryId`, `hiveIds` mit 1–200 Völkern ohne Doppelte, alle aus dem Stand (sonst `400` „One or more hives do not belong to this apiary“); `order` folgt der Liste.
- **Ändern:** `PATCH` (Name) und `reorder` nur bei `DRAFT`, sonst `400` mit dem Text von Stockkarte. `order` ist eine ganze Zahl 0–1 000 000. Ein Volk, das nicht in der Sammel-Durchsicht ist, ergibt `400` (Stockkarte übergeht es).
- **Ablauf:** `current` (bei `DRAFT` und `IN_PROGRESS`) ist der erste offene Eintrag; `position` zählt ab 1 über alle Einträge, auch erledigte. Ohne offenen Eintrag `404` „No pending hives in this batch“. `skip` (nur `IN_PROGRESS`) stellt das Volk ans Ende (`max(order)+1`) und zählt `skippedCount` hoch. `DELETE …/hives/{hiveId}` (nicht bei `COMPLETED`) setzt einen offenen Eintrag auf `CANCELLED`; ein erledigter bleibt erledigt (Stockkarte bricht auch ihn ab).
- **Durchsehen:** `inspect` (nur `IN_PROGRESS`) nimmt den Body von `POST /api/inspections` mit derselben Prüfung, auch `actions`. `hiveId` muss das aktuelle Volk sein, sonst `400` „Inspection hive does not match current hive in batch“. Durchsicht, Aktionen, Rähmchen an den Brutzargen, Eintrag (`COMPLETED`, `inspectionId`, `completedAt`) und Abschluss laufen in einer Transaktion; scheitert etwas, bleibt alles wie vorher. `next` ist das neue `current` oder `null`.
- **Fortschritt** (`mapToResponse`): `total`, `completed`, `pending`, `cancelled`; `elapsedMinutes` (abgerundet seit `startedAt`), `averageMinutesPerHive` (ungerundet) und `estimatedRemainingMinutes` (aufgerundet), ohne Start bzw. ohne erledigtes Volk `null`. Die Uhr ist die des Moduls in UTC (Stockkarte: Ortszeit des Servers).
- **Löschen:** in jedem Status (Stockkarte nur bei `DRAFT`, ihre Hilfe sagt „jederzeit“); die Durchsichten bleiben. Wird eine Durchsicht gelöscht, bleibt der Eintrag mit `inspectionId: null`.
- **Liste:** Filter Stand wie bei Durchsichten (`x-apiary-id` oder `apiaryId`, fremd `404`), nach `createdAt` absteigend, dann `id`, mit gleich vielen Abfragen unabhängig von der Zahl.
- **Umzug eines Volks:** Zieht ein Volk in einen anderen Stand, werden seine offenen Einträge in Sammel-Durchsichten anderer Stände `CANCELLED`, und diese werden, wenn nichts mehr offen ist, abgeschlossen.

## Stand-Modus

`GET /api/today/round/{apiaryId}` (`getRound` in Stockkarte) liefert die Völker mit Status `ACTIVE` eines Stands, sortiert nach `positionRow`, `positionCol` (ohne Position zuletzt), Name, `id`, mit gleich vielen Abfragen unabhängig von der Zahl der Völker. Eine `apiaryId`, die keine UUID ist, ergibt `400`. Gespeichert wird über `POST`/`PATCH /api/inspections`.

- **Je Volk:** `{id, name, status, alerts:[], last, lastFeeding, lastTreatment, openInspectionId, doneInspectionId}`. „Heute“ ist der UTC-Tag der Uhr des Moduls (Stockkarte: Ortszeit).
- **`last`:** die letzte `COMPLETED`-Durchsicht vor heute mit `date` und den Feldern von `roundObservations`: `queenSeen`, `eggs` (`eggsFrames` über 0), `queenCells` (Schwarmzellen, ohne Angabe Weiselzellen über 0), `temperament` (`calm`, bei `defensive` oder `aggressive` stattdessen `defensive`), `broodFrames` (offene plus verdeckelte Bruträhmchen), `storesFrames` (Honigrähmchen); ohne solche Durchsicht `null`.
- **`status`:** `warn`, wenn eine offene (`SCHEDULED`/`OVERDUE`) Durchsicht vor jetzt liegt, sonst `ok`. `openInspectionId` ist die späteste offene bis Ende heute, `doneInspectionId` die späteste `COMPLETED` von heute. `lastFeeding` ist das Datum der letzten Fütterung, `lastTreatment` das der letzten Behandlung. `alerts` kommen mit späteren Etappen.

## Schnellkontrolle

Eine Schnellkontrolle (`QuickCheck` in Stockkarte) ist eine kurze Beobachtung an einem Stand oder Volk: `{id, hiveId, apiaryId, date, note, tags, photos:[], createdAt, updatedAt, createdByUserName}`.

- **Anlegen:** `apiaryId` ist Pflicht; mit `hiveId` gilt der Stand des Volks (wie Stockkarte). `date` ohne Angabe jetzt. `note` bis 2000 Zeichen, `tags` aus den Merkmalen und Erinnerungen der Durchsicht (`calm` … `thriving`, `honey_bound` … `prepare_for_winter`), ohne Doppelte, in der gesendeten Reihenfolge. Ohne Tag und ohne Notiz (auch nur Leerzeichen) kommt `400` (in Stockkarte prüft das nur die Oberfläche).
- **Liste:** Filter `hiveId`, `startDate`, `endDate` und der Stand; nach `date` absteigend, dann `id`. Ein `PATCH` gibt es nicht (wie Stockkarte).
- **Fotos:** gibt es noch nicht (kein Dateispeicher); `photos` ist immer `[]`, die Foto-Pfade ergeben `404`.
- **Verfasser:** wie bei [Durchsichten](#verfasser) in `quick_checks.created_by_sub`. Zieht das Volk um, zieht `apiary_id` der Schnellkontrolle mit, damit Helfer des alten Stands sie nicht mehr sehen.

## Rollen

| Aktion | `OWNER` | `EDITOR` | `VIEWER` |
| --- | --- | --- | --- |
| Stand und Völker lesen | ja | ja | ja |
| Volk anlegen, ändern, archivieren | ja | ja | `403` |
| Zargen ersetzen; Durchsicht anlegen, ändern, löschen; Aktion anlegen, ändern, löschen | ja | ja | `403` |
| Sammel-Durchsichten, ihr aktuelles Volk, Stand-Modus und Schnellkontrollen lesen | ja | ja | ja |
| Sammel-Durchsicht anlegen, ändern, starten, löschen, Volk überspringen, abbrechen, durchsehen; Schnellkontrolle anlegen, löschen | ja | ja | `403` |
| Durchsicht zu einem anderen Volk | Rolle an Quelle **und** Ziel, nur zwischen Völkern derselben Halterin oder desselben Halters | wie `OWNER` | `403` |
| Volk in einen anderen Stand umziehen | Rolle an Quelle **und** Ziel, nur zwischen Ständen derselben Halterin oder desselben Halters | wie `OWNER` | `403` |
| Ableger anlegen | ja; in einen anderen Stand wie beim Umzug | wie `OWNER` | `403` |
| `SPLIT`-Aktion ändern oder löschen, Ableger ohne Einträge der Tochter zurücknehmen | Rolle an den Ständen beider Völker | wie `OWNER` | `403` |
| Ableger mit Einträgen der Tochter zurücknehmen (`force`) | ja | `403` | `403` |
| Stand ändern oder löschen, Volk endgültig löschen | ja | `403` | `403` |
| Freigaben ansehen und verwalten | ja | `403` | `403` |
| Behandlung mit eingebautem Mittel oder einem der Halterin oder des Halters; Fütterung mit eingebauter Sorte oder einer der Halterin oder des Halters | ja | ja | `403` |
| Mittel und Futtersorten der Halterin oder des Halters sehen (`?apiaryId=`) | ja | ja | nur eingebaute und eigene Mittel, `[]` bei Sorten |
| Eigene Futtersorten, eigene Mittel und eigenes Lager verwalten, eigenes Bestandsbuch (`drucken`); die anderer ergeben `404` | ja | ja | ja |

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
| `GET /vos/export?subject=` | `{"module":"imkerei","apiaries":[{…,"hives":[{…,"boxes":[…],"inspections":[…],"actions":[…]}],"members":[{role,status,joinedAt}]}],"memberships":[{apiaryId,role,status,joinedAt,missingSince}],"authoredInspections":[{id,apiaryId,hiveId,date,status}],"authoredActions":[{id,apiaryId,hiveId,inspectionId,date,type}],"authoredQuickChecks":[{id,apiaryId,hiveId,date}],"authorMissingSince":null,"feedTypes":[…],"treatmentProducts":[…],"stockItems":[{…,"movements":[…]}],"heldMedicineRecords":[…],"keeperProfile":{…}}` mit allen Feldern und Zeitstempeln; je Stand außerdem `batchInspections` (mit Einträgen) und `quickChecks` (mit Notiz und Tags, statt der Verfasser-Kennung `createdBySubject`); Völker mit `parentHiveId`; Durchsichten mit Notizen, Beobachtungen und Bewertung, Aktionen (alle, auch die an Durchsichten, mit Statuswechsel und Ableger) mit Notizen und Details wie gespeichert, beide statt der Verfasser-Kennung mit `createdBySubject: true/false`; `members` ohne das `sub` der Helfer; `memberships` sind die Freigaben fremder Stände an das Subject, `authoredInspections`, `authoredActions` und `authoredQuickChecks` seine Durchsichten, Aktionen und Schnellkontrollen an fremden Ständen ohne Inhalt, `authorMissingSince` seit wann es als Verfasser im Verzeichnis fehlt; `feedTypes` die eigenen Futtersorten (Fütterungen tragen die Kopie), `treatmentProducts` die eigenen Mittel, `stockItems` das Lager mit allen Bewegungen, `heldMedicineRecords` die [gesperrten](#sperre) Einträge des Bestandsbuchs (ohne Notiz und Verfasser), Behandlungen mit der kopierten Wartezeit, `keeperProfile` die [Betriebsdaten](#betriebsdaten) oder `null` |
| `POST /vos/erase?subject=` | beendet alle Sitzungen des Subjects, [sperrt](#sperre) Erwerb und Behandlungen, solange sein Bestandsbuch läuft (bis fünf Jahre nach dem Jahr des letzten Eintrags), und löscht danach alle seine Stände samt Völkern, Zargen, Durchsichten, Aktionen, Sammel-Durchsichten, Schnellkontrollen und Freigaben, seine Futtersorten (Fütterungen fremder Stände verweisen nie darauf), seine Mittel und sein Lager, seine Freigaben an fremden Ständen und seine Verfasser-Kennung an fremden Durchsichten, Aktionen und Schnellkontrollen (`NULL`) samt `missing_authors` und seine Betriebsdaten (nicht gesperrt); idempotent, immer `{"status":"ok"}` |
| `GET /vos/records` | `{"module":"imkerei","records":[…]}`: je Verarbeitung `id`, `storage` (Tabelle oder `memory`), `purpose`, `data_categories`, `data_subjects`, `legal_basis`, `retention`, `recipients`, jeweils `de` und `en` |

Ein unbekanntes Subject ergibt dieselbe Form mit leeren Listen.

## Datenarten

| Wo | Was | Zweck, Rechtsgrundlage | Löschung |
| --- | --- | --- | --- |
| Tabelle `apiaries` | `owner_sub` (pseudonyme Kennung je Modul aus der Anmeldung, nie Konto- oder Mitglieds-ID), Name, Ort, Koordinaten, Prüfart, Zeitstempel | Bestandsführung der eigenen Bienenhaltung; Art. 6 Abs. 1 lit. b und f DSGVO | durch die Halterin oder den Halter oder `/vos/erase` (Austritt, Art. 17) |
| Tabelle `hives` | Name, Notizen, Aufstellungsdatum, Status, Position, Einstellungen, Zeitstempel; `parent_hive_id` (das Muttervolk eines Ablegers) | wie oben | mit dem Stand oder einzeln; `parent_hive_id` wird `NULL`, wenn das Muttervolk gelöscht wird |
| Tabelle `boxes` | Zargen: Position, Rähmchenzahl, Absperrgitter, Art, Bauform, Rähmchenmaß, Farbe, `added_at`, Einwinterung; Personenbezug nur über den Stand | wie oben | mit dem Volk, dem Stand, `PUT …/boxes` oder `/vos/erase` der Halterin oder des Halters |
| Tabelle `inspections` | Durchsichten: Datum, Status, Temperatur, Wetter, Notizen (Freitext, kann Personenbezug enthalten), Bewertung (nur von Hand gesetzte Werte), Zeitstempel; `created_by_sub` (pseudonyme Kennung der Verfasserin oder des Verfassers), kein Name | Stockkarte des Volks; Art. 6 Abs. 1 lit. b und f DSGVO | einzeln, mit dem Volk, dem Stand oder `/vos/erase` der Halterin oder des Halters; `created_by_sub` an fremden Ständen mit `/vos/erase` der Verfasserin oder des Verfassers oder 30 Tage nach dem Fehlen im Verzeichnis, sobald keine Freigabe mehr besteht (auch nach Verlassen, Entfernen oder Umzug des Volks); an eigenen Ständen mit `/vos/erase`. Notizen eines Helfers bleiben Teil der Stockkarte; Berichtigung und Löschung über die Halterin oder den Halter |
| Tabelle `inspection_observations` | Beobachtungen als Typ und Wert | wie oben | mit der Durchsicht |
| Tabelle `apiary_members` | `member_sub` (pseudonyme Kennung des Helfers), Stand, Rolle, Status, `joined_at`, `missing_since`; kein Name, keine E-Mail | Freigabe eines Stands an Helfer; Art. 6 Abs. 1 lit. b und f DSGVO | durch die Halterin oder den Halter, beim Verlassen, mit dem Stand, `/vos/erase` (sofort) oder 30 Tage nach dem Fehlen im Verzeichnis |
| Tabelle `actions` | Aktionen: Art, Datum, Durchsicht, Notizen (Freitext, kann Personenbezug enthalten, bei `NOTE` der Inhalt), Zeitstempel; `created_by_sub` (pseudonyme Kennung der Verfasserin oder des Verfassers, beim Protokoll der Zargen leer), kein Name | Stockkarte des Volks; Art. 6 Abs. 1 lit. b und f DSGVO | einzeln, mit der Durchsicht, dem Volk, dem Stand oder `/vos/erase` der Halterin oder des Halters; `created_by_sub` wie bei `inspections`. Freitext eines Helfers bleibt Teil der Stockkarte; Berichtigung und Löschung über die Halterin oder den Halter |
| Tabelle `feeding_actions` | Fütterung: Futtersorte und Konzentration (Freitext; bei einer eigenen Sorte die Kopie ihres Namens mit `feed_type_id`), Menge, Einheit, Dichte und Zuckeranteil (bei einer eigenen Sorte deren Kopie), berechnete Futter- und Zuckermasse, Wasser | wie oben | mit der Aktion; `feed_type_id` wird `NULL`, wenn die Sorte gelöscht wird |
| Tabellen `frame_actions`, `box_configuration_actions`, `maintenance_actions` | Rähmchen (Anzahl), Protokoll der Zargen (Zahlen, Art und Rähmchen je Zarge), Pflege (Teil, gereinigt oder ersetzt); Personenbezug nur über den Stand | wie oben | mit der Aktion |
| Tabelle `status_change_actions` | Statuswechsel: Status vorher und nachher (feste Codes); Personenbezug nur über den Stand | wie oben | mit der Aktion |
| Tabelle `split_actions` | Ableger: `split_id`, Rolle, das andere Volk (`counterpart_hive_id`), Zahl der Rähmchen, Verbleib der Königin (fester Code); Personenbezug nur über den Stand | wie oben | mit der Aktion (beide Hälften gemeinsam); `counterpart_hive_id` wird `NULL`, wenn das andere Volk gelöscht wird |
| Tabelle `batch_inspections` | Sammel-Durchsichten: Name (Freitext), Status, Beginn, Abschluss, Zeitstempel; kein Verfasser | Stockkarte des Stands; Art. 6 Abs. 1 lit. b und f DSGVO | einzeln (in jedem Status), mit dem Stand oder `/vos/erase` der Halterin oder des Halters; die damit angelegten Durchsichten bleiben |
| Tabelle `batch_inspection_hives` | Warteschlange: Volk, Reihenfolge, Status, Durchsicht, Zeitpunkt der Erledigung, Zahl der Überspringungen; Personenbezug nur über den Stand | wie oben | mit der Sammel-Durchsicht oder dem Volk |
| Tabelle `quick_checks` | Schnellkontrollen: Stand, Volk, Datum, Notiz (Freitext, kann Personenbezug enthalten), Tags (feste Codes), Zeitstempel; `created_by_sub` (pseudonyme Kennung der Verfasserin oder des Verfassers), kein Name | Stockkarte des Volks; Art. 6 Abs. 1 lit. b und f DSGVO | einzeln, mit dem Volk, dem Stand oder `/vos/erase` der Halterin oder des Halters; `created_by_sub` wie bei `inspections`. Freitext eines Helfers bleibt Teil der Stockkarte |
| Tabelle `missing_authors` | `sub` (pseudonyme Kennung einer Verfasserin oder eines Verfassers an fremden Ständen), `missing_since`; kein Name | Frist für die Verfasser-Kennung; Art. 6 Abs. 1 lit. b und f DSGVO | beim Wiederauftauchen im Verzeichnis, wenn die Kennung nach 30 Tagen gelöst ist oder keine fremde Durchsicht, Aktion oder Schnellkontrolle mehr auf sie verweist, `/vos/erase` |
| Tabelle `user_feed_types` | eigene Futtersorten: `owner_sub`, Name (Freitext), Form, Dichte, Zuckeranteil, archiviert, Zeitstempel; Empfänger die Person selbst und Helfer mit Rolle `EDITOR` an ihren Ständen (ohne `owner_sub`) | Bestandsführung; Art. 6 Abs. 1 lit. b und f DSGVO | durch die Person oder `/vos/erase`; Fütterungen behalten Name, Dichte und Zuckeranteil |
| Tabelle `treatment_products` | eigene Mittel: `owner_sub`, Name, Form, Anwendung, Einheit, Dichte, Wartezeit, Zeitstempel; Empfänger die Halterin oder der Halter und Helfer mit Rolle `EDITOR` | Bestandsführung; Art. 6 Abs. 1 lit. b und f DSGVO | durch die Halterin oder den Halter oder `/vos/erase`; Behandlungen behalten Name und Wartezeit |
| Tabelle `treatment_actions` | Behandlungen: Mittel (Name, Verweis) und kopierte Wartezeit, Menge, Einheit, Charge, Dauer (Freitext), Milbenzählung | Bestandsbuch (Art. 108 VO (EU) 2019/6); Art. 6 Abs. 1 lit. b und f, für die Halterin oder den Halter lit. c DSGVO | mit der Aktion; beim Löschen von Volk, Stand oder `/vos/erase` erst gesperrt |
| Tabelle `stock_items` | Lager: `owner_sub`, Name, Kategorie, Einheit, Mittel, Katalogeintrag, Mindestbestand, Notizen (Freitext), archiviert | Bestandsführung; Art. 6 Abs. 1 lit. b und f DSGVO | durch die Halterin oder den Halter (nur ohne Bewegungen) oder `/vos/erase` |
| Tabelle `stock_movements` | Erwerb, Korrektur, Verbrauch: Menge, Datum, Lieferant (Freitext, kann eine natürliche Person sein), Charge, Ablaufdatum, Preis, Notiz (Freitext), Behandlung; keine Verfasser-Kennung | Bestandsbuch; wie `treatment_actions` | mit dem Posten oder `/vos/erase` (Erwerb und Korrekturen erst gesperrt); Verbrauch mit seiner Behandlung |
| Tabelle `medicine_record_holds` | gesperrte Einträge des Bestandsbuchs: `owner_sub`, Art, Quelle, Datum, Art der Bewegung, Mittel, Menge, Einheit, Charge, Lieferant, Ablaufdatum, Volk und Name des Stands, Wartezeit, Dauer; keine Notizen, kein Verfasser, keine Koordinaten | Aufbewahrung nach Art. 108 Abs. 4 VO (EU) 2019/6; Art. 6 Abs. 1 lit. c, Art. 17 Abs. 3 lit. b, Art. 18 DSGVO | fünf Jahre nach dem Ende des Kalenderjahres des letzten Eintrags im Bestandsbuch der Person (1. Januar des sechsten Folgejahres, UTC; ein neuer Eintrag verlängert), automatisch (beim Start und stündlich) |
| Tabelle `keeper_profiles` | Betriebsdaten: `owner_sub`, Name, Anschrift (oft der Wohnort), Registriernummer, alle freiwillig und von der Person selbst eingetragen, `updated_at`; Empfänger nur die Person (Druckansicht) und `/vos/export`, nie Helfer | Identifikation der Halterin oder des Halters im Bestandsbuch; Art. 6 Abs. 1 lit. c DSGVO i. V. m. Art. 108 VO (EU) 2019/6 | durch die Person (`PUT` mit allen Feldern `null`) oder `/vos/erase`; nicht mit dem Bestandsbuch gesperrt |
| Browser | Cache `imkerei-<build>` des Service Workers: nur die statischen Dateien der Oberfläche (`index.html`, `assets/*`, Symbol, Manifest), keine Antwort der API; `sessionStorage` `imkerei.sign-in`: Zeitpunkt der letzten Umleitung zur Anmeldung (Schutz gegen Schleifen), sonst nichts | Oberfläche auch ohne Netz starten; Anmeldung ohne Schleife | der Cache beim nächsten Build, `sessionStorage` mit dem Tab oder nach erfolgreicher Anmeldung |
| Speicher | Sitzung: pseudonyme Kennung, Anzeigename, Rechte | Anmeldung und Rechteprüfung | nach höchstens 60 Minuten, bei Abmeldung, `/vos/erase` oder Neustart |
| Speicher | Verzeichnis: pseudonyme Kennung und Anzeigename aller aktiven Konten | Auswahl der Helfer, Namen der Helfer, Ende von Freigaben ausgeschiedener Konten | beim nächsten Abruf; scheitern Abrufe, spätestens 16 Minuten nach dem letzten erfolgreichen; bei `401`/`403` des Kerns oder Neustart sofort |

Empfänger von Ständen und Völkern sind die Halterin oder der Halter und die von ihr oder ihm freigegebenen Helfer. Koordinaten sind oft der Wohnort; sie gehen nur an diese und an `/vos/export`. Logs enthalten nur Methode, Routenmuster (ohne IDs und Query), Status und Dauer, beim Verzeichnis nur Status oder Fehler und beim Abgleich nur Anzahlen: kein Token, kein Secret, kein Subject, keine Mitglieds-ID, kein Name, kein Inhalt (keine Notiz, kein Name einer Sammel-Durchsicht, kein Beobachtungswert, kein Tag, keine Futtersorte, kein Mittelname, keine Charge, kein Lieferant, keine Menge, keine Betriebsdaten, kein Jahr aus dem Pfad, auch nicht bei Fehlern der Prüfung; beim Löschen abgelaufener Sperren nur die Anzahl). Es gibt keine Fremdschlüssel über Modulgrenzen.
