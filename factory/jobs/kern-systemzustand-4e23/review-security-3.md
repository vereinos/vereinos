# Security-Review Runde 3
## Befunde
Keine.

## Ohne Befund geprüft
- Der niedrige Befund aus Runde 2 ist behoben (Commit 3098b3e). `statfsWithin` (core/internal/syshealth/checks.go:130-152) ist jetzt eine Methode am `Service` und führt `statfsBusy sync.Map` mit `path → *atomic.Bool`. `LoadOrStore` und `CompareAndSwap(false, true)` lassen für jeden Pfad höchstens einen offenen `Statfs` zu, auch wenn mehrere Aufrufe gleichzeitig kommen. Läuft der vorige Aufruf noch, kommt sofort `errStatfsBusy` zurück, und es wird keine Goroutine gestartet. Ein Dauerhänger belegt also höchstens einen Thread je konfiguriertem Pfad, egal wie oft der Hintergrundlauf oder „Jetzt prüfen“ läuft.
- Die Goroutine setzt das Flag nach dem Ende von `Statfs` zurück, unabhängig davon, ob der Aufrufer noch wartet. Sobald der Mount wieder antwortet, liest der nächste Lauf die Platte also normal. Der Kanal hat weiter Kapazität 1, die Goroutine endet also ohne Empfänger.
- Die Map wächst nicht ohne Grenze: Ihre Schlüssel sind nur die fest verdrahteten `opts.Disks`-Pfade (core/cmd/vos-core/syshealth_wiring.go:32). Pfade aus Anfragen kommen nicht hinein.
- Einen eigenen Zweig für `errStatfsBusy` gibt es nicht. Der Fehler landet im allgemeinen Fall `err != nil` und ergibt `unknown`/`disk_unreadable` mit `area`. Geloggt wird weiter nur `area`, kein Pfad und kein Fehlertext.
- `TestStatfsHangsOnlyOneCallPerPath` zeigt das in drei Läufen mit hängendem `Statfs`: Für jeden Pfad wird `Statfs` genau einmal aufgerufen, und jeder Lauf meldet `disk_unreadable`. Nach der Freigabe meldet die Prüfung wieder `OK`.
- Tests: `go test -count=1` ist grün für `core/internal/syshealth` und `core/cmd/vos-core`.
- Zugriff, Modulgrenzen, DSGVO, Lieferkette und Härtung sind gegenüber Runde 2 unverändert. Es gibt keine neuen Abhängigkeiten (`sync/atomic` aus der Standardbibliothek) und keine neuen Endpunkte.
Urteil: OK
