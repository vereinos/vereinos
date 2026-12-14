# Web-Terminal 21e: `start`, `stop` und `backup create` mit Bestätigung je Aktion im Browser

## Ziel
Admins können Module im Web-Terminal bisher nur ansehen (21d). Zum Anhalten, Starten oder Sichern brauchen sie SSH. Danach gehen `vos-supervisor start <id>`, `stop <id>` und `backup create <id>|--all` auch in der Shell. Jede einzelne Aktion bestätigt die Person im Browser neben dem Terminal, mit frischem zweitem Faktor. Das Terminal-Token wird dabei nie frisch (Entscheidungen 2026-11-10, Empfehlung in `factory/jobs/web-terminal-supervisor-c68b/spec.md` unter „Später“).

## Umfang
Keine Migration und keine neue Abhängigkeit. Alle offenen Bestätigungen liegen nur im Speicher des Kerns.
- **Supervisor `serve`** (`core/internal/supervisor/jobs.go`): `POST /v1/jobs` kennt zusätzlich die Aktionen `start`, `stop` und `backup`. `backup` nimmt entweder `module` oder `"all":true`, nie beides; `purge`, `confirm`, Anmeldedaten und `relay_port` ergeben bei diesen Aktionen `400 invalid_request`. `Job` bekommt das Feld `all`. Die Arbeit machen dieselben Funktionen wie im CLI. Sie werden so herausgelöst, dass sie nichts auf stdout schreiben. `backup` läuft nur mit den Standardwerten (Backup-Ordner, Empfänger, `keep-days`), Optionen gibt es keine. Neuer Fehlercode `CodeUpdating`, wenn gerade ein Update läuft. `not_installed` und `locked` gibt es schon. Das Zeitlimit gilt je Auftrag: 15 min, für `backup` mit `all` 60 min. Die Regel „ein Auftrag zur Zeit“ (`409 busy`) bleibt.
- **Kern, Modul-API** (`core/internal/modules`): `POST /api/v1/modules/{id}/start`, `POST /api/v1/modules/{id}/stop` und `POST /api/v1/modules/backups` mit dem Body `{"module":"<id>"}` oder `{"all":true}`. Jeder Endpunkt verlangt `core.modules.manage`. Was weiter passiert, hängt davon ab, wie die Anfrage kommt:
  - **Über `core.sock`** (`auth.TerminalOf(ctx)`, neu exportiert): Ist der Supervisor aus, kommt `503 supervisor_off`. Ist das Modul nicht installiert (Abgleich mit `Supervisor.Modules`), kommt `404 not_installed`, bei `all` entfällt dieser Abgleich. Sonst legt der Kern über die Schnittstelle `Confirmations` (umgesetzt in `terminal.Manager`) eine offene Bestätigung an und antwortet `202 {"confirmation":{"id","action","module","all","expires_at"}}`. Ist schon eine offen, kommt `409 confirmation_pending`.
  - **Mit Browser-Sitzung:** wie bei install/remove. Ohne frische Bestätigung kommt `403 reauth_required`, sonst startet der Auftrag sofort. Das bereitet die Knöpfe in der Modulübersicht vor.
  - **Gemeinsamer Weg für beide:** `h.start`. Der Kern schreibt `module.start_requested`, `stop_requested` bzw. `backup_requested` mit `via: terminal` oder `via: web`, bei Terminal-Aktionen zusätzlich `terminal: <Sitzungs-ID aus terminal.started>` und bei Backups `all`. Die Befehlszeile kommt nie ins Protokoll. Der Eintrag entsteht **vor** dem Supervisor-Aufruf; schlägt er fehl, läuft nichts. Danach folgen wie bisher `module.job_started` und `module.job_finished`. Ziel ist `module/<id>`, bei `all` ist es `modules/all`.
- **Kern, Terminal** (`core/internal/terminal`, neue Datei `confirm.go`):
  - **Speicher:** je Sitzung höchstens eine Bestätigung. Sie hat eine ID aus 128 Bit Zufall (hex), Aktion, Modul oder `all`, die Terminal-ID, `expires_at` (2 min) und einen Zustand: `pending`, `confirmed` (mit `job`), `rejected`, `expired`, `cancelled` oder `failed` (mit `code`). Ist eine Bestätigung abgeschlossen, bleibt sie noch 2 min für die Abfrage stehen. Eine neue Anfrage ersetzt sie. Endet die Sitzung, verfallen alle Bestätigungen.
  - **Nachrichten an den Browser:** Über den bestehenden WebSocket gehen `{"type":"confirm","id","action","module","all","expires_at"}` und beim Abschluss `{"type":"confirm_closed","id","state"}`. Die Schreibzugriffe laufen mit dem Ausgabe-Pump nebenläufig oder geordnet; die Umsetzung prüft das.
  - **`POST /api/v1/terminal/confirmations/{id}`** (Body `{"action","module","all"}`) bestätigt. Prüfreihenfolge:
    1. Origin und `Sec-Fetch-Site` wie `sameOrigin`, sonst `403 origin_mismatch`.
    2. Cookie-Sitzung, sonst `401`.
    3. `core.terminal.use` **und** `core.modules.manage`, sonst `403 forbidden`.
    4. Die Bestätigung gehört zu einem Terminal, das genau diese Sitzung (`s.parent`) geöffnet hat, sonst `404 not_found`.
    5. Frische Bestätigung, sonst `403 reauth_required`.
    6. Body ungleich der gespeicherten Aktion: `409 confirmation_mismatch`.
    7. Abgelaufen: `410 confirmation_expired`. Nicht mehr `pending`: `409 confirmation_closed`.

    Danach wechselt die Bestätigung atomar auf `confirmed`. Erst dann führt der Kern über einen Rückruf genau die gespeicherte Aktion aus (`h.start` mit dem Konto der Sitzung) und antwortet `202 {"job":{…}}`. Lehnt der Supervisor ab (busy oder nicht erreichbar), wird die Bestätigung `failed` mit Code und die Antwort lautet `409 busy` bzw. `503`.
  - **`DELETE …/{id}`** lehnt ab (Zustand `rejected`). Es gelten dieselben Prüfungen außer der Frische.
  - **`GET …/{id}`** und **`DELETE …/{id}`** sind nur über `core.sock` und nur für die eigene Terminal-ID erreichbar, sonst `404`. `GET` liefert den Zustand, `DELETE` setzt `cancelled`. `terminalPath` lässt genau diese zwei Methoden auf diesem Pfad durch, nichts sonst unter `/api/v1/terminal`.
- **`vos-supervisor`** (`core/cmd/vos/supervisor.go`): `start <id>`, `stop <id>` und `backup create <id>|--all` (jeweils ohne weitere Optionen außer `--url`). Ablauf:
  1. Der Befehl schickt die Anfrage.
  2. Er gibt „Bitte im Browser neben dem Terminal bestätigen (bis HH:MM UTC) …“ aus (englisch).
  3. Er fragt den Zustand jede Sekunde ab. Nach `confirmed` fragt er `GET /api/v1/modules/jobs` ab, bis der Auftrag endet (höchstens Zeitlimit + 1 min).
  4. Er gibt das Ergebnis aus: Exit 0 bei Erfolg, Exit 1 bei `rejected`, `expired`, `failed` oder fehlgeschlagenem Auftrag, jeweils mit einer verständlichen Meldung je Code.

  Bei Ctrl-C vor der Bestätigung schickt der Befehl `DELETE` und beendet sich mit Exit 130. Danach hört er nur auf zu warten, mit dem Hinweis „job continues“. Ist eine Bestätigung offen, kommt der Hinweis darauf mit Exit 1. `supervisorNotYet` entfällt, Hilfe und `docs/cli.md` werden angepasst.
- **Oberfläche** (`web/app/src/pages/admin-terminal.tsx`, `lib/terminal.ts`, neue Komponente `terminal-confirm-dialog.tsx`): `parseConfirm` und `parseConfirmClosed` sind streng. Unbekannte oder fehlerhafte Nachrichten ignoriert die Seite und beendet das Terminal nicht. Der Dialog nutzt den bestehenden `Dialog` und `useReauth`.
- **Doku:** `docs/supervisor.md` (Abschnitt „Supervisor-Befehle in der Shell“, neue Auftragsarten, Bestätigungsablauf, Restrisiken) und `docs/cli.md`.

## Nicht im Umfang
Knöpfe Start/Stop/Backup in der Modulübersicht. `backup create` mit Optionen (`--out-dir`, `--keep-days`, `--recipients`). Backups des Kerns. `install`, `update`, `remove`, `restore` und `logs` im Terminal. Bestätigung per TOTP-Code in der Shell. Mehrere Bestätigungen gleichzeitig.

## Akzeptanzkriterien
1. Tabellentest `POST /v1/jobs`: Die neuen Aktionen werden geprüft: `backup` mit Modul und `all` zugleich, ohne beides, `purge` bei `stop` und eine ungültige ID ergeben `400`. Ein laufender Auftrag ergibt `409 busy`. Eine Fake-Docker-Umgebung prüft die Codes `not_installed`, `updating` und `locked`. `backup` mit `all` hat ein Zeitlimit von 60 min, die anderen Aufträge 15 min. Auf stdout landet nichts.
2. Handler-Test für die Modul-Endpunkte:
   - ohne `core.modules.manage`: `403`;
   - Browser nicht frisch: `403 reauth_required`;
   - Browser frisch: `202` mit Job und der Reihenfolge `*_requested` (`via: web`) vor `StartJob`;
   - Protokollfehler: kein `StartJob`;
   - über `core.sock`: `202` mit Bestätigung und **kein** `StartJob`, auch nicht bei frischer Elternsitzung;
   - zweite Anfrage: `409 confirmation_pending`;
   - unbekanntes Modul: `404 not_installed`.
3. Test `terminal/confirm`, einmal für jede Ablehnung aus der Prüfreihenfolge im Umfang (falscher Origin, fremde Sitzung desselben Kontos → `404`, fehlendes Recht, nicht frisch, geänderter Body, abgelaufen per Fake-Uhr). Zwei parallele POSTs führen genau **eine** Aktion aus; der zweite bekommt `409 confirmation_closed`. Ein POST nach `DELETE` ergibt `409`. Endet das Terminal, ist die Bestätigung `cancelled` und es entsteht kein Auftrag. Der Protokolleintrag hat `via: terminal`, die Terminal-ID und keine Befehlszeile.
4. Test `CoreSockHandler`/`terminalPath`: Über `core.sock` sind `GET` und `DELETE` auf `/api/v1/terminal/confirmations/{id}` erreichbar, `POST` ergibt `404`, eine fremde Terminal-ID ergibt `404`. Der Terminal-Token gilt am TCP-Port weiter nicht.
5. WebSocket-Test: Nach der Anfrage kommt `confirm` mit genau Aktion und Modul an, nach dem Abschluss `confirm_closed`. Ausgabe und Bestätigung kommen sich nicht in die Quere (`-race`).
6. Test in `core/cmd/vos` gegen einen Testserver: `stop x` durchläuft pending → confirmed → Job erfolgreich mit Exit 0. `rejected`, `expired` und ein Job mit Code `not_installed` enden mit Exit 1 und Meldung. `backup create` ohne Argument, mit `x --all`, mit `--out-dir d x` oder mit `--keep-days 3 x` ergibt Exit 2, ohne Anfrage. Ein abgebrochener Kontext schickt `DELETE`.
7. vitest: Für die Parser gibt es gültige, kaputte und fremde Nachrichten. Der Dialog zeigt Aktion und Modul. „Bestätigen“ schickt den POST mit passendem Body; bei `reauth_required` öffnet sich der Reauth-Dialog, danach wird einmal wiederholt. Während der Anfrage ist der Knopf deaktiviert. „Ablehnen“ und Escape schicken `DELETE`. `confirm_closed` schließt den Dialog; danach liegt der Fokus wieder im Terminal. Fehlertexte gibt es für `410` und `409`.
8. e2e `web/e2e/flows/core/terminal.spec.ts`: `routeWebSocket` schickt `confirm`, der Dialog erscheint. axe findet nichts, bei 360 px, hell und dunkel. Bestätigen trifft die gemockte Route. `./scripts/browsercheck --core` ist grün.
9. `./scripts/check` ist grün; die i18n-Schlüssel gibt es in de und en.

## Sicherheit & Datenschutz
- Die Shell kann nur **anfragen**. Ausführen kann nur die öffnende Browser-Sitzung mit frischem Faktor; das Terminal-Token bekommt nie `Fresh`. Weil die Bestätigung an ID, Aktion, Modul, Terminal und Sitzung gebunden ist, kann sie nicht gegen eine andere Aktion getauscht werden. Sie gilt nur einmal und 2 min. Weil je Terminal nur eine offen sein kann, lässt sich der Browser nicht mit Dialogen überfluten.
- Rechte: Die Anfrage braucht `core.modules.manage` (Token), die Bestätigung `core.terminal.use` und `core.modules.manage` (Sitzung).
- Protokoll: `*_requested` mit `via` und der Terminal-Sitzungs-ID, keine Befehlszeile. Abgelehnte oder abgelaufene Anfragen werden nicht protokolliert, es ist ja nichts passiert. Logs enthalten nur IDs und Codes.
- Personenbezogene Daten kommen nicht neu hinzu. Bestätigungen liegen nur im Speicher und sind höchstens 4 min alt; ein Neustart des Kerns löscht sie.

## Bedienung
Das ist ein Bestätigungsdialog, kein Assistent. Er hat deshalb „Bestätigen“ und „Ablehnen“ statt „Später“/„Jetzt nicht“. `role="alertdialog"`, Titel „Im Terminal angefordert“, Text z. B. „Modul imkerei anhalten“ / „Alle Module sichern“ und die Gültigkeit „bis 14:32“, ohne laufenden Countdown. Der Fokus liegt zuerst auf „Ablehnen“. Nach dem Schließen geht der Fokus zurück ins Terminal. Ergebnisse und Fehler stehen in einer `aria-live`-Region. Alle Texte gehen über i18n (de + en), Farben kommen aus den Material-3-Tokens.

## Vorbild
polkit/`pkexec` und die Rechteabfrage von Cockpit: Ein Programm fragt an, eine getrennte, vertrauenswürdige Oberfläche zeigt genau diese Aktion und bestätigt sie einmalig. Home Assistant (`ha`-CLI): Auch ändernde Befehle gehen über die API mit Rechteprüfung und nie direkt an Docker.

## Später
Knöpfe Start/Stop/Backup in der Modulübersicht über die neuen Endpunkte (Browser-Weg ist gebaut). Optionen für `backup create`. `update` im Terminal mit demselben Bestätigungsweg.
