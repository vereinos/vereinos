# Spec: wiki-sync mit fester Projektidentität (Fehler aus dem ersten Einsatz, 2026-12-15)

Fehler: `scripts/wiki-sync` committet im Temp-Klon des Wikis. Dort gibt es keine Git-Identität ("Identität des Autors unbekannt", Meldung `git commit gescheitert`), weil der Klon die Einstellung des Repos nicht erbt und der Maintainer keine globale hat.

## Soll
- Der Commit im Wiki-Klon nutzt immer die feste Projektidentität: Name `VereinOS`, E-Mail `kontakt@vereinos.org` (die öffentliche Projektadresse), für Autor und Committer. Umsetzung: `git -c user.name=… -c user.email=… commit` (oder gleichwertig), unabhängig von der Konfiguration des Benutzers. Umgebungsvariablen GIT_AUTHOR_*/GIT_COMMITTER_* dürfen die Identität übersteuern (git-Standard), das Skript löscht sie nicht.
- Damit kommt nie die private Adresse des Maintainers in die öffentliche Wiki-Historie; das steht als Kommentar im Skript (Warum).
- Commit-Nachricht des Wiki-Commits bleibt klar und ohne private Daten (Version/Commit der Quelle darf drin stehen, kurzer Hash).
- Tests in `docs/wiki/wiki_test.go` (TestWikiSync): (a) ohne irgendeine Git-Identität in der Umgebung (HOME leer, GIT_CONFIG_GLOBAL=/dev/null, kein user.* im Repo) läuft der echte Lauf mit Bestätigung gegen ein lokales Bare-Repo durch (Testweg für „j“ wie bisher in TestWikiSync oder über die vorhandene Test-Möglichkeit; sonst den Commit-Teil gezielt prüfen), und das Wiki-Bare-Repo hat danach Autor und Committer `VereinOS <kontakt@vereinos.org>`; (b) Ist im Repo eine andere Identität gesetzt (z. B. user.email=privat@example.org), steht trotzdem die Projektidentität im Wiki-Commit.
- CONTRIBUTING.md „Wiki pflegen“: ein Satz, dass der Wiki-Commit unter `VereinOS <kontakt@vereinos.org>` entsteht.
- Alle anderen Schutzmaßnahmen unverändert (Zugangsdaten-Ablehnung, Symlinks, fab scan, Bestätigung im Terminal, --dry-run, trap, Vorprüfung Remote-main).

## Prüfer
reviewer-security (Datenschutz der Identität), reviewer-code. Kein ux, kein ui.
## Nicht im Umfang
Kein Push ins Wiki durch Agenten.
