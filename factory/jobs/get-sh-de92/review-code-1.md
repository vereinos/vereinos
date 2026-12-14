# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (selbst im Worktree gelaufen: `sh -n get.sh`, ShellCheck per Docker, `TestGetSh` mit dem `ssh-keygen` des Hosts; ohne `ssh-keygen` überspringt `needTools` sauber, auf dem Host schlägt es mit `VOS_TEST_RELEASE_SIGN` fehl statt zu überspringen).

Geprüft: POSIX-sh-Verhalten (dash), Fehlerpfade und Exit-Codes, Tests, `scripts/release`, `scripts/check`, Stimmigkeit der Doku. Alle neun Akzeptanzkriterien und der Nachtrag sind erfüllt.

Zu `get.sh` im Einzelnen:
- `main` steht in der letzten Zeile. Der Rest des Skripts ist bei `curl | sh` schon gelesen, wenn `main` läuft. Stdin wird dann nirgends mehr gebraucht, und `apt-get` bekommt `/dev/null`.
- `fail` beendet in `||`-Listen mit `exit 2`. Die Pipeline in `check_sum` scheitert bei fehlender Zeile an `sha256sum -c`.
- Die `trap`-Reihenfolge ist richtig: `exit 2` bei Signalen löst die EXIT-Aufräumung aus. Der Exit-Code von `install.sh` wird durchgereicht.
- `have_tty` öffnet `/dev/tty` wirklich. Der Test läuft unter `setsid` und bildet das ab.

## Befunde
1. [niedrig] packaging/get.sh:13 – Die Kommentarzeile ist viel länger als die übrigen (ca. 120 Zeichen), der Umbruch ging beim Einfügen des apt-Satzes verloren → Absatz neu umbrechen.
2. [niedrig] packaging/get.sh:89 – `-y` wird als Kurzform akzeptiert, steht aber weder in der Spec noch in `usage` → entweder in `usage` nennen oder streichen. Das passt zu `install.sh`, ist also harmlos.
3. [niedrig] docs/installation.md:502 – „ändert bis dahin nichts am Server“ steht vor der Liste, die die apt-Nachinstallation nennt. Das wirkt widersprüchlich, die Einschränkung folgt erst im vierten Punkt und im Kasten → „ändert bis dahin nichts am Server (außer dem Nachinstallieren von Prüfwerkzeugen, siehe unten)“.
4. [niedrig] packaging/getsh_test.go:283 – Der Nachinstallationspfad ist nur für fehlendes `ssh-keygen` getestet. Fehlendes `curl` (Paketliste `curl ca-certificates`) hat keinen Fall, dort wäre die Erwartung `wantApt` fest verdrahtet → bei Gelegenheit einen Fall mit fehlendem `curl` ergänzen (z. B. Feld `noCurl`). Kein Blocker, die Logik ist dieselbe Schleife.
5. [niedrig] packaging/getsh_test.go:139 – Der `id`-Stub ruft `/usr/bin/id` fest auf. Das ist unter Linux und macOS richtig, aber unnötig starr → `exec id` mit dem ursprünglichen PATH oder `command -p id` würde reichen. Kein Handlungszwang.
6. [niedrig] packaging/getsh_test.go:411 – Der Sonderfall `tt.name != "first half of a download"` im Schleifenkörper ist ein Namensvergleich im Test. Besser ein Feld `anyExit bool` → lesbarer.

Ohne Befund, aber bestätigt:
- Die Mutationsprobe aus dem Bericht ist plausibel: Die Fälle „package line missing“ und „changed package“ prüfen echtes Verhalten, nämlich Exit 2, kein `install.sh`, leerer `TMPDIR` und `allowed_signers` vom Tag.
- `scripts/release`: Die Zählprüfungen vor und nach dem `sed` sind streng genug. `get.sh` steht in der `sha256sum`-Zeile. `TestGetShRelease` führt die echte `sed`-Zeile aus.
- `scripts/check`: `sh -n` und die ShellCheck-Liste sind ergänzt, `TestGetSh` steht in der Host-Testliste.
- Die Doku entspricht dem Skript: Meldungen, Exit-Codes, Fehlersuche-Zeilen und der Hinweis „ab dem ersten Release“. README ist unverändert.

Urteil: OK
