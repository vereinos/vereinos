## Runde 1
Status: FERTIG
Commits:
- e88086b3 catalog-sign: no lazy fetch, drop git exec and ssh variables
- e9225023 notify: count idempotency keys per recipient, store a hash
- 0ca2d4dc supervisor: test a crafted dump that tries RESET ROLE on restore
(davor `git merge main`: Fast-forward auf 5ac0fc8a, nur `factory/backlog.md`)

Geändert:
- `scripts/catalog-sign`: `GIT_NO_LAZY_FETCH=1` am Anfang gesetzt und exportiert, gilt also für den `rev-parse` in `$root`, alle `fresh_git`-Aufrufe und das `upload-pack`, das der lokale `fetch` in `$root` startet. `fresh_git` entfernt zusätzlich `GIT_EXEC_PATH`, `GIT_SSH_COMMAND`, `GIT_SSH`, `GIT_PROXY_COMMAND` und `GIT_ASKPASS`.
- `core/internal/supervisor/catalogsign_test.go`: drei neue Untertests in `TestCatalogSign`. Sie laufen also auch im Host-Lauf von `./scripts/check` (`-test.run '^TestCatalogSign$'`). Sie bauen ein eigenes Repository mit einem Commit und dem Tag `v2026.1.0` und brauchen den echten Tag nicht.
- `CONTRIBUTING.md` (Katalog signieren), `docs/installation.md` (#signieren): Git 2.45 oder neuer, mit Begründung, und „Nur signieren, wenn keine Fabrik-Jobs laufen.“
- `core/internal/notify/notify.go`: `recipientKey(key, kind, value)` liefert hex-SHA-256 über `key`, NUL, Art, NUL, Wert. Ein gültiger Schlüssel enthält kein NUL, die Art ist fest, der Wert steht zuletzt, damit ist die Eingabe eindeutig. Neu ist das exportierte `StoredKey(key, Recipient)` für Kern-Aufrufer (Art `account`/`member`/`role`). `deliver` bekommt den gehashten Schlüssel, Einfügen und Löschen in `notification_keys` nutzen ihn. Der Doc-Kommentar von `Notification.Key` ist angepasst.
- `core/internal/notify/module.go`: Der Modul-Endpunkt hasht mit der Art `subject` bzw. `role` und dem Wert aus `to`.
- `core/internal/notify/notify_test.go`, `module_test.go`: neue Tests. `TestNoRecipientNoKey` ist an die neue Semantik angepasst: Der abgelaufene Schlüssel wird jetzt an denselben, inzwischen leeren Empfänger wiederverwendet, statt an eine andere Rolle.
- `core/internal/syshealth/service_test.go`: `TestModuleNotifications` las die Rohschlüssel aus `notification_keys`. Er vergleicht jetzt mit `notify.StoredKey(…, Recipient{Role: AdminRole})`.
- `sdk/notifications.md`, `docs/benachrichtigungen.md`, `docs/datenschutz/benachrichtigungen.md`: Idempotenz gilt je Empfänger, gespeichert wird ein SHA-256 (64 Hex-Zeichen), Frist weiter 7 Tage. Hinweis zum Update: alte Rohschlüssel verfallen, ein Wiederholungsaufruf über das Update hinweg kann einmal doppelt zustellen. Der Satz „Kein Bezug zu Empfängern“ ist ehrlich ersetzt: Der Hash ist ein Pseudonym, ohne Schlüssel und Konto-ID nicht zuordenbar, nicht in der Auskunft.
- `core/internal/supervisor/integration_backup_test.go`: Gegentest mit präpariertem Abzug. Die Spec nennt `integration_postgres_test.go`, die Backup-Tests mit `pg_restore` stehen aber in `integration_backup_test.go` („der vierte“ in `docs/supervisor.md`), deshalb dort.
- `docs/supervisor.md`: Absatz zu den Integrationstests nennt den Gegentest.

Je Akzeptanzkriterium:
1. `catalogsign_test.go`, Untertest `git environment and sandbox`: Ein `git`-Wrapper im `PATH` protokolliert Argumente, `GIT_NO_LAZY_FETCH`, `GIT_EXEC_PATH`, `GIT_SSH_COMMAND` und `HOME` jedes Aufrufs. Der Test setzt `GIT_NO_LAZY_FETCH=0`, `GIT_EXEC_PATH=<echter Pfad>` und `GIT_SSH_COMMAND=false`. Geprüft wird: Alle 5 Aufrufe haben `lazy=1`. Der erste ist `--no-replace-objects -C <root> rev-parse …` und hat noch das Test-`GIT_EXEC_PATH`, was zeigt, dass die Variablen wirklich gesetzt waren. Die 4 `fresh_git`-Aufrufe (`init`, `fetch`, `rev-parse`, `archive`) haben `exec=unset|ssh=unset`. Gegenprobe: Mit dem alten Skript schlägt der Test fehl.
2. Untertest `partial clone`: `$root` ist ein Teilklon mit `extensions.partialclone=origin` und `remote.origin.promisor=true`. Der getaggte Commit fehlt dort, nur der Promisor-Remote hat ihn, und `remote.origin.uploadpack` zeigt auf ein Skript, das eine Markerdatei schreibt. Vorab prüft der Test, dass ein normales `git rev-parse` mit Lazy Fetch den Marker wirklich schreibt. Der Lauf endet mit Exit-Code 1 und „the tag v2026.1.0 of packaging/catalog-floor is missing in <root>“. Danach gibt es keinen Marker, keine Ausgabedateien, und der Arbeitsordner ist leer. Der Test wird unter Git 2.45 übersprungen; der Host hat Git 2.43, deshalb dort SKIP. **Echt ausgeführt** habe ich ihn im Image `golang:1` (Git 2.47.3, Testbinary aus `./scripts/go-run go test -c`): PASS. Gegenprobe im selben Image mit dem alten Skript: FAIL („the upload-pack of the repository ran“).
3. Untertest `git environment and sandbox`: Das Fake-`docker` protokolliert die Argumente jedes Aufrufs und antwortet wie die Programme des Tags, deshalb läuft der ganze Lauf bis zur Signatur durch (Exit-Code 0, nur Wegwerfschlüssel). Beide Sandbox-Aufrufe (`/vos/vos module validate` und `/vos/vos-supervisor catalog import`) enthalten `--network none`, `--read-only`, `--cap-drop ALL` und `--security-opt no-new-privileges`, und es sind genau 2.
4. Doku siehe oben. Alle bisherigen `TestCatalogSign`-Fälle bleiben grün, auch `floor sources` und `floor tag` mit dem echten Tag und Docker im Host-Lauf.
5. `module_test.go` `TestModuleKeyPerRecipient`: Modul imkerei sendet mit K an das `subject` eines Kontos ohne Sicht (erreicht niemanden), danach mit K an das eigene Konto, und das Konto bekommt die Benachrichtigung. Dasselbe gilt, wenn der erste Aufruf mit K ein anderes sehendes Konto erreicht hat. Auf Kern-Ebene zusätzlich `notify_test.go` `TestKeyPerRecipient`: Unbekanntes Konto bzw. erreichte Rolle zuerst, danach K an Konto b; außerdem sind Mitglied und dessen Konto zwei Empfänger.
6. `TestIdempotency` (Kern) und `TestModuleIdempotency` (Endpunkt), beide unverändert grün: Gleicher Empfänger und gleiches K innerhalb von 7 Tagen legen nichts an, nach 7 Tagen wird wieder zugestellt. Ohne Empfänger wird nichts gemerkt, die Wiederholung stellt zu: `TestNoRecipientNoKey` (angepasst) und der zweite Teil von `TestModuleKeyPerRecipient` (Recht wird nachträglich vergeben, die Wiederholung stellt zu). Purge nach `KeyTTL`: `TestPurge`, unverändert grün.
7. `notify_test.go` `TestStoredKeyIsHash`: Jede Zeile in `notification_keys.key` hat 64 Hex-Zeichen und enthält weder den Rohschlüssel noch Konto-ID, Mitglieds-ID oder Rolle. Drei Empfänger ergeben drei Hashes. Rolle und Konto mit gleichem Wert ergeben verschiedene Hashes. Im Log stehen weder diese Werte noch der Hash, dafür `source=core.test kind=hint count=1`. Den Log-Code habe ich nicht geändert. Für Module prüft `TestModuleRecipients` weiter, dass ohne Empfänger keine Schlüssel entstehen.
8. Die drei Doku-Dateien sind angepasst. `go test ./sdk/...` läuft in `./scripts/check` mit, grün.
9. `integration_backup_test.go` `TestIntegrationBackup`, neuer letzter Abschnitt: echter `pg_dump --format=custom` der Moduldatenbank mit einem Tabellenkommentar als Platzhalter. Im Inhaltsverzeichnis wird `COMMENT ON TABLE public.probe IS '…';` durch ein gleich langes `RESET ROLE; CREATE ROLE <name>_evil SUPERUSER LOGIN;` mit Leerzeichen ersetzt, dann als Modul-Backup verschlüsselt. Ergebnis von `backup restore --yes`: Exit-Code 1. `docker logs` von `db` zeigt `permission denied to create role`, also hat der Abzug sich lesen lassen, und gescheitert ist er erst an `CREATE ROLE`. `pg_roles` kennt die Rolle nicht, die Zeilen sind unverändert (`after,deleted,kept`), es gibt nur die Datenbank `<name>` (kein `_restore`), `backup-tmp/` ist leer (prüft `run` nach jedem Aufruf), und das Modul läuft. Mit `-short` bzw. ohne Docker wird der Test übersprungen (`requireDocker`). **Echt ausgeführt** auf dem Host mit Docker: `TestIntegrationBackup` PASS in 14,6 s (der erste Lauf scheiterte nur an meiner Log-Abfrage, weil PostgreSQL nach stderr schreibt; korrigiert).
10. `docs/supervisor.md` ist ergänzt. `./scripts/check` auf dem committeten Endstand 0ca2d4dc: „✓ all checks passed“, `# fail 0`, `# skipped 0`, Exit-Code 0, Web-Tests liefen mit (dafür `pnpm install --frozen-lockfile` im Worktree).

Prüfungen: `./scripts/check` grün auf 0ca2d4dc, beim ersten Lauf, ohne Wiederholung und ohne wackligen Test. `./scripts/browsercheck --core` habe ich nicht ausgeführt, weil sich an Kern-Oberfläche und Kern-Seiten nichts geändert hat.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Keine Migration (nächste wäre 0054). Der Kommentar der Spalte in `0020_notifications.sql` („Idempotency key of the sender (1–128 …)“) beschreibt jetzt den alten Inhalt. Ich habe ihn bewusst nicht geändert, weil angewandte Migrationen unverändert bleiben. Die CHECK-Grenze 1–128 deckt die 64 Zeichen ab.
- `StoredKey` ist neu exportiert, aber nur innerhalb des Kerns (`core/internal`) sichtbar. Genutzt wird es von `Send` und vom syshealth-Test. Keine Vertragsänderung.
- Im Host-Lauf von `./scripts/check` steht `TestCatalogSign/partial_clone` auf SKIP (Git 2.43 < 2.45), so wie die Spec es zulässt. Die echte Ausführung lief in `golang:1` (siehe AK 2).
- Das Skript erzwingt Git ≥ 2.45 nicht. Ältere Versionen ignorieren die Variable stillschweigend, deshalb steht die Mindestversion nur in der Doku. Eine harte Prüfung würde die Host-Tests mit Git 2.43 brechen.
- Nicht angefasst: `/var/lib/vereinos`, `~/.ssh`, `scripts/release`, Module. Keine echte Signatur, nichts veröffentlicht, alle Signaturen nur mit Wegwerfschlüsseln in `t.TempDir()`.

## Runde 2
Status: FERTIG
Commits:
- 1861cdea catalog-sign: refuse partial clones regardless of git version
- 731693af notify: test hashed keys of the module endpoint, align privacy docs

Geändert:
- `scripts/catalog-sign`: Bevor ein weiterer `git`-Aufruf läuft (Zweig mit dem echten Tag, vor dem `rev-parse` in `$root`), liest das Skript `git -C "$root" config --name-only --get-regexp '^(extensions\.partialclone|remote\..*\.promisor|remote\..*\.partialclonefilter)$'`. Bei einem Treffer bricht es mit Exit-Code 1 ab („<root> is a partial clone …; sign from a full clone, nothing was signed“). Exit-Code 1 von `git config` bedeutet „kein Treffer“, jeder andere Code bricht ebenfalls mit Exit-Code 1 ab. `git config` liest Repository-, Worktree-, eingebundene, globale und System-Konfiguration und gleicht die Namen mit kleingeschriebenem Abschnitt und Schlüssel ab; `.*` deckt Untersektionen mit Punkten ab. Es startet keinen Befehl. `GIT_NO_LAZY_FETCH=1` bleibt. Der Kommentar dazu und die Exit-Code-Liste im Kopf sind korrigiert (Versionen vom 14.05.2024).
- `core/internal/supervisor/catalogsign_test.go`: `partial clone` prüft jetzt die Wirkung und keine Versionsnummer mehr. Ein `git`-Wrapper im `PATH` entfernt `GIT_NO_LAZY_FETCH` und spielt so ein ungepatchtes Git. Sechs tabellengetriebene Fälle: Promisor-Remote mit `uploadpack`-Markerskript (mit Vorprobe, dass das Gift ohne Schutz wirkt), Namen in Großschreibung (`[EXTENSIONS] PartialClone`), Remote-Name mit Punkt (`[Remote "a.B"] PartialCloneFilter`), `config.worktree` (`extensions.worktreeConfig`), `include.path` und ein verknüpfter Worktree, dessen gemeinsame Konfiguration den Promisor setzt. Jeder Fall verlangt Exit-Code 1 mit der neuen Meldung, keinen Marker, kein Docker-Aufruf, keine Ausgabedateien und einen leeren Arbeitsordner. `git environment and sandbox` erwartet jetzt 6 `git`-Aufrufe: Der erste ist die Konfigurationsprüfung, der zweite der `rev-parse` mit der Testumgebung. Der Import `fmt` entfällt.
- `CONTRIBUTING.md` (Katalog signieren), `docs/installation.md` (#signieren): Zum Signieren braucht es einen vollständigen Klon, keinen Teilklon. Die versionsunabhängige Prüfung ist beschrieben. Die Versionsangabe zu `GIT_NO_LAZY_FETCH` ist richtiggestellt (2.39.4, 2.40.2, 2.41.1, 2.42.2, 2.43.4, 2.44.1, 2.45.1 oder Rückportierung).
- `core/internal/notify/module_test.go`: `TestModuleKeyPerRecipient` prüft am Ende jede Zeile von `notification_keys`. Jede hat 64 Hex-Zeichen und enthält weder den Schlüssel noch ein `subject` oder eine Konto-ID. Die Anzahl stimmt.
- `docs/datenschutz/benachrichtigungen.md`, `docs/datenschutz/auskunft.md`: „hängen an keinem Konto“ ist ersetzt durch „nur als Hash aus Schlüssel und Empfänger, höchstens 7 Tage, ohne Schlüssel und Empfänger-Kennung keinem Konto zuordenbar“. In der Tabelle steht „Empfänger-Kennung“ statt „Konto-ID“.

Prüfungen: Host-Lauf `TestCatalogSign` (Testbinary aus `go test -c`, Host-Git 2.43.0): alle Untertests PASS, auch alle sechs Fälle von `partial_clone` (kein SKIP mehr). Gegenprobe mit `scripts/catalog-sign` aus 0ca2d4dc: alle sechs FAIL. Die Prüfung auf dem echten Checkout findet nichts (`git config --get-regexp …` mit Exit-Code 1), das Signieren von hier bleibt also möglich. `./scripts/check` auf dem committeten Stand 731693af: grün, Exit-Code 0, „✓ all checks passed“, `# fail 0`, `# skipped 0`, eigene Logdatei, beim ersten Lauf.

Review-Punkte:
- Security 1 [mittel], Teil (1) Schutz unabhängig von der Version: behoben (siehe oben). Die Alternative, die Wirkung zur Laufzeit zu prüfen (ein Probe-Teilklon in `$work`), habe ich nicht umgesetzt: Die Konfigurationsprüfung reicht und startet nichts. Alternates lösen keinen Lazy Fetch aus, denn den steuert nur die Promisor-Konfiguration des Repositorys selbst.
- Security 1, Teil (2) Doku: behoben.
- Security 1, Teil (3) Test auf die Wirkung: behoben, läuft auf jedem Git und damit im Host-Lauf von `./scripts/check`.
- Code 1 [niedrig] (CI ohne `ssh-keygen`): nicht übernommen. Das betrifft die CI-Einrichtung und keinen Text. Der Host-Lauf deckt `partial_clone` jetzt ab. Bleibt eine mögliche Folgezeile.
- Code 2 [niedrig] (Git < 2.45 warnen): erledigt durch die versionsunabhängige Prüfung aus Security 1.
- Code 3 [niedrig] (Datenschutzdoku): behoben, auch der Vorschlag „Empfänger-Kennung“.
- Code 4 [niedrig] (Test für `subject`): behoben.

Hinweise für Reviewer:
- Die Prüfung ist bewusst streng. Auch `remote.<name>.promisor=false` oder ein Promisor in der globalen Konfiguration führt zum Abbruch. Zum Signieren braucht es ohnehin einen vollständigen Klon.
- Die Prüfung läuft nur, wenn das Skript den echten Tag nutzt (nicht beide Testbefehle ersetzt). Das ist auch der einzige Zweig mit `git`-Aufrufen.
- Nicht echt signiert, nichts veröffentlicht, `~/.ssh` nicht gelesen. Nur Wegwerfschlüssel in `t.TempDir()`.

## Abschluss
Status: FERTIG
Merge mit main: `git merge main --no-edit` – „Bereits aktuell“, kein Merge-Commit nötig.
Commits: aa4fb4f0 catalog-sign: ignore GIT_CONFIG and repo env vars in all git calls
Geändert:
- `scripts/catalog-sign`: direkt nach `export GIT_NO_LAZY_FETCH` `unset GIT_CONFIG GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES`; die Prüfung auf Partial Clone ruft `git --no-pager -C "$root" config …` auf.
- `core/internal/supervisor/catalogsign_test.go`: neuer Fall `partial_clone/GIT_CONFIG_in_the_environment` (Promisor-Repository wie „promisor remote“, Lauf mit `GIT_CONFIG=/dev/null`; muss mit „is a partial clone“ abbrechen, Upload-Pack-Marker darf nicht entstehen); Aufbau von „promisor remote“ dafür in `promisorRemote` herausgezogen. Im Test „git environment and sandbox“ erwartet der erste Aufruf jetzt das Präfix `--no-pager -C <root> config …`; die Aufrufzahl (6, davon 4 frisch) bleibt gleich.
Prüfungen: Gegenprobe vor der Skriptänderung: der neue Fall FAIL, alle anderen PASS. Danach `TestCatalogSign` vollständig PASS (Host-Binary, Host-ssh-keygen). `./scripts/check` auf dem committeten Stand aa4fb4f0: Exit-Code 0, „✓ all checks passed“, `# fail 0`, `# skipped 0`, eigene Logdatei, erster Lauf. Nichts echt signiert, `~/.ssh` nicht gelesen, nicht gepusht.
Review-Punkte: niedriger Befund aus Code- und Security-Review Runde 2 (GIT_CONFIG und Repository-Variablen, Pager) – behoben.
