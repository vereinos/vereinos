# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- `core/internal/modsetup/modsetup.go` `closed`-Flag: wird in `Close` unter `mu` gesetzt, bevor `cancel` und `Wait` laufen; `start` prüft es unter demselben Mutex (alle Aufrufer `Status`, `Refresh`, `RefreshAll` über `Refresh` und die `again`-Folge in `run` halten `mu`). Damit kann nach `Close` kein `running.Add` mehr auf `running.Wait` folgen und kein Abruf mehr auf einen geschlossenen Store oder ein Modul treffen. Ein nach `Close` abgewiesener `start` setzt `fetching` nicht, ein laufender Abruf setzt es in `run` zurück; kein hängender Zustand, kein Leck von Goroutinen. `Status` liefert nach `Close` nur noch den zuletzt bekannten, geprüften Stand.
- Kein neuer Eingang und keine neue Ausgabe: Aufruf-Token, Zeitlimit 8 s, 4 KiB, `ValidateSetup`, `Disturbed` und Logs ohne Antwortinhalt sind unverändert gegenüber Runde 1.
- `TestNoCallAfterClose` prüft, dass nach `Close` weder `Status` (veralteter Eintrag), `Refresh` noch `RefreshAll` einen Aufruf auslösen; `go test` für `modsetup`, `modules`, `cmd/vos-core` grün, `go vet` sauber.
- `web/app` `SetupNowLink`/`SetupEntry`: nur andere i18n-Schlüssel je Zustand; `href` bleibt der Server-Wert `setup.url`, der nur mit Recht geliefert wird; Modulname über i18n-Interpolation und React-Textknoten (kein `dangerouslySetInnerHTML`).
- `web/ui` `SetupWizard`: `hint` jetzt Pflicht und als React-Knoten gerendert, keine HTML-Einbettung.
- Locales de/en und Doku (`docs/hilfe`, `sdk/pflicht-endpunkte.md`, `docs/schreibtisch.md`): nur Texte, keine Interna, keine personenbezogenen Daten.
- Lieferkette: keine Änderung an `go.mod`, `go.sum`, `package.json` oder Lockfile.
- DSGVO: keine neue Datenart, keine Migration, nichts je Person.
Urteil: OK
