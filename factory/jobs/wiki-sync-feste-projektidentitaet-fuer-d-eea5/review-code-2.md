# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (im Worktree auf Commit 7e84ed603, `git status` sauber).

## Befunde
1. [niedrig] Befund aus review-code-1 Nr. 1 und review-security-1 Nr. 1 – behoben. Alles ist committet (Worktree sauber). `scripts/wiki-sync` setzt jetzt `user.*`, `author.*` und `committer.*` auf `VereinOS <kontakt@vereinos.org>`, mit den Werten einmal in `name`/`email`. `commit.gpgSign=false` bleibt. GIT_AUTHOR_*/GIT_COMMITTER_* gewinnen weiter. Der Kommentar nennt das Warum.
2. [niedrig] `docs/wiki/wiki_test.go` – Der neue Fall „with a private global author and committer“ ist aussagekräftig. Er setzt in der globalen Konfiguration `[author]` und `[committer]` mit verschiedenen privaten Werten, und der Test prüft Verhalten am echten Bare-Repo. Die Prüfung auf „priv“ ohne Groß-/Kleinschreibung erfasst auch `privcom@`, das die alte Prüfung („rivat“) übersehen hätte. Die Gegenprobe aus build.md (ohne die neuen `-c`-Optionen schlägt genau dieser Fall fehl) passt zur Logik: author.* und committer.* schlagen user.* seit git 2.22. Ich habe sie nicht neu ausgeführt.
3. [niedrig] Modus – Index zeigt `100755` für `scripts/wiki-sync`.
4. [niedrig] `build.md` – Abschnitt „Runde 2“ ist vorhanden und stimmt mit dem Diff überein (nur Commit-Zeile, Kommentar und Test geändert). Das Trailer-Modell (Opus 5.5) wurde in Runde 1 schon als Abweichung genannt.

Urteil: OK
