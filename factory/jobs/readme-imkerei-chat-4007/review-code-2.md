# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (web übersprungen, node_modules fehlt im Worktree; nur Doku geändert)

Geprüft wurde nur Commit d01c03ba (modules/imkerei/README.md Z. 9) gegen review-code-1.md und review-security-1.md.

- Befehl: `vos-supervisor backup create imkerei` stimmt. `core/internal/supervisor/backup.go:51` leitet `create` an `backupCreate` weiter, und das ist dieselbe Form wie in `docs/backup.md` im Abschnitt „Sichern“. Befund 1 aus Runde 1 (mittel) ist damit erledigt.
- Nächtliche Sicherung: Den Timer `vos-supervisor-backup.timer` gibt es (`packaging/systemd/`). Der Dienst ruft `vos-supervisor backup create --all` auf, und `--all` schließt SQLite-Module ein (`docs/backup.md:147`).
- Ohne Schlüssel: Die Aussage stimmt. `packaging/systemd/vos-supervisor-backup.service:21` überspringt den Lauf per `ExecCondition`, wenn `/etc/vereinos/backup-recipients.txt` fehlt oder leer ist, und schreibt dann den Hinweis ins Journal. Das deckt sich mit `docs/backup.md:165`. Dass ein falsch eingerichteter Schlüssel (Rechte, Format) zu Exit 2 führt, nennt die README nicht. Das ist bei einem Verweis auf das Doku-Kapitel aber auch nicht nötig.
- Link `../../docs/backup.md#zeitplan`: Das Ziel `## Zeitplan` steht in `docs/backup.md:153`, und der Anker ist eindeutig.
- Link `#bestandsbuch`: Das Ziel `## Bestandsbuch` steht in `modules/imkerei/README.md:420` und kommt nur einmal vor. Dort sind die offenen Rechtsfragen beschrieben (lit. g, § 8 TAMG). Damit ist auch der optionale Vorschlag aus dem Security-Review umgesetzt.

## Befunde
Keine.

Urteil: OK
