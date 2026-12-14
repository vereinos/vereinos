# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 2 (niedrig, Bestätigungsorakel in `SetThumbnail`) ist behoben. `modules/chat/internal/store/files.go` (`SetThumbnail`) fragt nicht mehr ab, ob der Inhalt schon gezählt ist, und prüft immer `usedBytes + p.Size > quota` in der Schreibtransaktion. Ob ein Inhalt neu, fremd (anderes Konto, anderes Gespräch) oder eigen ist, ändert die Antwort bei vollem Kontingent nicht mehr: Es kommt immer `507 quota_exceeded` mit gleichem Body. Das deckt `TestPreviewQuota` für alle drei Fälle ab. Laut build.md schlägt der Test mit dem alten Code fehl. Im Fehlerfall löscht `Keep` die neue Datei weiterhin über `HasBlob`, einen schon vorhandenen Inhalt lässt es stehen. Die Antwort an den Client ist dieselbe, und in `blobFiles` bleiben die 2 erwarteten Inhalte.
- Die Prüfung ist jetzt strenger als die tatsächliche Belegung: Ein schon gespeicherter Inhalt und ein ersetztes eigenes Vorschaubild zählen beim Prüfen mit. Das ist gewollt, sicher (fail-closed) und dokumentiert. Eine Überbuchung entsteht dadurch nicht.
- Der indirekte Kanal über die Dublettenzählung beim Upload steht jetzt als Restrisiko „Dubletten über das Kontingent“ in `docs/datenschutz/chat.md`. README und Verarbeitungsverzeichnis beschreiben `507` beim Vorschaubild richtig.
- Oberfläche: `send` in `web/chat/src/lib/chat.ts` lehnt mit `failed_files` ab, solange ein Chip einen Fehler hat, und der Composer sperrt den Button. Das ist reine UX, der Server prüft Eigentum und Zustand der Anhänge weiterhin selbst. `isImage` nutzt einen verankerten regulären Ausdruck ohne verschachtelte Quantoren (kein ReDoS). Die Funktion steuert nur den EXIF-Hinweis, nicht Typ oder Auslieferung, denn der Server erkennt den Typ weiter nur am Inhalt. Die neuen i18n-Texte setzen nur `count` ein, also keine Daten von Nutzern.
- Merge `2d57525`: Er lief ohne Konfliktauflösung. `git diff main...HEAD` enthält nur Chat-Dateien (`modules/chat`, `web/chat`, Chat-Doku), die Imkerei-Dateien stammen unverändert von main.
- Lieferkette: Es gibt keine neuen Abhängigkeiten. Im Diff stehen keine Geheimnisse, und es gibt keine neuen Log-Felder.
- Grün sind `./scripts/go-run go test -count=1 ./modules/chat/...` (darin `internal/api`) und `vitest run src/files.test.tsx` (33 Tests).

Urteil: OK
