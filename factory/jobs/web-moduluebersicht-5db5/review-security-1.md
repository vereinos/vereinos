# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Supervisor-Socket (`core/internal/supervisor/serve.go`, `socket_unix.go`): nur `net.Listen("unix", …)`, kein TCP. Elternordner per `Lstat`: kein Symlink, Verzeichnis, eigener Benutzer, `perm&0o022 == 0`; er wird nicht angelegt. Weil nur der Supervisor-Benutzer im Ordner schreiben darf, ist der Ablauf `Lstat` → Dial-Probe → `Remove` ohne Race. Eine normale Datei bleibt liegen (Exit 2). Ein Socket, an dem noch jemand lauscht, bleibt ebenfalls (Exit 2). Nur ein toter Socket wird ersetzt. Erzeugt wird der Socket unter Umask `0177`, danach folgen `Lchown(-1, gid)` und `Chmod 0660`. Es gibt also kein Zeitfenster, in dem andere Zugriff hätten. Scheitert `chown`, endet der Befehl mit Exit 2. Beim Beenden wird der Socket nur gelöscht, wenn der Pfad noch ein Socket ist.
- Numerische Gruppen-ID: `strconv.ParseUint(…, 10, 31)` lässt keine negativen Werte und keinen Überlauf zu. Für Namen wird `os/user` genutzt, für Nicht-Zahlen-GIDs gibt es eine Fehlermeldung. Unter Windows bricht `--socket-group` ab, und es gibt nur die Pfadprüfung, wie in der Spec erlaubt.
- Endpunkt: Der Pfad muss genau stimmen, und `RawPath` muss leer sein. `..` und `%2e%2e` ergeben 404, andere Methoden 405. Der Server hat `ReadHeaderTimeout`/`ReadTimeout` 5 s, `WriteTimeout` 15 s und `MaxHeaderBytes` 8 KiB. Fehler werden als JSON-Code ohne Interna geliefert. Cache 10 s, Mutex: Docker wird nie parallel gefragt. Eine Sammlung läuft höchstens 12 s und kann vom Client nicht abgebrochen werden. Die Sperrdatei wird nicht genommen, es wird nur gelesen.
- Ausgabe des Supervisors: ID, Name, Version, Digest, Datum, Zustände und Zahlen. Logs, Umgebungsvariablen, Pfade der Zugangsdaten und Compose-Inhalte gibt er nicht heraus. Die Grenzen werden aus der gespeicherten `compose.json` nur als `mem_limit`/`cpus` gelesen.
- Module erreichen den Socket nicht: Compose nutzt benannte Volumes. Secrets und Configs sind einzelne Dateien, es gibt kein Host-Netz.
- Docker-Stats: Aufruf über `exec` ohne Shell, die Containernamen stehen nach `--`, Zeitlimit 10 s. Der Parser fängt JSON-Fehler, `--`, NaN, Inf, negative Werte und Überläufe ab (`> 1<<62` → `nil`) und stürzt nicht ab. Tabellentests liegen vor.
- Trennung Kern/Docker: `core/internal/modules` und `modules_wiring.go` importieren weder `internal/supervisor` noch `os/exec`, und sie rufen Docker nicht auf. `imports_test.go` ist grün.
- Kern-Client (`core/internal/modules/client.go`): eigener Transport, der nur zum Socket wählt, `Proxy: nil`, keine Weiterleitungen. Zeitlimit insgesamt 3 s (Kontext, `Client.Timeout`, `ResponseHeaderTimeout`). Kopfzeilen höchstens 16 KiB, Antwort höchstens 256 KiB (`LimitReader` +1). Jeder Eintrag wird einzeln geprüft: `manifest.ValidID`, Kalenderversion, Namen (höchstens 8, `[a-z]{2}`, höchstens 100 Zeichen, keine Steuerzeichen), feste Zustandslisten, Zahlen ≥ 0 und begrenzt, keine Duplikate. Ins Log kommen nur eine gültige ID und die Art des Problems.
- Handler `GET /api/v1/modules`: Die Rechteprüfung (`access.SystemRead`) läuft auf dem Server, bevor der Supervisor gefragt wird. Ohne Sitzung 401, ohne Recht 403, POST 405. Dazu `Cache-Control: no-store` und Security-Header über `server.NewHandler`. Ein Fehler des Supervisors führt nur zu `"unavailable"`, nie zu 5xx. `url` stammt aus dem Kern (Ingress), nicht vom Supervisor.
- `Proxy.Disturbed` liest die Modul-Map nur (sie ist nach `New` unveränderlich), der Breaker-Zustand steht unter Mutex.
- Konfiguration `supervisor_socket`: absoluter, sauberer Pfad mit höchstens 103 Byte, Standard leer.
- Oberfläche: Route und Kachel hinter `RequireRight [core.system.read]`. Es gibt kein `dangerouslySetInnerHTML`. Links gibt es nur für `http(s)` (über `new URL`), mit `target="_blank" rel="noopener noreferrer"`.
- DSGVO: keine Daten von Mitgliedern, nichts wird gespeichert, also keine Löschfrist nötig. In den Logs stehen nur Modul-ID, Socket-Pfad und Fehlerart.
- Lieferkette: keine neue Abhängigkeit (`go.mod`/`package.json` unverändert), keine Migration.
- Tests: `go test` für `supervisor`, `modules`, `config`, `ingress` und `cmd/vos-core` ist grün (Docker-Image).
- Nicht als Befund gewertet: Der Supervisor-Server begrenzt die Zahl gleichzeitiger Verbindungen nicht. Ausnutzen könnte das nur ein Prozess mit Gruppenrecht auf den Socket (der Kern). Treffen würde es nur den lesenden `serve`-Prozess; der Rest des Systems bliebe unberührt.

Urteil: OK
