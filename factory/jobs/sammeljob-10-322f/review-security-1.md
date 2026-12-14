# Security-Review Runde 1
## Befunde
1. [niedrig] packaging/epoch_test.go:110 – `checkRunMounts` vergleicht den Typ case-sensitiv (`kind == "bind"`). BuildKit schreibt den Wert von `type=` vor der Prüfung klein, `RUN --mount=type=BIND,target=/x true` bindet also den Build-Kontext ein, wird vom Test aber akzeptiert (nachgeprüft mit einer Kopie des Pakets: `copySources` liefert `nil`). → `kind = strings.ToLower(v)` (und den Schlüssel ebenso per `strings.EqualFold`/`ToLower` erkennen), Testfall `type=BIND` ergänzen.
2. [niedrig] packaging/epoch_test.go:94 – Fortsetzungszeilen werden nur erkannt, wenn `\` ein eigenes Feld ist. `RUN --mount=type=cache,target=/c\` (ohne Leerzeichen vor `\`) gefolgt von `  --mount=type=bind,target=/x true` wird akzeptiert; ebenso jede Fortsetzung nach `# escape=` mit Backtick. → In `copySources` eine Zeile, deren `RUN` (bzw. Anweisung) mit dem Escape-Zeichen endet, generell ablehnen (`strings.HasSuffix(strings.TrimRight(line, " \t"), "\\")` wie bei COPY) und eine `# escape=`-Direktive ablehnen; Testfälle für beide.

## Ohne Befund geprüft
- Epoch-Test: `ADD` (auch klein geschrieben) abgelehnt; `RUN --mount` ohne `type=`, `type=bind`, `--mount` mit Leerzeichen und Flags auf der Folgezeile (mit eigenem `\`-Feld) abgelehnt; `cache`/`secret`/`tmpfs` erlaubt; `--mount` im Befehl nicht fälschlich erfasst. `go test ./packaging/` grün, bestehende `Dockerfile.inputs`/Dockerfiles von chat und imkerei bleiben gültig.
- Ausschlüsse: `!*/**`, `!**`, `!modules/a`, `!web` (Verzeichnis über einem Einschluss) und Ausschlüsse neben allen Einschlüssen werden abgelehnt, kaputte Muster ebenso; `globMatch` nur Standardbibliothek, Rekursion bei `**` begrenzt durch Segmentzahl. Die Lockerung „fester Anfang in oder über einem Einschluss“ ist unkritisch, weil die erste Regel und der Abgleich mit `Dockerfile.dockerignore` Kontext und Pathspec weiter gleich halten.
- Gast-Abmelde-Hinweis: statischer i18n-Text (de + en), kein Zugriff auf Modul-Origins oder IndexedDB, keine neuen Daten oder Endpunkte; Modulgrenze bleibt.
- Push-Dialog: nur Darstellung (zwei `<p>` in der `aria-live`-Region, Hauptknopf bei `unsupported`), kein `dangerouslySetInnerHTML`, keine neue Berechtigungsabfrage oder Datenübertragung.
- Vereins-Assistent: nur clientseitiger Schrittsprung ohne `PUT`; Rechteprüfung für `members.write` bleibt auf dem Server maßgeblich.
- Browserprüfung (`web/e2e/src/check.ts`) und `index.css` (`scroll-padding`): nur Test-/Layoutcode, keine Auswirkung auf Zugriff, Header oder Daten.
- Keine neuen Abhängigkeiten, keine Geheimnisse, keine personenbezogenen Daten in Logs.
Urteil: OK
