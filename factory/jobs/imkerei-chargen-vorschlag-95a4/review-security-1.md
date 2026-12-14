# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff Backend: `UpdateStockItem` (modules/imkerei/internal/store/inventory.go) lädt den Posten weiter über `ownItem` (`owner_sub = actor.Sub`). Ein fremder Posten ergibt `ErrNotFound`/404, getestet in `TestRestoreCatalogItem` „item of someone else“. `catalogProduct` sucht und legt das Mittel nur mit `owner_sub = actor.Sub` an, also kein Zugriff auf fremde Mittel (kein IDOR).
- Zurückholen mit Katalog-Verknüpfung: `itemFree` prüft danach Name und Mittel und gibt bei einem belegten Mittel `ErrStockItemTaken`/409 zurück. Alles läuft in `inTx`, ein 409 rollt also auch ein neu angelegtes Mittel zurück, und der Posten bleibt archiviert (Test prüft `archived = 1 AND treatment_product_id IS NULL`). Die Wartezeit bleibt unverändert (`set=false`). Bei Nicht-Katalog-Posten prüft weiter `usableProduct` das Mittel (eingebaut oder eigenes). `ErrCatalogProduct` verbietet weiterhin ein vom Client gesetztes Mittel bei Katalog-Posten. Die zugehörigen Go-Tests laufen grün.
- Lager-Abfrage nur für OWNER: `TreatmentLotField` fragt nur mit `ownStock && online && productId` ab (`useStockItems(false, ask)`), und `useStockLots(undefined)` lädt nichts. Das ist eine reine Komfortbedingung, die Rechte prüft weiter der Server (Lager nur eigene Posten, Helfer 404). Kriterium 4 zählt die Requests im Test. Die zusätzliche Invalidierung von `['inventory']` lädt deaktivierte Abfragen nicht neu, also gibt es keine Abfragen bei Helfern oder ohne Netz.
- Eingaben und XSS: Chargen, Lieferanten und Mittelnamen werden nur als React-Text in `<option>` oder Alert gerendert, ohne `dangerouslySetInnerHTML`. Das Freitextfeld behält `maxLength={MAX_LOT_NUMBER}`, die serverseitige Validierung von `lotNumber` ist unverändert.
- Datenschutz: Lagerdaten liegen nur im React-Query-Cache. Es gibt kein neues IndexedDB-, LocalStorage- oder Snapshot-Ziel, keine neuen Logs, keine neue Datenart und keine neue Löschfrist. `/vos/export` und `/vos/erase` sind unberührt, weil sich das Schema nicht ändert (keine Migration).
- `web/topbar/vite.config.ts`: `server.fs.allow` mit der Repo-Wurzel gilt nur bei `mode === 'test'` (vitest). Build und Release (`vite build`, `--mode nav`) sind nicht betroffen, und es gibt keinen ausgelieferten Dev-Server mit erweitertem Dateizugriff.
- Topbar-Symbol `drop`: ein fester, statischer SVG-Pfad in `NAV_ICONS`. Es gibt kein Markup von außen, keine CSP-Änderung und kein `data:`-URI. Die Lizenz ist Apache 2.0 und durch die bestehende NOTICE abgedeckt.
- Lieferkette: keine neue Abhängigkeit (`ArchiveRestore` kommt aus dem vorhandenen `lucide-react`), keine Änderungen an package.json oder go.mod.
- Fehlermeldungen: 409 wird als fester i18n-Text angezeigt, andere Fehler über die vorhandene `MutationError`. Es gibt keine neuen Server-Fehlertexte mit Interna.
- Modulgrenzen und Härtung: keine Änderungen an Manifest, Container, Docker oder Kern-API.

Urteil: OK
