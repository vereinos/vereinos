# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Halterin-Name: `apiaryOut` (modules/imkerei/internal/api/apiaries.go) setzt `ownerName` nur bei Rolle ungleich `OWNER` und nur aus `snap.Name(OwnerSub)` (nil-sicher). `OwnerSub` steht in keinem JSON-Feld, auch die Golden-Dateien enthalten nur `ownerName`. POST, PATCH und DELETE geben `nil` mit. Den Namen sieht nur, wer den Stand über `accessCTE` erreicht, also bei aktiver Freigabe und frischem Verzeichnis. Ohne frisches Verzeichnis ist `Shares` false: Der Stand liefert 404 und damit keinen Namen. `GET /api/directory` bleibt unverändert.
- `listApiaries`: `HasShares` ist eine parametrisierte EXISTS-Abfrage nur auf die eigene `sub`. Ohne Freigaben läuft die Abfrage mit `store.Owner(sub)`, also nur mit eigenen Ständen (fail-closed). Mit Freigaben bestimmt `fresh` aus `Current` den Zugriff, wie bisher `s.actor`. Den Zugriff ändert das nicht.
- IndexedDB: `saveApiaries` übernimmt nur `{id, name, role}`, `roundOnly` nur `{id, name}` des Stands. Es gibt keinen Persister für React Query. `useKeeperLots` hat `gcTime: 0` und schreibt keinen Schnappschuss.
- Endpunkt `GET /api/apiaries/{id}/treatment-lots`: `apiRight(RightWrite, …)` prüft Sitzung und Kernrecht. Die Rolle am Stand prüft der Server über `keeperFor(…, RoleEditor)`. Ohne Zugang gibt es `ErrNotFound` (404), für `VIEWER` `ForbiddenError` (403). OWNER und EDITOR sind erlaubt. Für die Postensuche zählt nur `owner_sub = keeper`, nie ein Posten des Helfers (Test vorhanden). Ein archivierter Posten liefert keine Chargen.
- Antwort nur `{unit, lots[{lotNumber, expiryDate, quantity}]}`: keine Posten-ID, kein Lieferant, kein Preis, kein Gesamtbestand. `GET /api/inventory/*` bleibt für Helfer 404 (Test vorhanden).
- `productId`: Ein leerer Wert und Werte über `maxSubLen` ergeben 400. Die Abfragen sind parametrisiert (keine SQL-Injection). Im Client ist der Wert mit `id()` kodiert. Die Fehlermeldung enthält weder den Wert noch Interna. `treatmentItem` und `openLots` sind reine Refactorings und verhalten sich bei `syncConsumption` und `StockLots` wie vorher.
- Logs: Der Diff fügt keine Log-Zeile mit Kennung, Name oder Charge hinzu.
- Verarbeitungsverzeichnis: Die Texte zu `directory` (Betroffene, Zweck, Empfänger), `stock_items` und `stock_movements` (Empfänger) in `vos.go` und `docs/datenschutz/imkerei.md` stimmen mit der Spec und dem Code überein. Es gibt keine neue Datenart und keine neue Löschfrist. `/vos/export` und `/vos/erase` brauchen keine Änderung, weil nichts Neues gespeichert wird.
- Lieferkette: keine neuen Abhängigkeiten. Modulgrenzen: Das Verzeichnis kommt wie bisher über die Kern-API, Docker, Host und fremde Datenbanken bleiben unberührt.
- Go-Tests `./modules/imkerei/...` sind grün.
Urteil: OK
