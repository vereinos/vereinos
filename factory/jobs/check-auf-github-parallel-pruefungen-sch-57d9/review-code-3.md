# Code-Review Runde 3
Prüfungen: gezielt in `packaging` (auf Wunsch kein volles ./scripts/check) – gofmt, vet (Linux und GOOS=windows), alle Tests des Pakets grün

Stand: nur Commit 0af7f0b23 (`packaging/workflow_test.go`). `TestPartCalls` nutzt jetzt `needSh` wie die anderen `sh`-Tests und läuft damit nicht unter Windows; unter Linux läuft er weiter (PASS, nicht übersprungen). `exec.Command("sh", ...)` ist gleichwertig zum bisherigen `LookPath`-Pfad. `exec` und `runtime` sind unverändert sauber eingebunden. Damit ist der Befund aus Runde 2 behoben.

## Befunde
Keine.

Urteil: OK
