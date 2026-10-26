# Modul Chat

Kurz Bescheid sagen im Verein, ohne WhatsApp-Gruppe: Gespräche zu zweit und in Gruppen zwischen Konten des Vereins. Grundlage ist das [Konzept](../../docs/konzept-chat.md), der Datenschutz steht im [Verarbeitungsverzeichnis](../../docs/datenschutz/chat.md).

**Stand: Teil 1.** Ein Go-Server ohne Oberfläche: Anmeldung über den Kern, Gespräche, Nachrichten über eine JSON-API und Server-Sent Events, die Pflicht-Endpunkte `/vos/*` und die Löschfrist. Die Oberfläche (PWA) kommt mit Teil 2, Dateien, Zähler in der oberen Leiste, Benachrichtigungen, Suche und Gruppen aus Rollen mit Teil 3.

## Aufbau

Go wie der Kern, im Go-Modul des Repositorys (kein eigenes `go.mod`), nur Standardbibliothek und `modernc.org/sqlite`. Aus `core/` importiert der Chat nichts (ein Test prüft das); mit dem Kern spricht er nur über `VOS_CORE_URL`.

| Paket | Aufgabe |
| --- | --- |
| `cmd/vos-chat` | Programm: Konfiguration, Server, Herunterfahren |
| `internal/config` | Umgebungsvariablen |
| `internal/vostoken` | Prüfung von Aufruf-Token und ID-Token (ES256), JWKS-Cache |
| `internal/login` | Anmeldung (OIDC Code-Flow mit PKCE), Sitzungen |
| `internal/store` | SQLite mit Migrationen (`migrations/NNNN_*.sql`) |
| `internal/api` | JSON-API unter `/api/v1` |
| `internal/events` | Server-Sent Events |
| `internal/vos` | Pflicht-Endpunkte |
| `internal/retention` | Löschfrist |
| `internal/fakecore` | nachgebauter Kern für Tests |

## Bauen

```sh
docker build -f modules/chat/Dockerfile -t codeberg.org/oerm/vereinos-chat:2026.10.0 .
```

Build-Kontext ist die Wurzel des Repositorys; das Dockerfile kopiert nur `go.mod`, `go.sum` und `modules/chat`. Das Image ist `scratch` mit einem statischen Programm (etwa 5 MB), läuft als `65532:65532` und hat `GOMEMLIMIT=64MiB`. `/data` gehört 65532; ein neues Volume übernimmt das.

Tests: `./scripts/check` prüft den Chat mit (gofmt, vet, Tests, Manifest). Den Bau des Images prüft ein Test nur auf Wunsch, weil sonst jeder Lauf ein Image baut:

```sh
VOS_CHAT_IMAGE_TEST=1 go test ./modules/chat/cmd/vos-chat -run TestImage   # braucht lokales Go und Docker
```

## Umgebung

Vom Supervisor (siehe [Anmeldung an Modulen](../../docs/module-anmeldung.md#was-ein-modul-bekommt)):

| Variable | Bedeutung |
| --- | --- |
| `VOS_MODULE_ID` | Modul-ID, `chat` (auch ohne Variable) |
| `VOS_CORE_URL` | Rückweg zum Kern, `http://core:8080`: JWKS, Token-Endpunkt, Discovery |
| `VOS_MODULE_URL` | eigene Adresse, etwa `https://chat-k7m2qx9a.verein.example`; nur diese `Origin` darf schreiben |
| `VOS_OIDC_ISSUER` | Aussteller der Tokens (`public_url` des Kerns) |
| `VOS_OIDC_CLIENT_ID` | gleich `VOS_MODULE_ID` |
| `VOS_OIDC_CLIENT_SECRET_FILE` | Datei mit dem Client-Secret; das Secret steht nie in der Umgebung |

Fehlen `VOS_MODULE_URL` und alle `VOS_OIDC_*`, startet der Chat ohne Anmeldung: `/vos/*` funktioniert (den Aussteller holt er dann aus der Discovery des Kerns), alles für Nutzer antwortet `503 {"error":"sign_in_not_configured"}`. Ist nur ein Teil gesetzt, die Secret-Datei nicht lesbar oder `VOS_OIDC_CLIENT_ID` ≠ `VOS_MODULE_ID`, endet der Start mit einem Fehler.

Eigene Variablen, nur für Entwicklung und Tests (der Supervisor reicht keine durch):

| Variable | Standard | Bedeutung |
| --- | --- | --- |
| `VOS_CHAT_ADDR` | `:8080` | Adresse des Servers |
| `VOS_CHAT_DATA_DIR` | `/data` | Ordner der Datenbank `chat.db` (Ordner `0700`, Datei `0600`) |
| `VOS_CHAT_RETENTION_DAYS` | `365` | Löschfrist in Tagen, 1 bis 3650 |

Logs gehen als JSON (`slog`) auf stdout, ohne Kennungen, Nachrichtentexte, Tokens, Cookies, Secret und Query-Strings. Nach SIGTERM beendet sich der Server in höchstens 10 Sekunden; offene Event-Streams enden sofort.

## Anmeldung

| Weg | Was passiert |
| --- | --- |
| `GET /login` | startet die Anmeldung am Kern (Code-Flow, PKCE `S256`, `state`, `nonce`; 10 Minuten gültig, nur einmal nutzbar; an den Browser gebunden über das Cookie `__Host-chat_login`). `?silent=1` fragt mit `prompt=none` |
| `GET /callback` | prüft `state`, Browser-Bindung und `iss`, löst den Code am Kern ein (`client_secret_basic`), prüft das ID-Token (ES256, `iss`, `aud` = Modul-ID, `exp`/`iat` mit 30 s Toleranz, `nonce`), legt Konto und Sitzung an und leitet auf `/`. `login_required` bei `silent` leitet auf `/login`, andere Fehler ergeben `400 {"error":"…"}` |
| `GET /` | ohne Sitzung auf `/login`, mit Sitzung auf `/api/v1/me` |

Die Sitzung ist das Cookie `__Host-chat_session` (unter `http://` ohne Präfix), `HttpOnly`, `SameSite=Lax`, `Path=/`, `Secure` unter https. Sie gilt **genau 1 Stunde** ab der Anmeldung und wird nicht verlängert; Teil 2 erneuert sie still mit `/login?silent=1`. In der Datenbank steht nur der SHA-256 des Cookie-Werts. Bei einem unbekannten `kid` lädt der Chat den JWKS höchstens einmal je 60 Sekunden neu.

## API

JSON unter `/api/v1`, nur mit Sitzung (`401 not_signed_in`). **Schreibende Aufrufe** (`POST`, `PATCH`, `DELETE`) brauchen `Content-Type: application/json` und `Origin` = `VOS_MODULE_URL` (sonst `403`), höchstens 16 KiB Body (`413`) und höchstens 10 je Sekunde und Konto, kurzzeitig 30 (`429` mit `Retry-After: 1`). Wer nicht Mitglied eines Gesprächs ist, bekommt dafür `404`. Fehler kommen als `{"error":"<code>"}`, ohne Texte.

| Aufruf | Wirkung |
| --- | --- |
| `GET /me` | `{"subject":"…"}` |
| `GET /conversations` | `{"conversations":[…]}`: je Gespräch `id`, `kind` (`direct`, `group`), `name`, `description`, `members` (`subject`, `role`), `last_message` (`id`, `created_at`) oder `null`, `last_read_message_id`, `unread` |
| `POST /conversations/direct {subject}` | Gespräch zu zweit: `201` neu, `200` vorhanden (höchstens eines je Paar; wer es verlassen hatte, ist wieder drin). Partner muss sich schon angemeldet haben (`400 unknown_subject`), nicht man selbst (`400 self`) |
| `POST /conversations/groups {name, description?, members?}` | Gruppe, `name` 1–80 Zeichen, `description` bis 500, `members` bis 1000 Kennungen; wer anlegt, ist Leitung. `201` |
| `PATCH /conversations/{id} {name?, description?}` | nur Leitung |
| `POST /conversations/{id}/members {subject}` | nur Leitung; neue Mitglieder sehen den ganzen Verlauf |
| `DELETE /conversations/{id}/members/{subject}` | Leitung entfernt, jede Person kann sich selbst entfernen (Verlassen). Geht die letzte Leitung, wird das am längsten anwesende Mitglied Leitung; ohne Mitglieder verschwindet das Gespräch. `204` |
| `GET /conversations/{id}/messages?before=&after=&limit=` | `{"messages":[…]}`, älteste zuerst. Ohne `before`/`after` die neuesten; `after=0` von Anfang an; `limit` Standard 50, höchstens 200 |
| `POST /conversations/{id}/messages {body, reply_to?}` | `body` 1–4000 Zeichen, gültiges UTF-8, keine Steuerzeichen außer Zeilenumbruch und Tab, nicht nur Leerraum; `reply_to` aus demselben Gespräch. `201` |
| `PATCH /messages/{id} {body}` | nur eigene, nicht gelöschte (`409 message_deleted`) |
| `DELETE /messages/{id}` | nur eigene; leert `body`, setzt `deleted_at`, die Nachricht bleibt als Platzhalter |
| `POST /conversations/{id}/read {message_id}` | Lesezeiger, geht nur vorwärts und höchstens bis zur neuesten Nachricht; Antwort `conversation_id`, `last_read_message_id`, `unread` |
| `GET /events` | Server-Sent Events, siehe unten |

Eine Nachricht hat `id`, `conversation_id`, `author` (Kennung, `null` nach einer Löschung der Person), `body`, `reply_to`, `edited_at`, `deleted_at`, `created_at`. `unread` zählt fremde, nicht gelöschte Nachrichten hinter dem Lesezeiger.

### Ereignisse (`GET /api/v1/events`)

`text/event-stream`, je Ereignis `id`, `event` und `data` (JSON). Jedes geht nur an die Mitglieder des Gesprächs in diesem Moment.

| `event` | `data` | an |
| --- | --- | --- |
| `message.created`, `message.updated`, `message.deleted` | die Nachricht | Mitglieder |
| `conversation.updated` | das Gespräch mit Mitgliedern (angelegt, umbenannt, Mitglieder geändert) | Mitglieder |
| `conversation.removed` | `{"id":…}` | wer entfernt wurde oder gegangen ist |
| `read` | Lesezeiger wie bei `POST …/read` | die lesende Person (andere Tabs) |
| `reset` | `{}` | der Client hat zu viel verpasst und lädt neu |

- Die `id` ist `<boot>.<seq>`. Mit `Last-Event-ID` liefert der Server, was seit dieser ID kam, aus einem Puffer der letzten 1024 Ereignisse, höchstens 8 MiB (Daten und Empfänger). Ist die ID von einem früheren Start oder zu alt, kommt `reset` (Vorbild: Zulip). Nach dem Bearbeiten oder Löschen einer Nachricht, einer Löschung nach Art. 17 und einer Löschfrist, die Nachrichten oder Gespräche gelöscht hat, leert der Server den Puffer: Wer mit einer älteren ID kommt, bekommt `reset` und lädt neu, aber nie einen gelöschten oder alten Text. Der Stream beginnt mit `retry: 1000` und einer `id` ohne Daten, damit auch ein ruhiger Stream die Position weitergibt.
- **Jeder Stream endet nach 25 Sekunden** von selbst, der Browser verbindet sich nach 1 Sekunde neu. Der Ingress des Kerns bricht Anfragen nach 30 Sekunden ab und zählt abgebrochene gegen das Modul.
- Höchstens 8 Streams je Konto und 256 insgesamt, sonst `503 too_many_streams`. Kommt ein Stream mit dem Lesen nicht nach, bekommt er `reset` und endet.

## Pflicht-Endpunkte

Nur für den Kern, jeweils mit [Aufruf-Token](../../sdk/pflicht-endpunkte.md), geprüft vor jedem Datenzugriff. Ohne gültiges Token gibt es für jeden Pfad unter `/vos` dieselbe `401`-Antwort.

| Aufruf | Antwort |
| --- | --- |
| `GET /vos/health` | `200 {"status":"ok"}`, `503`, wenn die Datenbank nicht antwortet |
| `GET /vos/export?subject=` | `{"module":"chat","data":{"account":…,"memberships":[…],"messages":[…]}}`: Konto, Mitgliedschaften (Gespräch, Art, Gruppenname, Rolle, Beitritt, Lesezeiger), eigene Nachrichten mit Zeiten, laufende Sitzungen (Beginn, Ende; ohne Hash) |
| `POST /vos/erase?subject=` | `200 {"status":"erased"}`, gleich für unbekannte Kennungen und bei Wiederholung. Eigene Nachrichten verlieren Text und Autor, Mitgliedschaften, Konto und alle Sitzungen gehen (die Person ist sofort überall abgemeldet, offene Streams enden), danach `wal_checkpoint(TRUNCATE)` und ein leerer Ereignis-Puffer |
| `GET /vos/records` | Beitrag zum Verarbeitungsverzeichnis (de/en): Zweck, Rechtsgrundlage, Datenarten mit Fristen, Empfänger (keine). Erster Vorschlag, bis `sdk/` einen Vertrag hat |

## Löschfrist

Beim Start und dann stündlich, in Stapeln zu 1000 Zeilen: Nachrichten älter als die Frist (ein `reply_to` darf danach ins Leere zeigen), Gespräche ohne Mitglieder und Gespräche ohne Nachrichten, die älter als die Frist sind, abgelaufene Sitzungen und begonnene Anmeldungen, Konten ohne Gespräch, deren letzte Anmeldung älter als die Frist ist. Wurde etwas gelöscht, folgt `wal_checkpoint(TRUNCATE)`; gingen Nachrichten oder Gespräche, leert der Server auch den Ereignis-Puffer. Offene Clients erfahren davon nichts, bis sie neu laden.

## Lokal ausprobieren

**Ohne Container**, Kern lokal auf `127.0.0.1:8300` (`public_url` `http://localhost:8300`):

```sh
(umask 077; go run ./core/cmd/vos-core oidc-client set --manifest modules/chat/module.json \
  --redirect-uri /callback > /tmp/chat-secret)     # Secret auf stdout (Datei nur für dich lesbar), module_url auf stderr
go run ./core/cmd/vos-core ingress set chat --upstream http://127.0.0.1:8080
# Kern neu starten, dann:
VOS_MODULE_URL=http://chat-<zufall>.localhost:8300 VOS_OIDC_ISSUER=http://localhost:8300 \
VOS_OIDC_CLIENT_ID=chat VOS_OIDC_CLIENT_SECRET_FILE=/tmp/chat-secret VOS_CORE_URL=http://127.0.0.1:8300 \
VOS_CHAT_ADDR=127.0.0.1:8080 VOS_CHAT_DATA_DIR=/tmp/chat-data go run ./modules/chat/cmd/vos-chat
```

Danach `http://chat-<zufall>.localhost:8300/` im Browser öffnen: Anmeldung am Kern, dann `{"subject":"…"}`. `vos-core module-health chat` muss `200` ergeben.

**Im Container über den Supervisor:** Image wie oben bauen, dann

```sh
vos-supervisor serve --socket /tmp/vs/s.sock --dir ./.supervisor --catalog modules --no-pull --allow-rootful
```

und den Kern mit `VOS_SUPERVISOR_SOCKET=/tmp/vs/s.sock` starten (siehe [Supervisor](../../docs/supervisor.md)). Unter **Verwaltung → Module** „Chat“ hinzufügen: Der Kern registriert den Client, der Supervisor gibt dem Modul Adresse und Secret. `vos-core module-health chat` ergibt `200`, die Modul-Adresse führt zur Anmeldung. `vos-supervisor install --manifest modules/chat/module.json --no-pull` auf der Kommandozeile startet den Chat ohne Anmeldung (nur `/vos/*`).

`docker stats` zeigt im Leerlauf etwa 5 MB.

## Grenzen von Teil 1

- Keine Namen: Die API kennt nur Kennungen. Anzeigenamen kommen mit dem Konto-Verzeichnis des Kerns (Teil 2).
- Direktgespräche nur mit Konten, die sich schon einmal am Chat angemeldet haben.
- Wer im Kern austritt, bleibt bis zum Abgleich (Teil 3) in seinen Gruppen eingetragen, kommt aber nach höchstens einer Stunde nicht mehr hinein.
- Keine Ende-zu-Ende-Verschlüsselung (siehe Konzept).
