## Runde 1
Status: FERTIG
Commits: d243b89 release: per-module SOURCE_DATE_EPOCH for module images
Geändert:
- `modules/chat/Dockerfile.inputs`, `modules/imkerei/Dockerfile.inputs` (neu): die eine Stelle je Modul mit den Bau-Eingaben (jede COPY-Quelle, Modulordner samt Dockerfile/.dockerignore; `!<glob>` lässt Tests/Testdaten weg, die Dockerfile.dockerignore ausschließt)
- `scripts/release`: Funktion `module_epoch` (`git log -1 --format=%ct HEAD -- :(literal)<pfad>… :(exclude,glob)<glob>…`, höchstens HEAD-Zeit), `build_image` nutzt `$mepoch` für Umgebung und Build-Arg, BUILDINFO-Zeile `Source-Date-Epoch-Module-<id>`, Abbruch bei flachem Clone; Paket/Programme/SBOM behalten die HEAD-Epoche
- `packaging/epoch_test.go` (neu): TestDockerfileInputs (jede COPY-Quelle ohne --from abgedeckt, Dockerfile/.dockerignore abgedeckt, kein überzähliger/fehlender Eintrag, jedes `!` steht in Dockerfile.dockerignore), TestCheckBuildInputs (Tabelle mit Fehlerfällen), TestReleaseModuleEpoch (führt `module_epoch` mit Git-Attrappe aus: Pfadspezifikationen, CRLF, Kommentare, Begrenzung auf HEAD, Fehlerfälle)
- `packaging/pins_test.go`: erwartet jetzt `--build-arg "SOURCE_DATE_EPOCH=$mepoch"`
- `modules/chat/module.json` → 2026.11.5, `modules/imkerei/module.json` → 2026.11.4; gespiegelt in `modules/imkerei/internal/api/mcptool_test.go`, `modules/chat/README.md`, Beispielkommentaren der Dockerfiles
- `packaging/module-images.json` → `{}`: Pins der alten Versionen passen nicht mehr zur Version (pins_test), neue Digests gibt es erst mit dem nächsten Release; so wie CONTRIBUTING.md es für Versionserhöhungen vorsieht („bis zur Veröffentlichung entfernen“)
- `docs/installation.md` (Modul-Images: eigene Epoche je Modul, Dockerfile.inputs, BUILDINFO, flacher Clone), `CONTRIBUTING.md` (Modul-Image festlegen: wann die Modulversion steigt)
Prüfungen: ./scripts/check – grün (inkl. web: # pass 59, # fail 0, # skipped 0; ssh-keygen-Tests liefen)
AK 1/2 (Wegwerf-Clone, `./scripts/release --no-publish`, nichts gepusht, kein docker login):
- d243b89 (dieser Commit): chat sha256:13391857…5853, imkerei sha256:1825a7aa…98c8, beide Epoche 1794831691
- + Commit nur `docs/`: chat und imkerei identisch (Epoche 1794831691, HEAD-Epoche 1794833613) → AK 1
- + Commit an `modules/chat/README.md`: chat neu sha256:e50a130f…2685 (Epoche 1794833730), imkerei unverändert sha256:1825a7aa…98c8 → AK 2
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Die Epoche ist Committer-Zeit des letzten Commits auf den Pfaden. Wird der Job-Branch per Rebase/Squash statt Merge übernommen, ändert sich diese Zeit; die neuen Versionen sind aber noch unveröffentlicht, das ist also unkritisch.
- Unterliste in Dockerfile.inputs wäre nicht gefährlich (geänderter Inhalt ändert den Digest trotzdem, Release bricht vor Push ab), Überliste erzwingt nur unnötige Versionserhöhungen; der Test erzwingt beides genau.
- Die Paket-Pins für chat/imkerei fehlen bis zum nächsten Release (Katalog-Install meldet bis dahin `not_pinned`); das nächste `scripts/release` schreibt sie und fordert zur Übernahme per PR auf.
- Ein neues `BUILDKIT_IMAGE` ändert alle Modul-Digests ohne Eingabeänderung (in CONTRIBUTING.md vermerkt).
