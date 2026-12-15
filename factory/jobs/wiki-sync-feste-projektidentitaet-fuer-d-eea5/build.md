## Runde 1
Status: FERTIG
Commits: 0dc5d8f48 Commit wiki syncs under the fixed project identity
Geändert:
- `scripts/wiki-sync` – Commit im Wiki-Klon mit `git -c user.name=VereinOS -c user.email=kontakt@vereinos.org -c commit.gpgSign=false commit …`, Kommentar zum Warum (öffentliche Historie, Klon ohne eigene Identität, GIT_AUTHOR_*/GIT_COMMITTER_* gewinnen weiter). Modus bleibt 100755. Sonst nichts geändert.
- `docs/wiki/wiki_test.go` – neuer Fall „confirmed sync commits as the project“ in TestWikiSync: echter Lauf mit Antwort `j` über ein Terminal von `script(1)` gegen ein lokales Bare-Repo, ohne jede Identität (leeres HOME, `GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_NOSYSTEM=1`, ohne GIT_AUTHOR_*/GIT_COMMITTER_*/EMAIL), mit privater Identität im Repo und mit privater globaler Identität samt `commit.gpgSign=true`. Prüft Autor und Committer `VereinOS <kontakt@vereinos.org>`, dass „privat“ nirgends in der Wiki-Historie steht, und die Nachricht `Sync wiki from vereinos <kurzer Hash>`.
- `CONTRIBUTING.md` – „Wiki pflegen“: ein Satz zur Identität `VereinOS <kontakt@vereinos.org>`.
Prüfungen: ./scripts/check – grün (TestWikiSync auf dem Host mit VOS_TEST_WIKI_SYNC=1, alle Fälle PASS).
Review-Punkte: keine (Runde 1).
Hinweise für Reviewer:
- Über die Spec hinaus: `-c commit.gpgSign=false`. Grund: Hat der Maintainer global Signieren eingeschaltet, käme sonst seine persönliche Signatur (Schlüssel, ggf. Benutzer-ID) in die öffentliche Wiki-Historie, oder der Commit scheiterte ohne Schlüssel. Der dritte Testfall deckt das ab.
- Gegenprobe gemacht: ohne die `-c`-Optionen schlagen alle drei Fälle mit „Identität des Autors unbekannt“ fehl; ohne `commit.gpgSign=false` nur der Fall mit globaler Signatur.
- Die Terminal-Bestätigung (`[ -t 0 ]`) bleibt unverändert; der Test erzeugt das Terminal mit `script` (util-linux: `-qec`, macOS/BSD: `-q /dev/null`). Ohne `script` oder auf anderen Systemen wird nur dieser Fall übersprungen.
- Schutzmaßnahmen aus den Vorjob-Reviews unverändert (Diff am Skript betrifft nur die Commit-Zeile): Zugangsdaten-Ablehnung, Symlink-Prüfungen, fab scan, Bestätigung, --dry-run, trap, Vorprüfung Remote-main. Kein Push ins echte Wiki; Tests nur gegen Bare-Repos im Temp-Verzeichnis.
- Trailer im Commit: `Co-Authored-By: Claude Opus 5.5` (tatsächliches Modell) statt des im Auftrag genannten „Sonnet 5.5“.

## Runde 2
Status: FERTIG
Commits: 7e84ed603 Also pin author.* and committer.* for the wiki commit
Geändert:
- `scripts/wiki-sync` – Commit setzt zusätzlich `-c author.name/author.email/committer.name/committer.email` auf `VereinOS`/`kontakt@vereinos.org` (Werte einmal in `name`/`email`); Kommentar nennt den Grund (author.*/committer.* schlagen user.*). GIT_AUTHOR_*/GIT_COMMITTER_* gewinnen weiter. Modus 100755, sonst nichts geändert.
- `docs/wiki/wiki_test.go` – neuer Fall „with a private global author and committer“ (globale `[author]` und `[committer]` mit privaten Namen und Adressen); die Prüfung der Historie sucht jetzt ohne Groß-/Kleinschreibung nach „priv“, damit auch `privcom@example.org` auffällt.
Prüfungen: ./scripts/check – grün (TestWikiSync auf dem Host, alle Fälle PASS).
Review-Punkte:
- review-security-1, Befund 1 (mittel, author.*/committer.* vor user.*): behoben. Gegenprobe: ohne die neuen `-c`-Optionen schlägt der neue Fall fehl (`Privat <privat@example.org>` / `Privat-Arbeit <privcom@example.org>`), die übrigen Fälle bleiben grün.
Hinweise für Reviewer: Diff am Skript betrifft nur die Commit-Zeile und ihren Kommentar; alle übrigen Schutzmaßnahmen unverändert.
