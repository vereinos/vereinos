# Code-Review Runde 3
Prüfungen: ./scripts/check – grün („all checks passed“, shellcheck sauber, web übersprungen).
Host-Test TestCatalogSign (VOS_TEST_RELEASE_SIGN=1, -test.v, Binary per go test -c): 29 PASS, 0 SKIP, 0 FAIL. floor_tag mit echtem Tag und Docker: PASS (5,15 s). floor_sources/filter und floor_sources/replace: PASS.

Geprüft (eigener Versuch mit Git 2.43): Fetch mit --depth=1 --no-tags aus einem Worktree-Checkout, aus einem flachen Klon und mit annotiertem Tag funktioniert. Der annotierte Tag wird über `^{commit}` auf den Commit geschält, der Abgleich mit catalog-floor greift. Fehlender Tag: Fetch scheitert mit Exit 128, das Skript meldet "fetching the tag ... failed" und beendet mit Exit 1 wie dokumentiert (die Git-Meldung steht davor). Aufräumen: `$work/git` und das Tar werden entfernt, der Rest über den EXIT-Trap. Die Tests prüfen jeweils zuerst, dass die Vergiftung bei einfachem `git archive` wirkt, und danach das Verhalten (go.mod wie committet, Markierungsdatei fehlt, `$TMPDIR` leer). Die Doku stimmt mit dem Verhalten überein.

## Befunde
1. [niedrig, Kleinkram] CONTRIBUTING.md – Eine Git-Mindestversion steht nicht dort. Die Schalter sind alt (`--template=`, `--depth`, `--no-replace-objects`). `GIT_CONFIG_GLOBAL` braucht Git 2.32 und wird bei älterem Git ignoriert. Das schadet nicht, weil `HOME` und `XDG_CONFIG_HOME` ebenfalls auf den leeren Ordner zeigen. → Optional einen Satz zur getesteten Version (2.43) ergänzen.
2. [niedrig, Kleinkram] scripts/catalog-sign, Kopfkommentar – Die Zeile "input and only a throwaway state directory writable. Everything lives in a fresh directory under $TMPDIR" ist nach dem Umbruch zu lang. → Neu umbrechen.
3. [niedrig, Kleinkram] Git Bash und macOS sind weiterhin nicht ausgeführt (wie im Build vermerkt). Der Pfad `$work/home/[geschwärzt]` ist plausibel portabel. Kein Handlungsbedarf.

Keine Befunde der Schwere hoch oder mittel.
Urteil: OK
