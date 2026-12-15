# Code-Review Runde 2
Prüfungen: ./scripts/check – grün ("all checks passed"; TestWikiSync, TestWikiPages/Links/Sidebar/Forbidden/InstallCommand, fab scan docs/wiki und shellcheck liefen mit; web übersprungen, weil pnpm fehlt)

Geprüft: Commit 45ae40411 (scripts/wiki-sync, docs/wiki/wiki_test.go, Wiki-Texte, CONTRIBUTING.md) gegen review-code-1, review-security-1 und die Spec.

## Befunde
1. [niedrig] scripts/wiki-sync:50 – Die Prüfung `[ -d docs/wiki ] || [ -L docs/wiki ]` und die Schleife über `docs/wiki/*.md` sind richtig. Verzeichnisse unter `docs/wiki/` mit anderem Namen werden nicht kopiert (`cp` nur `*.md`), das ist unkritisch → keine Änderung nötig.

## Bewertung der Runde-1-Punkte
- Security 1 (mittel, Symlinks im Klon): behoben. Die Prüfung auf Symlinks und Ordner `*.md` läuft vor Löschen und Kopieren, das Löschen trifft jetzt jeden `*.md`-Eintrag außer Ordnern. Der Test bildet den Angriff nach (Bare-Repo mit Symlink `Home.md`, mit und ohne `--dry-run`) und prüft, dass die Zieldatei unverändert bleibt.
- Security 2 (niedrig, Symlink als Quelle): behoben, im Skript (vor dem Klon) und mit Test; zusätzlich `Lstat` in TestWikiPages.
- Code 1 (git-Meldung beim Klon): Nichtübernahme ist begründet und vertretbar. Zugangsdaten sind vorher abgelehnt, die Adresse enthält nur Host und Pfad. Die Meldung von git ("Permission denied (publickey)", "Host key verification failed") ist für den Maintainer die einzige Unterscheidung zwischen fehlendem Wiki und SSH-Problem. Sicheres Herausfiltern einer beliebigen Adresse in sh wäre fehleranfällig. Der Kommentar im Skript hält das fest.
- Code 2 (LastIndex), Code 3 (git ≥ 2.32 im Kommentar): erledigt. Code 4 (Push-Test von Hand): bleibt akzeptiert.

## Wiki-Seiten und Texte
Die Änderungen an den Wiki-Seiten bestehen die Testregeln (Links, Vokabular Funktion/Zugang/Administration, Sidebar, get.sh-Adresse, "Mehr dazu" am Ende). CONTRIBUTING.md "Wiki pflegen" hat die erwartete Ausgabe in eigenen Blöcken, wie in der Spec gefordert.

Urteil: OK
