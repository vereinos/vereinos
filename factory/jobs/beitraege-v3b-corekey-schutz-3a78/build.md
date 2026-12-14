## Runde 1
Status: FERTIG
Commits: 10bb92be core: refuse to start without core.key next to core.db (vorher `git merge main`: Fast-forward, nur factory/backlog.md)
Geändert:
- `core/internal/auth/keys.go`: `LoadKey` legt bei vorhandener `core.db` keinen Schlüssel an, sondern liefert `ErrKeyMissingWithData` (mit Pfad); kann `core.db` nicht geprüft werden (Lstat-Fehler außer NotExist), legt es fail-safe ebenfalls nichts an. Neu `CreateKey` + `ErrKeyExists`; gemeinsamer Schreibweg `createKey` (O_EXCL, 0600, Sync).
- `core/cmd/vos-core/main.go`: Schlüssel-Laden in `loadCoreKey` ausgelagert (testbar): fehlender Schlüssel neben `core.db` → Hinweis `missingKeyHint` (Pfade, Backup, `docs/backup.md` Abschnitt „core.key verloren oder ersetzt“, `vos-core --new-core-key` mit Warnung), Exit 2; `dispatch` kennt `--new-core-key` als Einzelargument; `coreUsage` und Paketkommentar nennen ihn.
- `core/cmd/vos-core/newcorekey.go` (neu): `runNewCoreKey` – Konfiguration, Besitzer von `core.db` (vor dem Erststart: `data_dir`; fehlt `data_dir` → Exit 1), Sperre `core.lock` (Exit 1 „stop vos-core first“), `CreateKey`; vorhandener Schlüssel → Exit 2 „core.key exists; nothing changed (there is no rotation)“; Erfolg: Folgen und nächste Schritte auf stderr, Exit 0.
- `core/cmd/vos-core/recover.go`: Besitzer-Prüfung aus `checkDatabase` als `checkOwner` herausgezogen (auch für Verzeichnisse); Text „Run it as the owner of the database“ → „Run it as that user“, weil er jetzt auch für `data_dir` gilt.
- Tests: `auth/keys_test.go` (AK 1–4), `vos-core/newcorekey_test.go` (`TestLoadCoreKey` tabellengetrieben, `TestMainRefusesWithoutCoreKey` als Kindprozess von `main` mit Exit 2 ohne Serverstart und ohne neue Datei, `TestNewCoreKey` tabellengetrieben über `dispatch`: Erfolg + anschließendes Laden, Schlüssel vorhanden mit/ohne core.db bytegleich, Sperre gehalten, falscher euid, kein data_dir; `TestUsageNamesNewCoreKey`).
- Doku: `docs/backup.md` neuer Abschnitt „core.key verloren oder ersetzt“ (Datenverlust, Wiederherstellung a/b, Warnung zu `--new-core-key`, Schnappschüsse am Supervisor vorbei, Reihenfolge nach Totalausfall); `docs/konfiguration.md` (Schlüssel nur beim Erststart, „Schlüssel verloren“ neu gefasst), `docs/cli.md` (Abschnitt „Server-Befehl: neuer core.key“ mit Exit-Codes), `sdk/datenschluessel.md` („Was nicht abgedeckt ist“), `docs/datenschutz/pruefprotokoll.md` (veralteter Satz „Der Kern legt dann einen neuen Schlüssel an“).
Prüfungen: ./scripts/check – grün (inkl. web nach `pnpm install` im Worktree; „# skipped 0“). Rauchtest `./scripts/browsercheck --core --flow core/system` – grün (4/4, frische Einrichtung).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Erststart (kein `core.db`), `go run`, Paket-Erststart: unverändert, `LoadKey` legt wie bisher an; `vos-core config set` im postinst berührt `core.db` nicht. Browsercheck --core hat die frische Einrichtung durchlaufen.
- `--new-core-key` mit zusätzlichen Argumenten (`--new-core-key --help`) ist „unknown command“ wie `version x`.
- Unter Windows gibt es keine Besitzerprüfung (wie bei recover); der Test „wrong user“ wird dort übersprungen.
- Kein Prüfprotokoll-Eintrag beim Anlegen (laut Spec „Später“).
