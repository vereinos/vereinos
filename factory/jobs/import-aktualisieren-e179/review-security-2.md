# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 ist behoben. `DiffImport` (core/internal/members/import.go) füllt `ImportUpdate.Expect` aus demselben Register, aus dem `clubimport.Analyze` (clubimport.go:444) auch den Digest berechnet. Expect und Digest decken also dieselben Felder ab: die zugeordneten Felder und bei zugeordnetem `status` zusätzlich `left_on`. `checkUpdate` gibt `u` mit unverändertem `Expect` zurück, die Erwartung geht also nicht verloren.
- Vergleich in der Transaktion: `Store.Tx` läuft mit `BEGIN IMMEDIATE` (`_txlock=immediate`). Lesen des Registers, `Expect.holds`, `applyUpdate` und die Schreibzugriffe laufen damit unter derselben Schreibsperre, sodass zwischen Vergleich und Schreiben keine Lücke bleibt. Bei einer Abweichung gibt die Transaktion `ErrImportStale` zurück und wird zurückgerollt: kein Mitglied, keine Änderung, kein Prüfprotokolleintrag.
- Abbildung des Fehlers: `ErrImportStale` wird in clubimport/http.go auf `409 digest_mismatch` abgebildet, genau wie `ErrDigestMismatch` und `ErrNotFound`. Die Antwort enthält keine ID und keinen Wert.
- Nicht verglichen werden zwei Fälle, in denen nichts geschrieben wird: nicht zugeordnete Felder und erkannte Zeilen ohne Änderung, denn für sie entsteht kein Update. Diese Grenze ist dieselbe wie beim Digest.
- Tests: `TestRegisterChangedAfterDigest` ändert das Mitglied im Leave-Guard-Hook, also genau im kritischen Zeitfenster. Erwartet werden 409, ein unveränderter Store und kein `import.members`. Die Fälle in `TestImportUpdateRefused` („changed since the preview“, „left since the preview“) und `TestDiffImportExpectsLeavingForStatus` sind ebenfalls abgedeckt. `go test` für members, clubimport, clubexport und core/cmd/... ist grün.
- Merge 324ce1b: Ein Konflikt bestand nur in `docs/cli.md` (Doku). Beide Zeilen sind übernommen, der Hinweis zu `vos export` von main bleibt erhalten („unknown kind … or not allowed“ verrät keine fremden Arten). Im Prüfprotokoll-Dokument stehen der Absatz zu `export.module` von main und die Import-Aktionen aus dem Branch nebeneinander. Der kombinierte Diff zeigt keine Konfliktauflösung in `core/` oder `web/`, die automatisch gemergten Code-Dateien (clubexport, modcall, manifest, vos) stammen unverändert aus main.
- Logs, Datensparsamkeit, Lieferkette: Das Commit bringt keine neuen Logzeilen, keine neue Datenart und keine neue Abhängigkeit.

Urteil: OK
