# Security-Review Runde 1
## Befunde
Keine.

Hinweis ohne Befund (für einen möglichen eigenen Job, nicht nötig): `core/internal/supervisor/terminal_agent_linux.go:23–30` legt `pty.sock` mit Umask 0 an (Modus 0777) und setzt danach `0666`. Unter Linux braucht `connect()` auf einen Unix-Socket nur das Schreibrecht auf die Socket-Datei, das Ausführrecht hat bei Sockets keine Wirkung. 0777 und 0666 geben also genau denselben Zugriff. Im Zeitfenster vor `Chmod` kommt niemand weiter, als er danach käme. Wer verbinden darf, regeln außerdem die Rechte des umgebenden Verzeichnisses und das Token im Init-Frame, und beides ist in diesem Fenster gleich. Wer den Ablauf aufräumen will, kann die Umask auf `0o111` setzen statt auf 0. Dann entfällt das Zeitfenster, und der Test braucht kein Warten mehr. Die Sicherheit ändert sich dadurch nicht.

## Ohne Befund geprüft
- Kein Produktcode geändert: Im Diff `main...HEAD` stehen nur `*_test.go`, `*.spec.ts`, `budget.test.tsx`, `web/e2e/Dockerfile` und `docs/`.
- `testConfig(t)` (`core/cmd/vos-core/handler_test.go:132–138`) setzt `DataDir = t.TempDir()`. Es wird von `newTestCore` sowie den direkten `newCore`-Aufrufen in `clientaddr_wiring_test.go`, `ingress_test.go` und `tls_test.go:148` genutzt.
- Die übrigen `config.Defaults()`-Aufrufe in Kern-Tests habe ich einzeln durchgesehen. Keiner schreibt nach `/var/lib/vereinos`:
  - `backup_test.go:420` setzt `DataDir = dir` (TempDir).
  - `handler_test.go:393/473` und `tls_test.go:308` setzen `DataDir` auf ein TempDir.
  - `handler_test.go:482` setzt eine Datei im TempDir.
  - `backchannel_tcp_test.go:292`, `main_test.go:68` und `tls_test.go:259` gehen nur an `logStartup`.
  - `stand_wiring_test.go:44/72` gehen nur an `standConfig`.
  - Die restlichen Aufrufe lesen nur `PublicURL`.
  - Außerhalb von `core/cmd/vos-core` gibt es nur Wertvergleiche (`config`-Paket) und Zeichenketten in Tests (`coreupdate`, `syshealth`, `packaging`). Keiner davon greift auf das Dateisystem zu.
- `TestTestCoreStaysInTempDir` stellt sicher, dass `newTestCore` unter `os.TempDir()` liegt und nicht im Standardpfad. Die direkten `newCore`-Aufrufe deckt der Test nicht ab, sie nutzen aber nachweislich `testConfig` bzw. ein eigenes TempDir.
- Export-Cleanup in `newTestCore`: `c.exports.Run` mit abgebrochenem Kontext stoppt die Jobs und wartet auf sie. Es läuft vor dem Schließen des Stores. Kein Job bleibt nach dem Test aktiv und schreibt weiter.
- `a.diag()` (`terminal_agent_linux_test.go:96–99`) gibt das Agent-Log und die PTY-Ausgabe nur aus Testsitzungen aus (Test-Token, Shell im TempDir). Personenbezogene Daten kommen nicht vor. Dass das Agent-Log weder Token noch Eingaben enthält, prüft schon `TestAgentEchoAndExit`.
- `web/e2e/Dockerfile`: Neu ist nur `ENV LANG=de_DE.UTF-8`. Es kommt kein Paket und keine Abhängigkeit hinzu. Die Änderung betrifft nur das Testbild, Benutzer und Rechte des Bildes bleiben gleich.
- `buchen.spec.ts` liest per CDP `Accessibility.getFullAXTree` den Zugänglichkeitsbaum der eigenen Testseite und schließt die Sitzung wieder (`detach`). Die Änderung wirkt nur im Test.
- `freigaben.spec.ts` und `budget.test.tsx` warten bzw. scrollen nur. Rechte und Daten bleiben unberührt.
- Doku (`docs/tests-unter-last.md`, `docs/browserpruefung.md`) enthält keine Geheimnisse und keine personenbezogenen Daten.
- Lieferkette: keine neuen Go- oder npm-Abhängigkeiten.

Urteil: OK
