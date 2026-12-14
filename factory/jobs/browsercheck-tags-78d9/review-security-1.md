# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Aufräumen nur eigener Ressourcen: `cleanup` (scripts/browsercheck:98-106) entfernt nur `$runner`, `$mod`, `$core` und `$net`, alle mit dem Präfix `vos-bc-<hash>-<pid>-`. Es gibt keine Filter- oder Wildcard-Löschung. Der Watchdog (Z. 243) entfernt nur `$runner`. Gleiche Namen bräuchten gleichen Checkout-Hash und gleiche PID zur selben Zeit auf einem Host. Gegenüber vorher (`vos-bc-<pid>`) sinkt das Risiko also.
- Kein `docker image prune`, `rmi` oder `image rm` im Skript. Der neue Go-Test (core/cmd/vos-testcore/browsercheck_test.go) hält das per Stub fest, ebenso das eigene Präfix bei `rm -f` und `network rm/create`. Der Stub lässt jeden Befehl außer `info`/`build` scheitern, deshalb wird im Test kein echtes Docker angesprochen. Die Hinweise in der Doku verlangen ausdrücklich, nur eigene Container zu entfernen.
- Quoting und Injection über Pfadnamen: Der Pfad geht nur über `printf '%s' | cksum` ein, ausgegeben als `%08x` (nur Hex). Der Ordnername wird kleingeschrieben und auf `a-z0-9-` reduziert (`tr -c`). Er ist auf 40 Zeichen gekürzt und steht hinter dem Hash, sodass der Tag nie mit `-` beginnt. Alle Image-, Container- und Netznamen werden in Anführungszeichen übergeben. `$module` und `$flow` werden weiterhin an der Grenze per Whitelist geprüft (Z. 55-56). Ein Pfad mit Sonderzeichen kann daher weder Shell- noch Docker-Argumente einschleusen.
- Wiederholung: Nur nach einem fehlgeschlagenen `docker build`, nur wenn die Ausgabe des eigenen Versuchs `snapshot.*does not exist` enthält, und höchstens einmal (`attempt` 1..2). Jeder andere Fehler führt zu `setup_failed` mit Exit 2. Gibt ein Build-Schritt diesen Text selbst aus, wird schlimmstenfalls einmal unnötig gebaut, ohne Folgen für die Sicherheit. Das Verhalten ist tabellengetrieben getestet.
- `build-step.log` und `image-tag` liegen im eigenen Ausgabeordner und enthalten nur Build-Ausgaben bzw. den eigenen Tag. Der Trace-Befehl in der Doku liest den Tag aus der eigenen Datei und setzt ihn in Anführungszeichen ein.
- Härtung der Container unverändert: `--read-only`, `--cap-drop ALL`, `no-new-privileges`, internes Netz, Modul als 65532. Das Secret ist weiterhin je Lauf neu und wird nach dem Lauf gelöscht.
- Lieferkette: keine neuen Abhängigkeiten (nur POSIX `cksum`, `tr`, `cut`, `basename`; im Test nur die Standardbibliothek).
- DSGVO: Es kommen keine personenbezogenen Daten hinzu. Der absolute Pfad erscheint nur als Prüfsumme, sichtbar bleibt nur der Ordnername.

Urteil: OK
