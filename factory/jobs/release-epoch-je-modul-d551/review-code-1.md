# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (# pass 59, # fail 0, # skipped 0)

## Befunde
(keine)

## Geprüft
- `module_epoch` in `scripts/release` liest die Pfade aus `modules/<id>/Dockerfile.inputs` (literal + `!<glob>` als `:(exclude,glob)`), begrenzt auf höchstens die HEAD-Epoche, bricht bei fehlender/leerer Liste und flachem Clone ab (`git rev-parse --is-shallow-repository`, vor der SOURCE_DATE_EPOCH-Berechnung platziert). `build_image` übergibt `$mepoch` sowohl als Umgebungsvariable als auch als Build-Arg; Paket/Programme/SBOM behalten weiter die HEAD-Epoche (`SOURCE_DATE_EPOCH`), BUILDINFO bekommt `Source-Date-Epoch-Module-<id>`.
- `packaging/epoch_test.go`: `TestDockerfileInputs` prüft für jedes Modul mit `image`, dass jede COPY-Quelle (ohne `--from`) abgedeckt ist, kein Eintrag überzählig ist, jede `!`-Zeile in `Dockerfile.dockerignore` steht und jeder Pfad existiert; `TestCheckBuildInputs` deckt die Fehlerfälle tabellengetrieben ab (fehlende Quelle, zu enger Eintrag, überflüssiger Eintrag, nicht existierender Pfad, nicht ignorierte Exclusion, Glob/Pathspec-Magie, trailing space, mehrzeilige/JSON-COPY, eigenes Dockerfile als COPY-Quelle). `TestReleaseModuleEpoch` führt `module_epoch` mit einer Git-Attrappe aus und prüft die genauen `git log`-Argumente, CRLF-Handling, Kommentarzeilen, Begrenzung auf HEAD und die drei Fehlerfälle (keine Datei, nur Kommentare, kein Commit) – deckt AK 3 ab.
- Manuell nachvollzogen (AK 1/2, siehe build.md): zwei `--no-publish`-Läufe auf verschiedenen Commits ohne Bau-Eingaben-Änderung liefern identische Modul-Digests; ein Commit an `modules/chat/README.md` ändert nur den chat-Digest, nicht den von imkerei.
- Zusätzlich selbst verifiziert: nach einem `git merge --no-ff` des Feature-Branches in `main` liefert `git log -1 --format=%ct HEAD -- modules/chat/Dockerfile.inputs` denselben Wert wie vor dem Merge (1794831691) – ein Merge-Commit ändert die Epoche eines unveränderten Moduls nicht.
- `Dockerfile.inputs`/`Dockerfile.dockerignore` von chat und imkerei händisch gegen die jeweiligen `Dockerfile`s abgeglichen: alle COPY-Quellen (go.mod, go.sum, LICENSE, sdk/vosauth, packaging/notices, packaging/sbom, modules/<id>, web/*) sind erfasst, alle `!`-Exclusions passen zu den Allowlist-Ignores.
- Einmalige Versionserhöhung (chat → 2026.11.5, imkerei → 2026.11.4) konsistent gespiegelt in `module.json`, `mcptool_test.go`, Dockerfile-Kommentaren, README; `packaging/module-images.json` korrekt auf `{}` geleert (Pins passten nicht mehr zur neuen Version), `TestModuleImages`/`checkPins` akzeptiert das leere Objekt.
- `pins_test.go` an das neue `--build-arg "SOURCE_DATE_EPOCH=$mepoch"` angepasst.
- Doku (`docs/installation.md`, `CONTRIBUTING.md`) beschreibt die neue Epochen-Regel, den flachen-Clone-Abbruch und wann eine Modulversion steigen muss; Anker `#modul-image-festlegen` existiert.

Urteil: OK
