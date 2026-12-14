# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- **Befund 1 aus Runde 1 (Mandats-ID im Log) ist behoben:** Commit 02546e12 ersetzt in `modules/beitraege/internal/store/mandates.go:425` den Text `fmt.Errorf("store: mandate %s: ...", o.id)` durch `errors.New("store: orphaned mandate: last_collected_on is not a date")`. Der Text enthält keine ID mehr, und `errors` ist importiert.
- **Regressionstest:** Der neue `TestMandateLogsBrokenDate` (`internal/api/mandates_test.go`) beschädigt `last_collected_on` und ruft `/vos/erase` auf. Er erwartet 500, prüft, dass die Fehlerzeile im Log steht, und dass die Mandats-ID dort fehlt.
- **Übrige Fehlertexte in `store`/`api`:** Außer dem behobenen setzt kein Fehlertext eine Mandats-ID ein. Übrig sind nur `store.go:182` (DB-Pfad) und `validate.go:31` (Feldname). Beide enthalten keine Personendaten.
- **Restlicher Commit:** `subjects.go` ändert nur den Umbruch eines Kommentars. Funktional ändert sich nichts.
- **Tests:** `go test ./modules/beitraege/...` ist grün.
- Alle anderen Punkte sind seit Runde 1 unverändert, siehe review-security-1.md.

Urteil: OK
