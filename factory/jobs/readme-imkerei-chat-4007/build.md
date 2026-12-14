## Runde 1
Status: FERTIG
Commits: 6db933c6 docs: correct stale status notes in imkerei and chat READMEs
Geändert:
- `modules/imkerei/README.md` (Stand-Absatz, Zeile 9): „Noch nicht für den Produktivbetrieb gedacht: Das Backup von SQLite-Modulen fehlt noch.“ und „Alles Weitere (… Tabelle …, Diagramme) folgt“ ersetzt durch: Diagramme im Abschnitt „Verlauf“ seit 2f-ii; Einträge des Bestandsbuchs weiter nur als Druckansicht und CSV, nicht als Tabelle; Backup über `vos-supervisor backup imkerei` mit Link auf `docs/backup.md`.
- `modules/chat/README.md` (Grenzen, Zeile 305): Halbsatz „die Ungelesen-Summe in der oberen Leiste kommt mit Teil 3b-ii“ gestrichen.
Prüfungen: ./scripts/check – grün (web übersprungen, node_modules fehlt im Worktree; nur Doku geändert)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Am Code geprüft: `core/internal/supervisor/backup_sqlite.go` und `docs/backup.md:136` (SQLite-Backup), `modules/imkerei/module.json` hat `"database": "sqlite"`; Diagramme: `web/imkerei/src/components/hive-charts.tsx` (Commit 19cb59a1, README Z. 62 „Verlauf (2f-ii)“); Chat-Zähler: `modules/chat/internal/store/counters.go`, README Z. 215, `docs/datenschutz/chat.md:46`.
- Abweichung vom Prüfjob: Die „Bestandsbuch-Tabelle“ ist **nicht** gemergt. `web/imkerei/src/pages/medicine-records.tsx` hat nur Jahr-Auswahl, Links auf Druckansicht/CSV und Betriebsdaten, keine Tabelle (so auch README Z. 54: „rendert nichts selbst“). Deshalb steht diese Lücke weiter im Absatz, nur ohne „folgt in eigenen Etappen“.
- „Nicht für den Produktivbetrieb“ gestrichen: README und Code nennen keinen anderen Grund dafür. Die offenen Rechtsfragen zum Bestandsbuch (Tierärztin/Tierarzt, § 8 TAMG, README Z. 428/459) sind dort dokumentiert und werden nicht als Produktivsperre formuliert.
- Keine Versionsänderung.

## Runde 2
Status: FERTIG
Commits: d01c03ba docs: fix imkerei backup command, note key and legal review
Geändert:
- `modules/imkerei/README.md` (nur Zeile 9): Befehl jetzt `vos-supervisor backup create imkerei`. Neu ist der Hinweis auf den nächtlichen `vos-supervisor-backup.timer`, der ohne eingerichteten Backup-Schlüssel jeden Lauf überspringt. Der Link geht jetzt auf `docs/backup.md#zeitplan`. Neuer Halbsatz: Das Bestandsbuch ist rechtlich noch nicht geprüft (Link auf `#bestandsbuch`).
Prüfungen: ./scripts/check – grün (web übersprungen, node_modules fehlt im Worktree)
Review-Punkte:
- Code 1 [mittel] falscher Befehl: behoben. Geprüft an `core/internal/supervisor/backup.go:50-59` (nur `create`, `verify` und `restore`) und an `docs/backup.md:118`.
- Code 2 [niedrig] Überschrift „Stand: Etappe 3e-i“: laut Review nichts zu tun, nicht geändert.
- Security 1 [niedrig] Befehl und Timer mit Schlüssel: behoben. Geprüft an `docs/backup.md:160` (Timer mit `--all`) und `:165` (ohne Schlüssel wird der Lauf übersprungen).
- Security 2 [niedrig] Hinweis auf die rechtliche Prüfung: behoben, Halbsatz mit Verweis auf den Abschnitt Bestandsbuch.
Hinweise für Reviewer: Nur Zeile 9 der Imkerei-README ist geändert; die Chat-README ist gegenüber Runde 1 unverändert. Keine Versionsänderung.
