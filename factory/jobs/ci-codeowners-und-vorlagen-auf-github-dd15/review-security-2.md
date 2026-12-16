# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Nur Nacharbeits-Commit 91b8a7277 geprüft.
- `.github/workflows/check.yml`: Der Tag-Name kommt aus `packaging/catalog-floor`, also aus dem PR. Er steht in Anführungszeichen, kein `${{ … }}` in der Shell, `cut -d' '` schneidet an Leerzeichen ab. Die Refspec beginnt immer mit `refs/tags/v`, daher ist kein Optionsschmuggel (`-…`) möglich. Ein manipulierter Wert ergibt höchstens eine ungültige Refspec, und der Lauf schlägt fehl. Das ist kein Umgehungsweg, denn der Check wird dann rot. Bei `pull_request` bestimmt der PR den Workflow ohnehin selbst. Weiterhin gelten nur `contents: read`, kein Token in `.git/config` und kein Zugriff auf Geheimnisse, also keine Rechteausweitung.
- `VOS_PINNED_TOOLS`: `scripts/go-run` nimmt dann immer `GO_IMAGE` per Digest, `scripts/check` nimmt shellcheck v0.11.0 per Digest. Die Weboberfläche läuft nur noch im gepinnten Node-Image von `scripts/ci`. Werkzeuge aus dem PATH des Runners werden nicht mehr benutzt. Der Schalter kann nur Prüfungen auf gepinnte Images umlenken und schaltet keine ab. Ohne Docker scheitert `go-run` laut. Die Host-Tests (`release-sign`, `catalog-sign`, `TestToolsFlow`, wiki-sync) laufen jetzt in der CI zusätzlich.
- Wächter `wfWrite`: Er fängt jetzt auch die Flow-Form `permissions: { contents: write }` und `{contents: write, issues: read}`. `run: echo write` wird nicht fälschlich gemeldet. Damit ist Befund 1 aus Runde 1 behoben.
- Wächter `wfSecrets`: Er fängt jetzt auch `toJSON(secrets)` und `secrets: inherit`. Damit ist Befund 2 aus Runde 1 behoben.
- `TestWorkflows` und `TestImagesPinned` decken jetzt auch `.github/workflows/*.yaml` ab. Eine zweite Workflow-Datei mit der Endung `.yaml` kommt also nicht mehr ungeprüft durch.
- Keine neuen Abhängigkeiten. Keine Geheimnisse oder personenbezogenen Daten im Diff.
- `go test ./packaging/ -run 'Workflow|ImagesPinned|CatalogFloor'` ist grün.
Urteil: OK
