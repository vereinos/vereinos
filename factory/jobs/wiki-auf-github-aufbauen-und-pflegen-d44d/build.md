## Runde 1
Status: FERTIG
Commits: a21f58caf Add wiki sources in docs/wiki and scripts/wiki-sync
Geändert:
- `docs/wiki/*.md` (10 Seiten + `_Sidebar.md`): die neuen Wiki-Seiten auf Deutsch, mit Du-Ansprache und kurzen Sätzen, ohne H1, weil GitHub den Titel aus dem Dateinamen nimmt. Jede Seite endet mit „Mehr dazu“ und absoluten GitHub-Links.
- `docs/wiki/wiki_test.go`: TestWikiPages (inkl. „Mehr dazu“ mit Link), TestWikiLinks + TestLinkProblem/TestLinks, TestWikiSidebar, TestWikiForbidden + TestForbiddenProblems (de-Muster aus `docs/hilfe/vocabulary_test.go`), TestWikiInstallCommand, TestWikiSync (Fälle a–f, dazu „HEAD hinter origin/main“, ssh-URL mit Passwort, leeres Argument, unbekannte Option, zwei Remotes).
- `scripts/wiki-sync`: Spiegelung nach Spec. POSIX sh, nur git, Scan über `scripts/go-run`. Exit 0/1/2. `--no-pager` bei `git diff`, sonst verschluckt der Pager im Terminal die Bestätigung.
- `scripts/check`: führt `fab scan docs/wiki` aus und nimmt `scripts/wiki-sync` in die shellcheck-Liste auf. TestWikiSync läuft ohne lokales Go auf dem Host mit `VOS_TEST_WIKI_SYNC=1`. Dort schlägt der Test fehl, wenn git oder sh fehlen. Im Go-Image wird er übersprungen.
- `CONTRIBUTING.md`: neuer Abschnitt „Wiki pflegen“ unter „Maintainer und Softwarefabrik“. Mit der Ergänzung der Projektführung: Zuerst Settings → Features → Wikis einschalten, dann „Create the first page“ → „Save page“.
- `factory/scan-allow.txt`: `email kontakt@vereinos.org` mit Begründung. Ohne diese Zeile meldet `fab scan docs/wiki` die von der Spec geforderte Kontaktadresse als Treffer.
Prüfungen: ./scripts/check – grün (ohne lokales Go, im Docker-Image. shellcheck lief über Docker, web übersprungen, weil pnpm fehlt). Zusätzlich von Hand geprüft (nicht im Test): In einem lokalen Bare-Repo mit einem Pseudo-Terminal (`script`) überträgt `j` die Seiten. Es entsteht der Commit `Sync wiki from vereinos <sha>`, und ein zweiter Lauf meldet „Wiki ist aktuell“.
Review-Punkte: – (Runde 1)
Ergänzung der Projektführung: übernommen. CONTRIBUTING.md nennt als ersten Schritt, Wikis einzuschalten. Schlägt der Klon fehl, nennt die Meldung beide Gründe: Wikis nicht eingeschaltet oder erste Seite fehlt. Test c) prüft beide.
Hinweise für Reviewer:
- „Nichts wird geklont“ (b) prüft der Test indirekt: Das Ziel ist ein fehlendes Repo. Ein Klonversuch würde den Hinweis auf „Wiki pflegen“ ausgeben, und der darf nicht in der Ausgabe stehen.
- Zugangsdaten: Bei http(s) wird jede Adresse mit `@` im Host-Teil abgelehnt, bei anderen Schemata `user:pass@`. Gewöhnliche Adressen wie `ssh://git@…` und `git@host:…` gehen durch. Die Adresse erscheint in keiner Meldung.
- Ist `VOS_WIKI_REMOTE` leer gesetzt, gilt die Standardadresse. Nur ein leeres Argument ergibt Exit 2.
- Die Scan-Ausgabe wird abgefangen und erscheint nur, wenn der Scan Treffer meldet.
- Kein automatischer Test für den bestätigten Push. Er bräuchte ein Pseudo-Terminal mit zeitabhängiger Eingabe und wurde von Hand geprüft (siehe oben).
- Links: Geprüft werden Markdown-Links und bloße URLs außerhalb von Code. URLs in Code (der get.sh-Befehl, `https://verein.example/einrichten`) verlinkt GitHub nicht. Die get.sh-Adresse prüft TestWikiInstallCommand.

## Runde 2
Status: FERTIG
Commits: 45ae40411 Refuse symlinks in wiki-sync, explain terms in wiki pages
Geändert:
- `scripts/wiki-sync`: lehnt Symlinks auf beiden Seiten ab. Ist `docs/wiki` kein normaler Ordner oder eine Quelle unter `docs/wiki/*.md` keine normale Datei (Symlink), bricht es vor dem Klon ab. Enthält der Klon außerhalb von `.git` einen Symlink oder einen Ordner `*.md`, bricht es mit Exit 1 ab, bevor es etwas löscht oder kopiert. Das Löschen trifft alle `*.md`-Einträge, die keine Ordner sind. Ein Kommentar erklärt, warum die git-Meldung beim Klon stehen bleibt.
- `docs/wiki/wiki_test.go`: zwei neue Fälle in TestWikiSync. Erstens: Ein Bare-Repo mit Symlink `Home.md` auf eine Datei außerhalb ergibt Exit 1, mit und ohne `--dry-run`, und die Zieldatei bleibt unverändert. Zweitens: Ein committeter Symlink unter `docs/wiki` ergibt Exit 1. Außerdem prüft TestWikiPages, dass jede Seite eine normale Datei ist (`Lstat`). „Mehr dazu“ wird mit `LastIndex` gesucht. Der Kommentar nennt git ≥ 2.32 wegen `GIT_CONFIG_GLOBAL`.
- `docs/wiki/*.md`: Fachwörter in einfachen Worten erklärt: DNS-Einträge, root, Webkonsole (Installation), Passkey (Was-ist-VereinOS, Funktionen-und-Rechte), Store und Lastschrift (Module-und-Store), Issue (Hilfe-und-Fragen). „Tracker“ heißt jetzt „Werbe- oder Analysedienste“, „Anfrage“ ist ersetzt (Architektur). Installation nennt den Grund, das Fenster offen zu lassen. Sicherung sagt, wo man wiederherstellt (Verwaltung → Backup, laut Hilfe `backup-wiederherstellen`).
- `CONTRIBUTING.md` „Wiki pflegen“: Die erwartete Ausgabe steht jetzt in eigenen `text`-Blöcken. „Anderes Ziel“ ist ein eigener Absatz, und „Remote“ wird beim ersten Vorkommen erklärt.
Prüfungen: ./scripts/check – grün (ohne lokales Go; TestWikiSync auf dem Host mit `VOS_TEST_WIKI_SYNC=1`, shellcheck über Docker, web übersprungen)
Review-Punkte:
- Security 1 (mittel, Symlinks im Klon): behoben, mit Test.
- Security 2 (niedrig, Symlink als Quelle): behoben, mit Test im Skript und `Lstat`-Prüfung in TestWikiPages.
- Code 1 (niedrig, git-Meldung beim Klon): Begründung, warum nicht übernommen: Zugangsdaten sind zu diesem Zeitpunkt schon abgelehnt, die Adresse ist also nur Host und Pfad. Ohne die Meldung von git (etwa „Permission denied (publickey)“ oder „Host key verification failed“) sähe der Maintainer nicht, ob das Wiki fehlt oder der SSH-Zugang hakt. Das Herausfiltern einer beliebigen Adresse in sh wäre nicht einfach. Ein Kommentar im Skript hält das fest.
- Code 2 (LastIndex): behoben. Code 3 (git ≥ 2.32): im Test-Kommentar festgehalten. Code 4 (Push-Test): wie in Runde 1 von Hand geprüft. Die Spec fordert ihn nicht, und das Review hält das für ausreichend.
- UX 1–7, 9, 10: behoben (siehe oben). UX 8 (Leiste rechts gibt es nur im Wiki): nichts zu tun, die Seiten sind für das Wiki geschrieben.
Hinweise für Reviewer:
- Die Symlink-Prüfung im Klon läuft vor dem Löschen. Bei einem Treffer bleibt der temporäre Klon unverändert und wird vom `trap` entfernt.
- Bei einer Quelle, die ein Symlink ist, endet das Skript schon vor dem Klon, und `fab scan` läuft nicht.
