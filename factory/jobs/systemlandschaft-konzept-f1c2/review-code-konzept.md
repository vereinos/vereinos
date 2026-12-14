# Code-Review Konzept (systemlandschaft-konzept-f1c2)

Geprüft: `konzept.md`, `spec.md` (Job 1) gegen den tatsächlichen Code in `/home/[geschwärzt]/vereinos` (main, Commit 791b69a). Kein `./scripts/check` nötig, da kein Code geändert wurde (Konzept-Job).

## Befunde

1. [hoch] `konzept.md:67, 258` (E3) – Die Behauptung „`vos-upgrade` (root, schon heute mit Signaturprüfung) mit `dpkg-deb -x`“ stimmt nicht mit dem Code überein. `core/cmd/vos-upgrade/run.go:338,376,811` installiert heute über `apt-get install` (voll in die dpkg-Datenbank), mit fest verdrahtetem `coreUnit = "vos-core"` (`run.go:59`) und fest verdrahteten Pfaden `/usr/bin/vos-core`, `/usr/bin/dpkg`, `/usr/bin/apt-get` (`core/cmd/vos-upgrade/exec.go:13-18`). Es gibt keinen `dpkg-deb -x`-Pfad, keine Parametrisierung auf eine zweite Instanz/Zielverzeichnis, keinen zweiten Unit-Namen. Für Job 9c reicht „Wiederverwendung“ nicht – das ist ein eigener, nicht trivialer Umbau (neuer Installationsmodus ohne apt, parametrisierter Unit-Name, eigene Gesundheitsprüfung gegen `127.0.0.1:8443` statt gegen den Produktions-Port). → Abschnitt 3.2/11 und E3 präzisieren: „ein neues Werkzeug/ein neuer Modus von `vos-upgrade`“ statt „schon heute“; Jobgröße 9c entsprechend neu schätzen.

2. [mittel] `konzept.md:258` (E2) – SNI-Weiterleitung im Kern ist mit der bestehenden Architektur grundsätzlich machbar: `core/cmd/vos-core/main.go:479-497` übergibt den rohen `net.Listener` direkt an `httpsSrv.ServeTLS`, `certs.Manager.GetCertificate` entscheidet nur anhand `ClientHelloInfo.ServerName` (`core/internal/certs/certs.go:568-578`). Ein vorgeschalteter Listener, der das Client-Hello peekt und für `test.<domain>`-Hosts die Rohbytes nach `127.0.0.1:8443` durchschleift, passt ins Bild. Die Schätzung „~200 Zeilen“ ist aber optimistisch: zu berücksichtigen sind TLS-Record-Fragmentierung (Client-Hello kann über mehrere TCP-Segmente/TLS-Records kommen), ein Zeitlimit beim Peek (sonst Slow-Loris über offene Sockets, die nie ein vollständiges Client-Hello schicken – Stabilitäts-Leitplanke), und sauberes bidirektionales Schließen beim Splicen. Sollte in Job 9b als eigener Umfang mit Zeitlimit-Test und Fuzz/Grenzfall-Tests (fragmentiertes Hello, zu große Hello-Nachricht) stehen, nicht nur als Konfigurationsdetail.

3. [niedrig] `konzept.md:54,67` – Template-Units (`vos-core@test`, `%i`) sind mit dem heutigen Paket plausibel, aber nicht „nebenbei“: `packaging/systemd/vos-core.service` hat heute `User=vereinos`, `Group=vereinos`, `StateDirectory=vereinos` fest (kein `%i`), ebenso die übrigen sieben Units. `core/internal/config/config.go:27` (`VOS_CONFIG`) und die konfigurierbaren Schlüssel `data_dir`/`supervisor_socket` (`core/internal/config/edit.go:39-52`) machen eine zweite Instanz technisch möglich, aber alle acht Unit-Dateien plus `packaging/maintscripts/*` (Benutzeranlage, `sysusers.conf`) müssen für Templates umgeschrieben und gegen `packaging/check-units`/`packaging_test.go` neu geprüft werden. Sollte in Job 9a als konkrete Dateiliste statt als Fließtext stehen (Umfang wirkt sonst kleiner, als er ist).

4. [niedrig] `spec.md:16` – `GET /api/v1/auth/status` existiert bereits (`core/internal/auth/http.go:37,119-154`) und ist öffentlich erreichbar, aber der Handler kennt heute keine `landscape_role` (kein Zugriff auf `config.Config`). Die Spec nennt kein konkretes Wiring-Ziel (z. B. `auth.Options`/`core/cmd/vos-core/main.go`), über das die Rolle in den Handler gelangt. Kleine Lücke, aber für „baufertig“ sollte die Spec die Durchleitung benennen, sonst muss der Bauer das selbst entwerfen.

5. [niedrig] `spec.md:9` – Die Regel „`http://` nur für `localhost`/`127.0.0.1` wie bei `public_url`“ verweist korrekt auf ein bestehendes Muster (`core/internal/config/config.go` validiert `public_url` mit `tls acme` ähnlich, s. `config.go:541-567`), aber die genaue Helferfunktion für diese Lockerung bei `public_url` selbst (ohne ACME) ist nicht klar benannt; der Bauer muss prüfen, ob es eine wiederverwendbare Prüf-Funktion gibt oder ob `landscape_peer_url` eine eigene braucht. Kein Blocker, nur ein Hinweis für Runde 1.

## Einschätzung der referenzierten Bausteine (Job 1)

Folgendes stimmt mit dem Code überein und ist tragfähig:
- `standConfigKeys`, `standURLKeys`, `standConfig()` in `core/cmd/vos-core/stand_wiring.go:23-70`; `TestStandConfigKeys` in `core/cmd/vos-core/stand_wiring_test.go:26-47` erzwingt genau das in der Spec beschriebene Verhalten (neuer Schlüssel muss eingetragen werden).
- Die erwartete Plan-Meldung `note: config.<key>: instance value; not transported` ist exakt das heutige Format (`core/cmd/vos/stand.go:417`, Testbeleg `core/cmd/vos/stand_test.go:305`).
- `config.Keys()`/`editKeys` (`core/internal/config/edit.go:36-56`) und `Config.Validate()` (`config.go:453ff`, Exit-Code-2-Konvention über `RestartPreventExitStatus=2` in `vos-core.service`) sind das richtige Muster für zwei neue String-Schlüssel mit Validierung und `vos-core config get|set`.
- `core/internal/topbar` (additive Felder in `topbar.v1.json`, bestehendes Muster mit `admin`-Objekt als Vorbild) und `web/topbar` (inkl. `no-fixed-colors.test.ts`, das bereits existiert) passen zur Spec.
- Rechtekatalog-Muster (`access.AIManage`, `access.MCPUse` in `core/internal/access/access.go`) passt zu `core.landscape.switch`.
- `scripts/i18ncheck` prüft bereits exakt die fünf in der Spec genannten Ordner (`scripts/check:32`), `web/app/src/pages/{home,invite,recover,setup}.tsx` sind die vier genannten Seiten.

Jobschnitt und Reihenfolge in Abschnitt 14 sind sinnvoll (Job 1 ohne Kopplung ist tatsächlich eigenständig lauffähig, wie die Spec es eingrenzt). Der oben genannte hohe Befund betrifft nicht Job 1 selbst, sondern die Tragfähigkeit der Konzept-Aussagen zu späteren Jobs (3.2/9c, E3) und sollte vor deren Spezifikation korrigiert werden.

## Spec Job 1 – baufertig?

Ja, mit den kleinen Lücken aus Befund 4 und 5 (Durchleitung der Rolle in den `auth/status`-Handler, Wiederverwendbarkeit der `http://`-Lockerungslogik). Pfade, Dateien, Namen und Prüfkriterien sind überwiegend konkret und mit dem Code deckungsgleich; `./scripts/check` grün und „# skipped 0“ sind mit den genannten Tests (Tabellentest config, `TestStandConfigKeys`, Go-Tests topbar/auth-status, Vitest topbar/app, `no-fixed-colors`, `i18ncheck`, `browsercheck --core`) erreichbar, ohne dass neue, heute fehlende Infrastruktur nötig ist.

Urteil: ÄNDERUNGEN
