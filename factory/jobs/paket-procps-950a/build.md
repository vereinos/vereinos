## Runde 1
Status: FERTIG
Commits: d3d4ba4 Depend on procps, tighten systemctl check, shorten module help
Geändert:
- `packaging/build-deb`: `procps` in `depends`, mit Kommentar (`/bin/kill` für `ExecReload` von `vos-docker.service`, nicht Essential).
- `packaging/packaging_test.go`:
  - neu `TestUnitProgramsInDepends` mit der Tabelle `unitPrograms` (Programm → Debian-Paket; `""` = Essential, `"vereinos"` = das Paket selbst). Präfixe `+-@!:` werden entfernt. Ein Programm ohne Tabelleneintrag oder ohne absoluten Pfad lässt den Test fehlschlagen, ebenso ein Paket, das nicht in `depends` steht. Die Fehlermeldung nennt Unit, Schlüssel, Programm und Paket.
  - `systemctlCall` erweitert: `$(`, Backtick, `{`, die Schlüsselwörter `if/then/elif/else/do/while/until/exec`, dazu `/bin`, `/sbin`, `/usr/bin` und `/usr/sbin` vor `systemctl`.
  - neue Funktion `callsSystemctl`: Ein Kommentar beginnt nur bei `#` am Zeilenanfang oder nach Leerraum (vorher schnitt der Test bei jedem `#` ab).
  - neuer Tabellentest `TestCallsSystemctl` mit 24 Zeilen, darunter alle Beispiele aus der Spec und die Hilfetexte aus `postinst`.
  - `TestMaintainerScriptsSystemctl` nutzt `callsSystemctl`.
- `docs/hilfe/{de,en}/module.md`: je 60 → 55 Zeilen.
  - „Supervisor verbinden“: Die beiden Prüfbefehle stehen jetzt im Fließtext statt in einem eigenen Codeblock, die doppelte Erklärung ist zusammengefasst. Der Bezug „der zweite Befehl“ zeigt ausdrücklich auf den Block darunter.
  - „Anmeldung einrichten“: Der Satz, der „Nach dem Installieren“ wiederholte, ist gekürzt.
  - Alle neun Anker sind unverändert, de und en im Gleichschritt.
- `docs/installation.md`: `procps` (`/bin/kill` für `vos-docker.service`) in der Depends-Zeile.

Prüfungen:
- `./scripts/check` grün: Exit 0, „✓ all checks passed“, Web-Tests „# pass 58 / # fail 0 / # skipped 0“. Dafür war im WT `cd web && pnpm install --frozen-lockfile --prefer-offline` nötig, sonst übersprang `check` die Oberfläche.
- Gegenproben:
  - AK 2: `procps` testweise aus `depends` entfernt → `vos-docker.service: ExecReload=/bin/kill: package procps is not in depends of build-deb`.
  - AK 4: `state=$(systemctl is-enabled vos-core)`, `/bin/systemctl start vos-core` und `` x=`systemctl start vos-core` `` testweise in `postinst` eingefügt → alle drei Zeilen gemeldet.
  - Danach alles zurückgesetzt.
- `./scripts/release 2026.11.950` (mit `VOS_GO_CACHE=WT/.cache/go`): Exit 0, lintian und `check-units` sind grün. `dpkg-deb --field … Depends` zeigt für amd64 und arm64 `…, busybox-static, procps`. Die Artefakte liegen in `WT/dist/2026.11.950/` (ignoriert, nicht signiert), das Protokoll in `WT/.cache/release.log`.

Review-Punkte: keine (Runde 1)

Hinweise für Reviewer:
- `unitPrograms` enthält neben `/bin/sh` und `/bin/kill` auch `/usr/bin/vos-core` und `/usr/bin/vos-supervisor`. Die Spec nannte sie nicht, aber die Units rufen sie auf. Sie zählen als „das Paket selbst“, ohne Depends-Eintrag; dass `build-deb` sie packt, sichert schon `TestTestCoreNotReleased`.
- Der Test verlangt absolute Pfade in `Exec*=`. Das ist strenger als die Spec, damit ein Programm ohne Pfad (Suche über PATH) nicht an der Tabelle vorbeikommt.
- Der Ausdruck enthält mehr Schlüsselwörter als das Beispiel in der Spec (`elif/else/do/while/until/exec`, `{`). `sudo systemctl …` in Heredocs bleibt bewusst ohne Treffer: Diese Zeilen sind Hilfetext (`postinst` Zeilen 39 und 92).
- Grenze: `echo "x; systemctl start y"` würde treffen, denn innerhalb von Anführungszeichen wird nicht geparst. Das ist ein falscher Alarm in die sichere Richtung.

## Runde 2
Status: FERTIG
Commits: a9ccb55 Check each systemctl call, restore help command block
Geändert:
- `packaging/packaging_test.go`:
  - `systemctlCall` erkennt jetzt auch Aufrufe nach `)` (case-Muster) und hinter `command` (auch `command -p`) oder `env` (mit Optionen, deren Argumenten und `VAR=wert`). Das Wort `systemctl` steht in einer benannten Gruppe `cmd`.
  - Neu ist `systemctlCalls(line)`: Es liefert über `FindAllStringSubmatchIndex` jeden Treffer einzeln, jeweils ab dem Wort `systemctl`. `callsSystemctl` entfällt.
  - Neu ist `forbiddenSystemctl(line)`: Jeder Treffer muss mit einem Eintrag aus `allowedSystemctl` beginnen, gefolgt vom Zeilenende, Leerraum oder einem Shell-Operator. `daemon-reloaded` gilt also nicht als erlaubt.
  - `TestCallsSystemctl` hat jetzt 32 Zeilen: neu sind case-Muster (2), `env` (2) und `command` (2) als Treffer sowie `env FOO=1 mysystemctl` und `command -v systemctl` als Nicht-Treffer.
  - Neuer Tabellentest `TestForbiddenSystemctl` (11 Zeilen), darunter die Negativzeile `systemctl --system daemon-reload && systemctl restart vos-core.service` (1 unerlaubter Aufruf), die umgekehrte Reihenfolge und die beiden echten `postinst`-Zeilen 34 und 71 (0 unerlaubte Aufrufe).
  - `TestMaintainerScriptsSystemctl` meldet jeden unerlaubten Aufruf einzeln.
- `docs/hilfe/{de,en}/module.md`:
  - „Supervisor verbinden“: Die drei Prüfbefehle stehen wieder in einem eigenen Codeblock, ein Befehl pro Zeile. Die Erklärung folgt gebündelt direkt danach („Der erste … der zweite … der dritte …“).
  - „Anmeldung einrichten“: Der Satz „VereinOS muss dafür nicht neu starten“ / „VereinOS does not need a restart for that“ steht wieder drin.
  - Als Ausgleich sind in „Starten, anhalten und sichern“ die Punkte **Sichern** und **Alle Module sichern** zu einem Listenpunkt zusammengefasst. Der Inhalt ist unverändert.
Prüfungen:
- `./scripts/check` ist grün: Exit 0, „✓ all checks passed“, „# pass 58 / # fail 0 / # skipped 0“. Das Protokoll liegt in `WT/.cache/check-r2.log`.
- Gegenprobe: `postinst` Zeile 71 testweise durch `systemctl --system daemon-reload && systemctl restart vos-core.service` ersetzt. Ergebnis: `postinst:71: systemctl restart vos-core.service`, der Test schlägt fehl. Danach ist die Datei zurückgesetzt (Sicherung in `WT/.cache/postinst.bak`).
- `wc -l docs/hilfe/{de,en}/module.md` ergibt je 60 Zeilen. Alle neun Anker sind in beiden Sprachen vorhanden.
Review-Punkte:
- security 1 [mittel] (Freigabe je Zeile statt je Aufruf): behoben, siehe `forbiddenSystemctl` und `TestForbiddenSystemctl`.
- security 2 [niedrig] (`)`, `env`, `command`): behoben, je Form eigene Tabellenzeilen. Die bestehenden `postinst`-Zeilen bleiben unauffällig.
- ux 1 [hoch] (Codeblock für die Prüfbefehle): behoben.
- ux 2 [niedrig] („muss nicht neu starten“): behoben.
- code 1–3 [niedrig]: Diese Punkte sind nur Hinweise ohne Handlungsbedarf. Punkt 3 (Bezug „der zweite Befehl“) ist durch die neue Gliederung entschärft: Der Prüfblock erklärt seine Befehle direkt darunter, der Satz zum Einrichtungsblock steht unmittelbar davor.
Hinweise für Reviewer:
- **Abweichung von AK 5:** Die Hilfeseiten haben je 60 statt höchstens 55 Zeilen, das ist genau die Testgrenze. Grund: Der Codeblock aus ux 1 und der zurückgeholte Satz kosten 6 Zeilen, eine Zeile ist durch das Zusammenfassen der Sichern-Punkte wieder eingespart. Der Auftrag für Runde 2 setzt die Grenze ausdrücklich auf höchstens 60 Zeilen. Mehr ließe sich nur sparen, wenn weitere Listen in Fließtext aufgehen oder Leerzeilen nach Überschriften wegfallen. Beides habe ich nicht gemacht, damit die Seite lesbar bleibt. Die nächste Ergänzung an `module.md` braucht deshalb eine Kürzung oder eine Aufteilung der Seite.
- `env` erlaubt beliebige Wörter vor `systemctl`, aber keine Shell-Operatoren (`[^\s;&|()`]+`). Sonst würde `env | grep systemctl x` fälschlich treffen.
- Grenze: `sudo systemctl …` wird nicht erkannt, wie schon in Runde 1. Die einzigen Vorkommen sind die Heredoc-Hilfetexte in `postinst` (Zeilen 39 und 92).
