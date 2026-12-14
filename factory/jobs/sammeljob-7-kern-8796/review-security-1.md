# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Umleitung (`core/internal/server/server.go` `WithCanonicalHost`): Das Ziel ist immer `scheme://host` aus `config.ParsePublicURL(public_url)` plus `r.URL.RequestURI()`. `Host` wird nur verglichen, `X-Forwarded-Host` wird nie gelesen. Ein ungültiges `public_url` führt beim Start zu einem Panic, nicht zur Laufzeit. Offene Umleitung mit eigenen Probe-Anfragen gegen den echten Handler (Kopie im Scratchpad) geprüft: `GET mailto:@evil.example` und `GET http:@evil.example` (opaque, `RequestURI` würde `@evil…` liefern) beantwortet ServeMux vorher mit 307 auf `/`. `//evil.example/` wird zu 307 `/evil.example/`. Absolute Form `http://a@evil.example/@x`, `/\evil.example` und `/%5Cevil.example` ergeben jeweils `http://verein.localhost:8300/...`. Ein Ziel außerhalb von `public_url` war nicht zu erreichen. `*` ergibt 400.
- Nur GET/HEAD, nur 302 mit `Cache-Control: no-store`. Leerer `Host` und vertrauter Proxy als direkter Absender werden nicht umgeleitet. `TrustedPeer` prüft nur `RemoteAddr`, nicht XFF, und eine ungültige Adresse gilt als nicht vertraut. Hosts und Pfade landen nicht im Log.
- Ausgenommene Pfade: `/vos`, `/api`, `/mcp`, `/oidc` und `/.well-known` werden nach `path.Clean` auch ungemountet nie umgeleitet. Der Wrapper liegt nur um den webui-Fallback, die APIs sind unberührt. Modul-Hosts bedient `ingress.Wrap` vor `NewHandler`, der Test `TestWithCanonicalHostLeavesModuleHosts` ist vorhanden. Der Core-Socket des Terminals nutzt nur API-Pfade.
- `public_origin` in `/auth/status` ist die öffentliche Adresse aus der Konfiguration. Auf der Anmeldeseite stammt der Link nur aus diesem Wert, nicht aus der Adresszeile. React escapt die Ausgabe.
- Backup-Schlüssel: `Keygen` legt die Datei mit O_EXCL an und setzt `f.Chmod(0o644)` auf den Dateideskriptor (kein TOCTOU). Bei einem Fehler wird die Datei entfernt. Die Datei enthält nur den öffentlichen age-Empfänger, die Identität geht nur an den Aufrufer. Die Prüfung „nicht schreibbar für andere“ bleibt (`writable by others` → `invalid`).
- `backup_key` in `GET /api/v1/modules`: hinter `mayRead`, nur der Zustand (`ok|missing|unreadable|invalid`), weder Inhalt noch Pfad noch Fehlertext. `fileErrf` packt nur `fs.ErrPermission` als Art ein. Der Supervisor-Code `recipients_unreadable` steht in `JobCodes`.
- `roles.HoldersOfAny`: Die SQL-Platzhalter sind parametrisiert, nur die Anzahl der `?` wird zusammengesetzt. Die Regel entspricht `hasRight`: Rechte außerhalb des Katalogs werden verworfen, admin ist nur bei mindestens einem nicht ausdrücklichen Recht implizit, und `validPrincipal` wird geprüft. Bei leerer Liste ist die Menge leer. Damit gibt die Abfrage nicht mehr frei als vorher. In `helperdir.pairs` ist der Gastgeber weiter nur ein aktives `regular`-Konto, Gäste sind nie Gastgeber. Bei einem Fehler wird die ganze Antwort abgelehnt.
- `account-data.tsx`: Die Kontenliste wird nicht mehr geladen, der Router-State wird validiert (`toAccountDataState`), der Name steht nicht in `document.title`. Das Recht `PrivacyManage` wird weiter in der Oberfläche geprüft, die Server-Endpunkte sind unverändert.
- Lieferkette: keine neue Abhängigkeit, keine Migration.
- Tests: `go test` für server, backup, roles, helperdir, clientaddr, modules, supervisor, manifest und `core/cmd/...` sind grün (Kopie des Branches).

Urteil: OK
