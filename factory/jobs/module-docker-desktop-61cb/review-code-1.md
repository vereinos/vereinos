# Code-Review Runde 1
Prüfungen: ./scripts/check – grün
Zusätzlich selbst nachvollzogen: `GOOS=windows go build ./... && go vet ./core/... ./packaging/...` grün, `GOOS=darwin go vet ./core/...` grün, `-race` für `core/internal/backchannel` und `core/cmd/vos-core` (u. a. `TestTCPConcurrentSync`, `TestBackchannelTCPFollowsInstall`, `TestRelayPortsAssigned`, `TestRelayedPorts`) grün. Die Docker-Integrationstests (Kriterium 11) habe ich wegen des Aufwands für ein vollwertiges Docker-in-Docker-Setup nicht selbst erneut laufen lassen; build.md dokumentiert ihren Erfolg, und sie sind laut Spec ausdrücklich überspringbar.

## Befunde
Keine.

## Anmerkungen (nicht befundwürdig)
- `packaging_test.go` (`TestNoDevelopmentFlags`) prüft zusätzlich auch `--allow-unverified-peer`, was über Kriterium 10 hinausgeht (dort nur `--allow-rootful`, `--dev-relay-*`, `--relay-binary`, `dev_relay_ports` gefordert). Das ist harmlos und sinnvoll, da auch dieses Flag Entwicklung-only ist; nur zur Kenntnis.
- Die Umsetzung ist spürbar umfangreich (12 geänderte Produktionsdateien, ~1500 Zeilen neue Tests), aber bei genauem Lesen deckt jede Zeile ein Akzeptanzkriterium ab; ich sehe keine unnötige Abstraktion oder toten Code. Die Umbenennung/Extraktion von `newServer`/`serverLog`/`limitListener`/`errKind` nach `backchannel/server.go` ist sachlich begründet (beide Implementierungen – Unix-Socket und TCP – brauchen sie, und `tcp.go` hat bewusst kein Build-Tag).

## Geprüfte Punkte
- **Portvergabe im Kern** (`core/cmd/vos-core/backchannel_tcp.go`): kleinstes freies, bindbares Paar; Neuinstallation behält `h`, wenn der Upstream schon im Bereich liegt; kein freies Paar → Fehler vor dem Auftrag (`errNoRelayPort`). Durch `TestRelayPortsAssigned`, `TestRelayPortsSkipBusy`, `TestRelayPortsNoneFreeAndOff` abgedeckt, inkl. Randfall „Hälfte des Paars belegt“ und „Ohne `dev_relay_ports` unverändert“.
- **TCP-Rückweg-Abgleich** (`core/internal/backchannel/tcp.go`): ein Listener je Modul genau auf `127.0.0.1:<port>`, `Addr()` liefert die TCP-Adresse, belegter Port → einmalige Warnung mit Modul-ID/Port, nächster Tick versucht erneut; Allowlist/Bindungsprüfung laufen über den gemeinsamen Guard wie beim Socket (`backchannel_shared_test.go`, läuft laut build.md über Socket und TCP). `-race`-Test (`TestTCPConcurrentSync`) für `Sync` grün.
- **Lebenszyklus im TCP-Modus** (`core/internal/supervisor/ingress.go`, `jobs.go`, `supervisor.go`): `install` legt keinen Ingress-Ordner an; `relayDirOf` erkennt TCP-Relay (kein Mount, ein `ports`-Eintrag) und liefert `""`, `restoreRelays`/`start` starten es ohne Ordner neu; `remove`/`downStub` nennen `vos-relay-<id>` auch ohne `compose.json`; Fremdnetz-Prüfung (`checkOwnership`/`moduleObjects`) schließt `vos-relay-<id>` im TCP-Modus ein. Durch `relaydev_test.go` und die angepassten `lifecycle_test.go`/`names_test.go` abgedeckt.
- **Windows/Darwin-Build**: `relay.go`, `relaydev.go`, `backchannel/tcp.go` tragen bewusst kein Build-Tag; selbst mit `GOOS=windows`/`GOOS=darwin` gebaut bzw. vet-geprüft, grün.
- **Einfachheit**: Umfang passt zur Spec; keine neue Abhängigkeit, Standardbibliothek durchgängig (`net`, `debug/elf`, `archive/tar`). Die Trennung Supervisor (`relaydev.go`) / Kern (`backchannel_tcp.go`) vermeidet, dass Module-Pakete voneinander abhängen.
- **Konventionen**: englische Bezeichner/Kommentare, deutsche Doku, `log/slog`, Zeitlimits bei `net.Dialer`/`http.Server`, keine personenbezogenen Daten in Logs (nur Modul-ID/Port/Fehlerart) – passt zu `CLAUDE.md`.
- **Doku**: `CONTRIBUTING.md` deckt die Schritte aus Kriterium 12 nachvollziehbar in Git-Bash-Syntax ab (inkl. `cygpath -w`, Aufräumschritt); `docs/supervisor.md` neuer Abschnitt „Entwicklung mit Docker Desktop“ mit Compose-Tabelle, Sicherheits-/Grenzenabschnitt und Integrationstest-Beschreibung; `docs/konfiguration.md`, `docs/ingress.md`, `sdk/kern-erreichen.md`, `docs/module-anmeldung.md` konsistent angepasst, Anker stimmen mit der neuen Überschrift überein.

Urteil: OK
