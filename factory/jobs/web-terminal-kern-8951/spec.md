# Web-Terminal Teil 21b: Kern mit WebSocket (#21)

## Ziel
Admins sollen `vos` im Browser nutzen können, ohne SSH-Zugang zum Server. Teil 21a hat den abgeschotteten Shell-Container gebaut. Dieser Teil verbindet ihn über einen WebSocket mit dem angemeldeten Konto und erzwingt im Kern die Grenzen, die der Agent gegen die eigene Shell nicht sicher halten kann: Leerlauf, Höchstdauer, Widerruf des Tokens, `DELETE` und Abbruch bei Abmeldung, Sperre oder Rollenentzug. Die Oberfläche mit xterm kommt in 21c.

## Umfang
- **Recht** `core.terminal.use` in `access` (`CoreRights`, `AdminRights`), `docs/rollen.md` („Nur für die Administration empfohlen“), Rechtelisten und i18n (de/en) in `web/app/src/lib/{roles,admin}.ts`. `admin` hat das Recht automatisch, weil die Rolle alle Rechte aus dem Katalog hat. Andere Rollen bekommen es nur, wenn jemand es ausdrücklich vergibt. Eine Migration ist nicht nötig.
- **Gemeinsames Rahmenformat:** `terminal_frame.go` wird nach `core/internal/termframe` verschoben (nur Standardbibliothek). Supervisor und Kern nutzen es, `TestNoCoreImports` lässt es zu. Das Verhalten von 21a bleibt unverändert.
- **Neues Paket `core/internal/terminal`** mit dem Supervisor-Client für `POST/GET/DELETE /v1/terminals` (Host `supervisor`, Antworten höchstens 256 KiB, `id` genau 16 Hex-Zeichen). `GET` und `DELETE` warten höchstens 3 s, `POST` höchstens 70 s, weil der Image-Import bis zu 60 s dauern kann. Dazu kommen Sitzungsverwaltung, WebSocket-Handler und der Listener für `core.sock`. Die Verdrahtung liegt in `cmd/vos-core` (`terminal_wiring.go`), aktiv nur mit `supervisor_socket`.
- **Endpunkt** `GET /api/v1/terminal` (WebSocket-Upgrade, nur HTTP/1.1). Die Prüfungen laufen in dieser Reihenfolge, Fehler kommen als JSON vor dem Upgrade:
  1. `Origin` muss genau der eigene Origin sein. Ist `Sec-Fetch-Site` gesetzt, muss es `same-origin` sein. Sonst `403 origin_mismatch`. Das ist der CSRF-Schutz.
  2. Sitzung per Cookie (Bearer bleibt erlaubt), sonst `401`.
  3. Recht, sonst `403 forbidden`.
  4. Frische Bestätigung innerhalb von `auth.ReauthWindow` (10 min), sonst `403 reauth_required`. Ein Konto ohne Faktor ist nie frisch.
  5. Höchstens eine Sitzung je Konto, sonst `409 terminal_open`.
  6. `supervisor_off`, `supervisor_unavailable`, `terminal_limit` (409), `terminal_unavailable` und `terminal_start_timeout` (503) wie bei den Modul-Endpunkten.

  `coder/websocket` läuft mit `InsecureSkipVerify` nur, weil der Kern den Origin selbst prüft. Kompression ist aus, `SetReadLimit` steht auf 32 KiB.
- **Nachrichten:** Vom Client kommen binär die Eingabe (≤ 32 KiB, Rahmen `0x01`) und als Text `{"type":"resize","rows":r,"cols":c}` (1–500, ≤ 128 Byte, Rahmen `0x03`). Vom Kern gehen binär die Ausgabe (Rahmen `0x02`) und zum Schluss als Text `{"type":"end","reason":"…"}`, danach Close 1000. Ungültige Nachrichten beenden die Sitzung (`invalid`). Der Kern sendet alle 30 s einen Ping. Kommt binnen 30 s kein Pong oder hängt ein Schreibvorgang länger als 10 s, endet die Sitzung (`client_gone`).
- **Server-Zeitlimits:** Vor `Accept` setzt der Handler Lese- und Schreib-Deadline über `http.ResponseController` auf null, sonst kappt der `WriteTimeout` von 30 s die Verbindung. Alle Middlewares im Handler-Pfad müssen `Hijack` über `Unwrap` durchreichen. `RegisterOnShutdown` beendet beim Herunterfahren alle Sitzungen (`shutdown`), denn `Shutdown` kennt gehijackte Verbindungen nicht.
- **Ablauf einer Sitzung:**
  1. Eintrag `terminal.started` ins Prüfprotokoll. Scheitert er, antwortet der Kern mit `500` und ruft den Supervisor nicht auf.
  2. `POST /v1/terminals`.
  3. Pfade ableiten, nie aus der Antwort übernehmen: `<Ordner von supervisor_socket>/terminal/<tid>/{pty,core}.sock`, jeder Pfad ≤ 103 Byte.
  4. `core.sock` mit `0666` anlegen. Existiert die Datei schon, ist das ein Fehler.
  5. `pty.sock` per `Lstat` prüfen (Socket, kein Symlink), dann verbinden.
  6. Init-Rahmen mit dem Token senden.
  7. WebSocket annehmen und Daten weiterleiten.
- **Terminal-Token:** 32 Zufallsbyte, base64url. Der Kern hält nur den SHA-256 im Speicher. Ein Token gehört zu Konto, Eltern-Sitzung und `tid` und läuft spätestens 60 min nach dem Start ab. Gültig ist es nur auf dem `core.sock` dieses Terminals: Der Listener markiert den Request-Context, `auth.Service` prüft dort nur Terminal-Tokens (Bearer), Cookies zählen dort nicht, und auf dem normalen Listener gilt ein Terminal-Token nie. Bei jeder Anfrage muss auch die Eltern-Sitzung noch gültig sein. `Principal.Fresh` ist immer `false`, `last_seen_at` bewegt sich nicht. Weil das Token nur im Speicher liegt, ist es mit jedem Neustart des Kerns ungültig.
- **`core.sock`-Server:** eigener `http.Server` mit den Zeitlimits von `newServer`.
  - `Host` muss genau `127.0.0.1:8300` sein, sonst `403 not_for_terminal`. `X-Forwarded-*` ergibt ebenfalls `403`.
  - Erlaubt ist nur `/api/v1/…`, ausgenommen `/api/v1/auth/…` außer `GET /api/v1/auth/status`. Ausgenommen sind damit auch Logout, Reauth und CLI-Login. Alles andere ergibt `404`: kein Webui, kein `/oidc`, kein Ingress, kein Rückweg.
- **Ende:**
  - Die Sitzung endet bei Shell-Ende (`exit`, der Rahmen `0x05` ist nur ein Hinweis) und wenn `pty.sock` schließt (`closed`). Sie endet auch, wenn der WebSocket schließt (`client_gone`), nach 15 min ohne Eingabe (`idle`, Größenänderungen zählen nicht) und nach 60 min (`max_duration`).
  - Alle 15 s prüft der Kern außerdem die Eltern-Sitzung, das Konto und das Recht. Ist die Sitzung abgemeldet oder abgelaufen, endet das Terminal mit `session_ended`, bei gesperrtem Konto mit `account_locked`, bei fehlendem Recht mit `right_revoked`.
  - Danach immer in dieser Reihenfolge: Token widerrufen, `core.sock` schließen und löschen, `DELETE /v1/terminals/{id}` (losgelöst vom Request-Context, 10 s, `404` gilt als erledigt), `terminal.ended`.
  - Beim Start des Kerns entfernt er jedes Terminal, das `GET /v1/terminals` meldet (Waisen nach einem Absturz), und schreibt dazu nur eine Log-Zeile.
- **Prüfprotokoll:** Akteur ist das Konto, Ziel `terminal/<tid>`. `terminal.started` hat keine Details. `terminal.ended` hat `reason`, `duration_s`, `bytes_in` und `bytes_out`. Mehr kommt nicht hinein.
- **Abhängigkeit** `github.com/coder/websocket` (ISC, ohne weitere Abhängigkeiten, Freigabe 2026-11-10). Begründung im Commit: RFC 6455 mit Masking, Close-Handshake und Ping selbst zu bauen wäre fehleranfälliger als eine kleine, gepflegte Bibliothek. Sie gehört in die SBOM.
- **Doku:** `docs/supervisor.md` Abschnitt Terminal (Kern-Seite, Restrisiko-Absatz „Verbindlich für 21b“ als erledigt) und `docs/rollen.md`.

## Nicht im Umfang
xterm-Seite und Bedienung (21c). `vos-supervisor`-Befehle und frische Bestätigung innerhalb des Terminals (21d). Kein `vos terminal` in der CLI. WebSocket über HTTP/2 (RFC 8441). Sitzungen mehrerer Kern-Instanzen.

## Akzeptanzkriterien
1. `core.terminal.use` steht im Katalog und in `AdminRights`. `admin` hat das Recht, eine Rolle ohne das Recht bekommt `403 forbidden` (Test).
2. Ein falscher oder fehlender `Origin` und `Sec-Fetch-Site: cross-site` ergeben `403 origin_mismatch`, ohne dass der Supervisor aufgerufen wird. Eine nicht frische Sitzung ergibt `403 reauth_required` (tabellengetriebener Test mit einem Fake-Supervisor über einen Unix-Socket).
3. Eine zweite Verbindung desselben Kontos ergibt `409 terminal_open`. `terminal_limit` des Supervisors wird als `409` durchgereicht (Test).
4. Ende-zu-Ende mit Fake-Supervisor und Fake-Agent (`termframe`):
   - Der Init-Rahmen kommt zuerst und enthält das Token.
   - Eingabe und Resize kommen als Rahmen `0x01`/`0x03` an, Ausgabe kommt als Binärnachricht zurück.
   - Nach dem Ende steht `{"type":"end"}` mit dem Grund im Stream.
   - `DELETE` kommt genau einmal, in jedem Fall, auch ohne Rahmen `0x05` (Test).
5. Mit gekürzten Zeitlimits (Test-Hooks) enden Sitzungen mit `idle`, `max_duration` und `client_gone` (ausbleibender Pong). Eine Sitzung überlebt einen auf 1 s gekürzten `WriteTimeout` und `ReadTimeout` des Servers (Test über `newHandler`).
6. Abmelden, „überall abmelden“, Sperren des Kontos und Entzug der Rolle beenden eine laufende Sitzung binnen 15 s mit `session_ended`, `account_locked` bzw. `right_revoked`. Danach ergibt das Token auf `core.sock` `401` (Test).
7. Über `core.sock` mit Token gilt: `GET /api/v1/members` geht mit den Rechten des Kontos, `Fresh` ist `false`. `POST /api/v1/auth/logout`, `/oidc/…` und das Webui ergeben `403` bzw. `404`. Ein falscher Host und `X-Forwarded-Host` ergeben `403`. Dasselbe Token am normalen Listener ergibt `401`, ein Cookie auf `core.sock` ebenfalls `401` (Test).
8. Prüfprotokoll: genau ein `terminal.started` und ein `terminal.ended` mit genau den Details `reason`, `duration_s`, `bytes_in` und `bytes_out`. Eingaben und Ausgaben stehen weder im Protokoll noch im Log (Test durchsucht beides nach einer Markierung in der Eingabe). Scheitert `terminal.started`, gibt es `500` und kein `POST /v1/terminals`.
9. Beim Start entfernt der Kern alle Terminals, die `GET /v1/terminals` meldet (Test).
10. Integrationstest mit Docker (wird ohne Docker übersprungen, wie `integration_terminal_test.go`): echter Supervisor und Kern, WebSocket-Client, `vos member list` in der Shell gelingt, nach dem Schließen ist der Container weg.
11. `./scripts/check` ist grün. `go.mod` enthält nur `coder/websocket` als neue Abhängigkeit.

## Sicherheit & Datenschutz
- Für den Start braucht es Recht, zweiten Faktor (frisch) und denselben Origin. Im Terminal gelten nur die API-Rechte des Kontos, nie frisch. Damit sind über das Terminal keine Änderungen möglich, die eine frische Bestätigung verlangen, darunter Rollen von Admins, Module und KI.
- Das Token liegt nie in der Datenbank und nie im Log, ist nur über einen einzigen Socket nutzbar, an die Eltern-Sitzung gebunden und wird bei jedem Ende widerrufen. `core.sock` steht für jeden lokalen Prozess offen (`0666`). Er liegt aber in einem Ordner, den nur die Gruppe `vereinos` und der Container erreichen, und taugt ohne Token nichts.
- Ins Prüfprotokoll kommen nur Start, Ende, Dauer, Grund und Byte-Zahlen. Keine neue Datenart, keine neue Löschfrist: Die Einträge folgen der Frist des Prüfprotokolls, personenbezogene Ausgaben verschwinden mit dem tmpfs des Containers.
- Modulgrenzen bleiben: Der Kern spricht nur über den serve-Socket mit dem Supervisor und hält Pfade fest. Module sehen nichts davon.

## Vorbild
Cockpit (`cockpit-ws`): WebSocket hinter Cookie-Sitzung mit strikter Origin-Prüfung, Terminal als schmaler Kanal statt SSH. Kubernetes `exec`: Größenänderung als eigener Nachrichtentyp neben dem Datenstrom. Home Assistant „Terminal & SSH“: Token je Container, nur über die Supervisor-API gültig.

## Später
21c: xterm-Seite unter `/verwaltung` mit Assistent, CSP und browsercheck. 21d: `vos-supervisor`-Befehle und frische Bestätigung im Terminal. Optional `vos terminal` in der CLI. Sitzung übernehmen statt `409 terminal_open`, falls das im Betrieb stört.
