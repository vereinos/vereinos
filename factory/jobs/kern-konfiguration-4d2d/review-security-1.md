# Security-Review Runde 1
## Befunde
1. [niedrig] core/internal/config/config.go:174 – Die Datei wird nur auf `o+w` geprüft, Besitzer und Elternverzeichnis gar nicht. Konkreter Fall: Der Betreiber setzt `VOS_CONFIG=/tmp/core.json` (oder einen anderen gemeinsam schreibbaren Pfad), und ein anderer lokaler Benutzer hat die Datei vorher mit Modus 0644 angelegt. Dann besteht sie die Prüfung, und der Fremde bestimmt `addr` (z. B. `:8300`, also Lauschen auf allen Schnittstellen) und `data_dir`. Das verstößt nicht gegen die Spec, denn sie verlangt nur `mode & 0o002`, und es setzt eine Fehlbedienung voraus. → Spätestens mit „kern-speicher“, wenn `data_dir` wirksam wird, zusätzlich verlangen, dass die Datei `root` oder der laufenden UID gehört (`info.Sys().(*syscall.Stat_t).Uid`, außer unter Windows). Hinweis in docs/konfiguration.md ergänzen: Datei nicht in gemeinsam schreibbaren Verzeichnissen ablegen.

## Ohne Befund geprüft
- Zugriff/IDOR, Modulgrenzen: Es gibt keine neuen Endpunkte und keine Änderung am Handler. Das Paket liegt unter `core/internal/` und ist für Module nicht importierbar. Supervisor, Docker und Datenbank sind nicht berührt.
- Fail-closed: Ist die Konfiguration ungültig, liefert `Load` eine leere `Config`. `main` endet mit Exit 2 vor `http.Server`, ein Teilstart findet nicht statt. Eine vorhandene, aber nicht lesbare Standarddatei (z. B. Rechte fehlen) führt zum Fehler und wird nicht stillschweigend übergangen.
- Sicherer Standard: `addr` ist `127.0.0.1:8300`. Für Lauschen auf allen Schnittstellen muss man ausdrücklich `:8300` setzen, das ist dokumentiert.
- Eingaben aus der Datei: Gelesen werden höchstens 1 MiB (`LimitReader(max+1)` mit Längenprüfung). Unbekannte Schlüssel werden abgelehnt (`DisallowUnknownFields`), Restdaten nach dem Objekt sind ein Fehler, `null` gilt als nicht gesetzt. Der Modus wird über `f.Stat()` am geöffneten Handle geprüft, also ohne TOCTOU, und ein Symlink wird über sein Ziel geprüft. Port-Prüfung über `ParseUint(…, 10, 16)` mit Ausschluss von 0, auch `+80` wird abgelehnt.
- Injection: Werte in Fehlermeldungen sind mit `%q` maskiert, Steuerzeichen werden dadurch escaped. Es gibt keine Shell-, SQL- oder Template-Nutzung, und Pfade werden nur geöffnet, nie zusammengesetzt.
- Geheimnisse und Logs: Die Konfiguration enthält keine Geheimnisse und keine personenbezogenen Daten. Geloggt werden nur `addr`, `data_dir`, `log_level` und der Dateipfad. Bei unbekannten `VOS_*`-Variablen werden nur die Namen geloggt, nie die Werte. Der Kommentar zur künftigen Maskierung steht an `Validate`.
- DSGVO: Es werden keine personenbezogenen Daten verarbeitet, `/vos/export` und `/vos/erase` sind nicht betroffen.
- Lieferkette: Nur die Standardbibliothek, `go.mod` ist unverändert, es kommen keine neuen Abhängigkeiten hinzu.
- Härtung: Fehlermeldungen gehen nur auf stderr des Betreibers und nicht an HTTP-Clients. Die bisherigen Server-Timeouts (`ReadHeaderTimeout` usw.) sind erhalten. Container und Security-Header sind unverändert.
- Tests: `scripts/go-run go test -count=1 ./...` und `go vet ./...` laufen grün.

Urteil: OK
