# Kern: Konfiguration absichern (Dateibesitzer, Hinweis auf Netz-Erreichbarkeit)

## Ziel
Ein Vereins-Admin, der `vos-core` auf einem Debian-Server betreibt, soll sich darauf verlassen können, dass nur `root` oder der Dienstbenutzer die Konfiguration bestimmt. Fremde lokale Benutzer dürfen also z. B. nicht `addr` oder `data_dir` umbiegen. Lauscht der Kern absichtlich im Netz, ist das erlaubt. Der Kern sagt dann aber beim Start deutlich, dass die Absicherung beim Admin liegt. Die Doku erklärt beides und sagt auch, wo man Meldungen im Dienstbetrieb findet.

## Umfang
- `core/internal/config/`: Besitzerprüfung in `readFile`, direkt nach der bestehenden `o+w`-Prüfung und am selben geöffneten Handle (`f.Stat()`, kein zweites `os.Stat`, also kein TOCTOU).
  - Erlaubt sind die UID `0` und die effektive UID des Prozesses (`os.Geteuid`). Annahme: Es zählt die effektive UID. Die Gruppe wird nicht geprüft.
  - Plattformcode über Build-Tags, z. B. `owner_unix.go` (`//go:build !windows`, liest `info.Sys().(*syscall.Stat_t).Uid`) und `owner_windows.go` (keine Prüfung). Linux und macOS werden geprüft, Windows nicht.
  - Für Tests: `var geteuid = os.Geteuid` als Paketvariable und eine reine Funktion `checkOwner(fileUID, euid int) error`.
  - Fehlermeldung (Englisch, wie die übrigen) mit Pfad, Besitzer-UID und Behebung, Muster: `config file /etc/vereinos/core.json: owned by uid 1001, must be owned by root or the user running vos-core (uid 998), fix with chown`. Der Fehler wird wie die anderen Dateifehler gesammelt (`errors.Join`) und führt zu Exit-Code 2.
- `core/internal/config/`: neue Methode `func (c Config) LoopbackOnly() bool`. Wahr ist sie, wenn der Host aus `addr` eine Loopback-IP ist (`net.ParseIP(host).IsLoopback()`, also auch `127.x.x.x` und `::1`) oder `localhost` lautet. Falsch ist sie bei leerem Host, `0.0.0.0`, `::`, jeder anderen IP und jedem anderen Hostnamen. Hostnamen werden nicht aufgelöst, im Zweifel wird also gewarnt.
- `core/cmd/vos-core/main.go`: Nur eine zusätzliche Stelle direkt nach dem Log `vos-core configuration`: Ist `!cfg.LoopbackOnly()`, folgt ein `slog.Warn` mit `addr`. Sinngemäßer Text: `vos-core is reachable from the network on <addr>; securing it (TLS via reverse proxy, firewall, access restrictions) is the administrator's responsibility`. Es gibt keinen neuen Schalter, keine neue Variable und keine Bestätigung. Der Start läuft normal weiter. Annahme: Ein Log auf Englisch reicht, das Deutsche steht in der Doku. Die Änderung bleibt bewusst klein, weil `web-grundgeruest` parallel an `main.go` arbeiten könnte.
- `core/internal/config/config.go`, `Validate`: Die Meldung `is not host:port` bekommt ein Beispiel: `is not host:port, e.g. 127.0.0.1:8300` (UX-Befund 2 des Vorgängers). Bestehende Tests und `docs/konfiguration.md` werden angepasst.
- `docs/konfiguration.md`, Ergänzungen (auf Deutsch):
  1. Abschnitt „Erreichbarkeit im Netz“: `addr` wie `:8300` oder `0.0.0.0:8300` (bzw. eine Netz-IP) macht den Kern im Netz erreichbar. Das ist erlaubt, ist aber die bewusste Entscheidung des Admins, und die Absicherung liegt dann bei ihm. Kurze Empfehlung: Kern auf `127.0.0.1` lassen und einen Reverse-Proxy mit TLS davorsetzen (z. B. Caddy oder nginx). Ist das nicht möglich, den Port per Firewall auf bekannte Netze beschränken. Den Kern nie ohne TLS ins Internet stellen. Die Warnzeile aus dem Log wird zitiert.
  2. Konfigurationsdatei: Sie muss `root` oder dem Benutzer gehören, unter dem `vos-core` läuft (nicht unter Windows). Die neue Fehlermeldung wird zitiert. Die Datei gehört nicht in allgemein schreibbare Verzeichnisse wie `/tmp`, auch nicht über `VOS_CONFIG`. Empfohlen bleibt `/etc/vereinos/core.json`, Besitzer `root`, Modus `0644`.
  3. Unbekannte `VOS_*`-Variablen: Die Warnzeile wird wörtlich zitiert (`unknown VOS_ environment variables, not used by vos-core` mit Feld `names`), mit Beispiel `VOS_ADRR` (UX-Befund 3).
  4. Kurzer Hinweis „Wo landen die Meldungen?“: Alle Meldungen gehen nach stderr. Im Terminal sieht man sie direkt, als systemd-Dienst stehen sie im Journal (`journalctl -u <dienst>`). Die Dienst-Einrichtung folgt mit dem Supervisor bzw. dem Debian-Paket. Exit-Code 2 heißt „Konfiguration korrigieren, Neustart ist zwecklos“ (Hinweis für Dienst-Manager, z. B. `RestartPreventExitStatus=2`).

## Nicht im Umfang
- Prüfung des Elternverzeichnisses der Datei und der Gruppen-Schreibrechte (`g+w`).
- Prüfung von Existenz, Besitzer und Rechten von `data_dir` (gehört zu `kern-speicher`).
- Jede technische Hürde für Netz-Erreichbarkeit: kein Opt-in-Schalter, keine Bestätigung, keine TLS-Pflicht, keine Ablehnung.
- systemd-Unit, Debian-Paket, Supervisor.
- Dateien von `kern-speicher` und `web-grundgeruest`: `core/internal/store`, `core/internal/server`, `core/internal/webui`, `web/`, `go.mod`, `scripts/check`, `CLAUDE.md`.

## Akzeptanzkriterien
1. Tabellentest `checkOwner`: Datei-UID 0 ist bei beliebiger euid erlaubt. Datei-UID gleich euid ist erlaubt. Eine fremde UID wird mit einem Fehler abgelehnt, der beide UIDs und `chown` nennt.
2. Integrationstest über `Load` (nicht unter Windows; `t.Skip`, wenn als root ausgeführt): Gehört die temporäre Datei dem Testbenutzer und ist `geteuid` auf eine andere UID gesetzt, liefert `Load` einen Fehler mit Pfad und „owned by uid“. Mit echter euid läuft der Test ohne Fehler durch.
3. Die Besitzerprüfung erfolgt am geöffneten Handle (Code-Review: kein `os.Stat`/`os.Lstat` auf den Pfad). Ein Besitzerfehler erscheint zusammen mit anderen Fehlern, z. B. einer ungültigen `VOS_LOG_LEVEL` (Test analog zu `TestLoadReportsFileAndEnvErrorsTogether`).
4. Die Besitzerprüfung wird unter Windows kompiliert, aber nicht ausgeführt: `GOOS=windows go vet ./core/...` ist grün.
5. Tabellentest `LoopbackOnly`: wahr für `127.0.0.1:8300`, `127.0.0.2:8300`, `[::1]:8300`, `localhost:8300`; falsch für `:8300`, `0.0.0.0:8300`, `[::]:8300`, `[geschwärzt]:8300`, `vereinos.example:8300`.
6. Konkreter Ablauf: `VOS_ADDR=0.0.0.0:8300 vos-core` startet normal, `/vos/health` antwortet, im Log steht eine WARN-Zeile mit `addr=0.0.0.0:8300` und dem Hinweis auf die Verantwortung des Admins. Mit dem Standard-`addr` gibt es diese Zeile nicht.
7. `addr: "8300" is not host:port, e.g. 127.0.0.1:8300 (from VOS_ADDR)`: Bestehende Tests sind angepasst und grün.
8. `docs/konfiguration.md` enthält die vier unter Umfang genannten Ergänzungen. Die Beispiele (Fehlerzeilen, Warnzeilen) stimmen wörtlich mit dem Code überein.
9. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Fail-closed bleibt erhalten: Bei falschem Besitzer startet der Server nicht (Exit 2).
- Die Warnung zur Netz-Erreichbarkeit loggt nur `addr` und keine weiteren Werte. Personenbezogene Daten gibt es in der Konfiguration nicht.
- Der sichere Standard bleibt `127.0.0.1:8300`. Netz-Erreichbarkeit ist erlaubt, wird aber sichtbar gemacht und dokumentiert (Entscheidung des Projektverantwortlichen).
- Modulgrenzen bleiben unberührt, das Paket liegt unter `core/internal/`. Es gibt keine neuen Abhängigkeiten, nur die Standardbibliothek (`syscall`).

## Vorbild
OpenSSH (`StrictModes`) und Postfix/sudo lehnen Konfigurationsdateien ab, die einem fremden Benutzer gehören. Davon übernehmen wir die Regel „root oder eigener Benutzer“, mit klarer Meldung. Home Assistant und Grafana lauschen auf Wunsch im Netz und verweisen für TLS auf einen Reverse-Proxy. Davon übernehmen wir die Empfehlung in der Doku.

## Später
- Prüfung des Elternverzeichnisses (nicht gemeinsam schreibbar, Besitzer root/Dienstbenutzer), ggf. `g+w`.
- `os/exec`-Test für `main` (Exit-Code 2, stderr-Inhalt, Warnzeile; Code-Review-Befund 1).
- `journalctl`-Hinweis und `RestartPreventExitStatus=2` in der echten systemd-Unit (Supervisor/Debian-Paket).
