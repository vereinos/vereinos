## Runde 1
Status: FERTIG
Commits: 4754606 Give browsercheck images and containers a per-checkout name
Geändert:
- `scripts/browsercheck` – Kennung des Checkouts `<8 hex aus cksum des absoluten Pfads>-<Ordnername>` (POSIX `cksum`, läuft unter Linux, Busybox und Git Bash); alle drei Images mit Tag `vereinos-browsercheck/<modul|testcore|runner>:<kennung>`; Container/Netz `vos-bc-<hash>-<pid>-…` (vorher nur `vos-bc-<pid>`); Kennung in `<out>/image-tag` und in der Ausgabe; einmalige Wiederholung eines Builds genau bei `snapshot … does not exist`.
- `docs/browserpruefung.md` – neuer Abschnitt „Images, Container und Netze je Worktree“ (Namen, nichts wird gelöscht, kein prune, Wiederholung bei fehlendem Snapshot), Trace-Befehl mit `runner:$(cat <ordner>/image-tag)`, `image-tag` in der Ergebnisliste, Fehlertabelle: `docker ps --filter name=vos-bc-<hash>-` und Hinweis, nur eigene Container zu entfernen; Bau-Fehler mit zweimaligem Snapshot-Fehler.
- `core/cmd/vos-testcore/browsercheck_test.go` (neu) – treibt `scripts/browsercheck` in zwei kopierten „Checkouts“ mit Docker-Stub: unterschiedliche Tags/Hashes, `rm -f`/`network` nur mit eigenem Präfix, kein `rmi`/`image`/`prune`; Tabelle zur Wiederholung (erster Versuch, Snapshot einmal → 4 Builds, Snapshot zweimal → Abbruch nach 2, anderer Fehler → keine Wiederholung).

Prüfungen: `./scripts/check` – grün (Exit 0, shellcheck per Docker v0.11.0, Go-Tests im golang:1-alpine-Container inkl. der neuen Tests, web).

Nachweise:
- AK 1 (zwei parallele Läufe, zweiter temporärer Worktree `git worktree add <scratchpad>/bc-second HEAD --detach` mit dem neuen Skript, danach `git worktree remove --force` + `prune`):
  - Lauf A (dieser Worktree) `--flow sdk/nav`: Tag `8eefc263-browsercheck-tags-78d9`, Exit 0, 27 s.
  - Lauf B (bc-second) `--flow sdk/nav`: Tag `b280e184-bc-second`, Exit 0, 27 s.
  - Während der Läufe `docker ps --filter name=vos-bc-`: `vos-bc-8eefc263-1027850-{core,imkerei}` und `vos-bc-b280e184-1027851-{core,imkerei}`.
  - `docker images --filter reference='vereinos-browsercheck/*'` danach: je `imkerei`, `testcore`, `runner` mit `:8eefc263-browsercheck-tags-78d9` und `:b280e184-bc-second` (dazu die alten `:latest` von früheren Läufen – absichtlich nicht gelöscht). Danach keine `vos-bc-`-Container oder -Netze mehr.
  - Die Images von bc-second bleiben im Cache (ohne Worktree wertlos, aber laut Auftrag keine fremden Images löschen; ein Mensch kann `docker rmi vereinos-browsercheck/{imkerei,testcore,runner}:b280e184-bc-second` ausführen).
- AK 2: Kompletter Lauf `./scripts/browsercheck` mit dem endgültigen Skript: Exit 0, `report.json` `result: ok`, 48 Läufe (12 Abläufe × 4 Projekte) alle `passed`, 172 s. `--selftest`: Exit 1 mit genau csp, console, axe, overflow.
- AK 3: siehe Prüfungen.
- Wiederholung zusätzlich von Hand mit Stub geprüft: `build.log` enthält „BuildKit-Snapshot fehlt, Bau von … wird einmal wiederholt“, `build-step.log` wird entfernt.

BuildKit „fehlender Snapshot“ (Umfang 5): In imkerei-planung-erfassen-offline-9f6c scheiterte ein Lauf mit `parent snapshot … does not exist`, die Wiederholung lief. Ursache ist ein bekanntes Rennen in BuildKit: ein paralleler Build bzw. die Cache-Speicherbereinigung entfernt einen Zwischenstand, auf den ein anderer Build schon verweist; beim nächsten Versuch wird er neu gebaut. Einfache Abhilfe umgesetzt: genau bei diesem Text (`snapshot.*does not exist`) einmal neu bauen, jeder andere Fehler sofort Exit 2. Eine Serialisierung der Builds (Lock) habe ich bewusst nicht gebaut: Lock-Dateien sind unter Git Bash/Windows ohne `flock` fragil, und durch die eigenen Tags konkurrieren die Läufe nur noch im gemeinsamen Cache.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Container-Namen enthielten schon die PID (`vos-bc-$$`) und waren damit auf einem Host gleichzeitig eindeutig; ergänzt ist der Checkout-Hash, damit man die eigenen Läufe filtern kann (`docker ps --filter name=vos-bc-<hash>-`). Der `trap` entfernt wie zuvor nur die eigenen drei Container und das eigene Netz.
- Kennung = Hash des Pfads nach `pwd -P` plus Ordnername (klein, nur `a-z0-9-`, max. 40 Zeichen); Hash vorn, damit der Tag nie mit `-` beginnt.
- Ein neuer Lauf im selben Checkout ersetzt nur seine Tags; das alte Image bleibt ohne Tag (dangling) im Cache. Kein `docker image prune`, kein `rmi`.
- Der neue Go-Test liegt in `core/cmd/vos-testcore` (zum Testkern der Browserprüfung) und braucht `sh`; unter Windows übersprungen, wie die Shell-Tests in `packaging/packaging_test.go`.
- `factory/backlog.md` nicht geändert.
