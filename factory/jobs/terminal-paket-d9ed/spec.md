# Admin-Terminal im Debian-Paket: Gruppe des Terminal-Ordners (Codeberg #46)

## Ziel
Im Paket 2026.11.0 startet das Admin-Terminal nie: vos-core kann `core.sock` nicht anlegen (`bind: permission denied`). Admins haben damit kein Web-Terminal. Danach bekommt `<run>/terminal/<tid>/` die Gruppe `vereinos`, vos-core legt `core.sock` an, und eine Paket-Prüfung fängt das künftig ab.

## Umfang
**Ursache (auf der Test-VM bestätigt, `POST /v1/terminals` direkt am Supervisor-Socket):**
`/run/vereinos-supervisor` ist `2750 vereinos-supervisor:vereinos`. `ensureIngressDir` (core/internal/supervisor/ingress.go) legt `terminal/` per `Mkdir` an (erbt Gruppe und setgid), ruft dann aber **immer** `os.Chmod(terminal, 0750)` auf – das löscht das setgid-Bit (Modus ohne `S_ISGID`; setzen darf der Supervisor es wegen `RestrictSUIDSGID=` nicht). Ergebnis auf der VM: `terminal/` = `drwxr-x--- vereinos-supervisor:vereinos`. Jeder `<tid>/` bekommt deshalb die primäre Gruppe des Supervisors: beobachtet `drwx-wx--t 1731 vereinos-supervisor:vereinos-supervisor`. Nach `waitReady` setzt `create` `terminalReadyMode` (`01731`); vos-core ist für den Ordner „andere“ und hat nur `x` → `bind` scheitert (auf der VM als `vereinos` nachgestellt: `EACCES`). Bei `ingress/<id>/` fällt das nicht auf, weil `01733` auch „anderen“ Schreibrecht gibt (docs/supervisor.md beschreibt das schon). Rootless Docker/subuid ist **nicht** die Ursache: `pty.sock` entsteht, der Supervisor meldet „terminal started“.

**Fix:**
1. `packaging/tmpfiles.conf`: zwei Zeilen
   `d /run/vereinos-supervisor/terminal 2750 vereinos-supervisor vereinos -` und dasselbe für `.../ingress`. `postinst` ruft schon `systemd-tmpfiles --create vereinos.conf` auf; `d` passt Modus und Besitzer eines vorhandenen Ordners an, ein Update repariert also ohne Neustart.
2. `ensureIngressDir`: den Elternordner nur dann chmodden, wenn `fi.Mode().Perm() != ingressDirMode` (z. B. `0700` nach `Mkdir` mit `UMask=0077`). Ein vorhandener `2750`-Ordner behält damit sein setgid-Bit. Kommentar entsprechend anpassen.
3. Schutz in `terminalManager.create` (nach `ensureIngressDir`, vor `docker run`): Die Gruppe von `<tid>/` muss gleich der Gruppe von `<root>` sein. Sonst `errTerminalUnavailable` mit einer Meldung wie „terminal directory has group X, not the group Y of <root>; <root> needs the setgid bit (systemd-tmpfiles --create vereinos.conf)“. Die Unix-Prüfung kommt in `socket_unix.go`, in `socket_other.go` steht ein No-op. Ohne Paket (Entwicklung, ein Benutzer) sind beide Gruppen gleich, es ändert sich nichts.
4. Doku: `docs/terminal.md` (Abschnitt Mount/Modi: `terminal/` `2750` aus tmpfiles, `<tid>/` erbt die Gruppe `vereinos`), `docs/supervisor.md` (Absatz „Ordner“: `ingress/` kommt im Paket aus tmpfiles mit setgid, `<id>/` hat dann die Gruppe `vereinos`).
5. `docs/abnahme-debian-vm.md`, Schritt 7, neuer Punkt: `/verwaltung/terminal` öffnen, `vos status` eingeben, Ausgabe erscheint. Dazu `sudo stat -c '%A %U:%G' /run/vereinos-supervisor/terminal /run/vereinos-supervisor/ingress` → beide `drwxr-s--- vereinos-supervisor:vereinos`.

## Nicht im Umfang
- Kein vorübergehendes `syscall.Umask` beim Anlegen des Elternordners (das wäre prozessweit und racy). Fehlt der tmpfiles-Ordner, greift der Schutz aus Punkt 3 mit einer klaren Meldung.
- Keine Änderung an `terminalReadyMode`, an den Rechten von `ingress/<id>/` und an den Units.
- Keine automatisierte Prüfung auf einer echten VM in `./scripts/check`.

## Akzeptanzkriterien
1. Unit-Test (`ingress_test.go`): Ein vorhandener Elternordner mit `02750` behält nach `ensureIngressDir` das setgid-Bit, und der neue `<id>/` hat die Gruppe des Elternordners. Ein `0700`-Elternordner wird wie bisher auf `0750` gesetzt.
2. Unit-Test (`terminal_test.go`, nur als root, sonst `t.Skip`): `<root>` gehört einer fremden Gruppe und hat kein setgid → `POST /v1/terminals` gibt `503 terminal_unavailable`, es wird kein `docker run` aufgerufen, kein `<tid>/` bleibt übrig, und das Log nennt den Grund. Mit setgid auf `<root>` startet das Terminal.
3. `packaging/packaging_test.go` (`TestCoreUnitPaths` oder ein neuer Test) verlangt beide tmpfiles-Zeilen genau so.
4. Bestehende Tests, auch `integration_terminal_test.go` und `integration_ingress_test.go`, bleiben grün. `./scripts/check` ist grün.
5. Auf der Debian-13-VM mit dem neuen Paket (Update über 2026.11.0): `terminal/` und `ingress/` sind `drwxr-s--- vereinos-supervisor:vereinos`. Nach `POST http://supervisor/v1/terminals` (als `vereinos` über den Socket) ist `<tid>/` `1731 vereinos-supervisor:vereinos`. Im Browser zeigt `/verwaltung/terminal` eine Shell, `vos status` antwortet, und im Log von vos-core steht kein `creating core.sock`.
6. docs/abnahme-debian-vm.md enthält den neuen Prüfpunkt aus Umfang 5.

## Sicherheit & Datenschutz
- Gruppe `vereinos` auf `<tid>/` ist genau, was `docs/terminal.md` vorsieht: vos-core legt `core.sock` über die Gruppenrechte (`3`) an. „Andere“ (Container-Sub-UID) behalten nach dem Start nur `x`; die Härtung durch `terminalReadyMode` bleibt.
- Für `ingress/<id>/` ändert sich nur die Gruppe. vos-core bekommt dieselben Rechte (`wx`) über die Gruppe statt über „andere“. Fremde lokale Benutzer hält `2750` auf dem Elternordner weiter fern.
- Kein setgid aus dem Supervisor-Code: Das setzt nur tmpfiles (root), `RestrictSUIDSGID=` bleibt an.
- Keine personenbezogenen Daten. Die Fehlermeldung enthält nur Pfade und Gruppen-IDs.

## Vorbild
systemd-tmpfiles legt Laufzeitordner mit fester Gruppe und setgid an, wie es Debian-Pakete (z. B. für `/run/<dienst>`) üblich machen. Das übernehmen wir auch für die Unterordner, statt Rechte im gehärteten Dienst zu „reparieren“.

## Später
- Prüfen, ob `vos-core` den Fehler `terminal_unavailable` bei `bind`-Fehlern in der Oberfläche genauer erklären soll, z. B. mit dem Hinweis auf `systemd-tmpfiles`.
- Schritt 7 der VM-Abnahme als Skript (`scripts/vm-smoke`), das Ordner-Modi und einen Terminal-Start über den Supervisor-Socket prüft.
