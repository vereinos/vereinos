# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: Alle drei neuen Routen (`GET/PUT /api/sales/datev/settings`, `GET /api/sales/datev`) laufen über `s.apiRight(RightSales, …)` und sind vor `/api/sales/{id}` registriert (`server.go:384-386`). `/api/sales` steht nicht in `helperPrefixes`/`helperRoutes`, RightHelp öffnet sie also nicht. Die Rechte-Tabelle in `sales_test.go` deckt die Routen ab.
- IDOR: Einstellungen werden nur über `actor.Sub` gelesen und geschrieben (`store/datev.go`, `WHERE owner_sub = ?`, Upsert auf PK `owner_sub`). Der Export nutzt `Store.Sales(actor…)`, das mit `s.owner_sub = :sub` filtert. In der API gibt es keine ID-Parameter. Zwei-Personen-Test vorhanden.
- CSV-/Formel-Injektion: Textfelder der Datenzeilen sind nur Belegnummer, „Verkauf/Storno <Beleg> zu <Original>“ (vom Server erzeugt) und `S`/`H`. Käufername, Kundendaten und Produkttexte gelangen nicht in die Datei. Die Kopffelder sind Konstanten, Datumswerte, Ganzzahlen und „03“/„04“. Die Konten sind in API, Store und Migration (CHECK `GLOB`) auf genau 4 Ziffern geprüft. `"` wird verdoppelt. Ein Zeilenumbruch lässt sich nicht einschleusen, denn `AppendCP1252` macht aus Steuerzeichen `_`.
- CP1252: eigene Tabelle (ASCII, 0xA0–0xFF, 0x80–0x9F). Nicht darstellbare Zeichen und ungültiges UTF-8 (RuneError U+FFFD) werden `_`. Die Datei hat kein BOM. Tabellentest vorhanden.
- Eingaben: Für `from`/`to` gibt es den vorhandenen `salePeriod` (ISO-Prüfung, `from > to` → 400) und zusätzlich höchstens ein Kalenderjahr in `VOS_TIMEZONE`. Die Last ist damit wie bei der CSV begrenzt. Der PUT-Body geht über das vorhandene `decode` (Größenlimit). Berater- und Mandantennummer werden im Store und in der Migration auf ihre Bereiche geprüft. Ein Rahmenwechsel setzt Konten und `confirmed` zurück. Andere Steuersätze ergeben 400, die Antwort nennt nur die eigenen Belegnummern.
- Fehlermeldungen: `SaleError` und `badRequest` liefern feste Texte. Andere Fehler laufen durch den gemeinsamen `fail`-Pfad, wie bisher.
- Header des Downloads: `Content-Type: text/csv; charset=windows-1252`, `Content-Disposition: attachment` mit einem Dateinamen nur aus formatierten Daten (keine Header-Injektion), `X-Content-Type-Options: nosniff`, `Content-Security-Policy: default-src 'none'`, `Cache-Control: no-store`.
- DSGVO: Die Datei enthält keine Käuferdaten. Berater- und Mandantennummer stehen nicht in Logs (kein slog im neuen Code). `/vos/export` liefert `datevSettings` (Golden-JSONs angepasst), `/vos/erase` löscht `datev_settings` in derselben Transaktion (`members.go:762`). Im Verarbeitungsverzeichnis (`/vos/records`) gibt es den Eintrag `datev_settings` mit Zweck, Kategorien, Löschfrist und Empfängern. Es gibt keinen KI-Aufruf.
- Migration 0024: STRICT, PK `owner_sub`, CHECKs für Rahmen, Konten, Nummern und `confirmed`. 0019–0023 sind Platzhalter, wie vereinbart ohne Befund.
- Lieferkette: keine neue Abhängigkeit (nur Standardbibliothek, kein golang.org/x/text). Der Eintrag imkerei fehlt in `packaging/module-images.json`, wie die Spec es verlangt. Damit gibt es bis zum nächsten Release-Pin keinen veralteten Digest.
- Oberfläche: Der Link wird aus dem vorhandenen `periodQuery` gebaut. Es gibt kein `dangerouslySetInnerHTML`, und die Eingaben werden vor dem Senden zusätzlich auf dem Client geprüft. Maßgeblich bleibt die Prüfung auf dem Server.
- Tests `go test` für `internal/datev`, `internal/api` und `internal/store`: grün.
Urteil: OK
