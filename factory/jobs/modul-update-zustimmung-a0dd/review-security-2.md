# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 aus Runde 1 (Daten nach dem ersten JSON-Wert) ist behoben: `core/internal/supervisor/catalog.go:151-155` prüft `json.Valid(raw)` vor `manifest.Parse`. `json.Valid` verlangt genau einen JSON-Wert und danach nur Leerraum. `{A}, "manifest": {B}`, ein zweiter Wert, Müll dahinter, eine BOM und Nicht-JSON fallen damit weg. Die Antwort `{"manifest":` + raw + `}` enthält deshalb immer genau einen Schlüssel `manifest`, und der Kern liest dasselbe Objekt, das der Katalog zeigt. Der Test `TestReadCatalogEntryRefusesTrailingData` deckt die Fälle als Tabelle ab, auch den Fall mit Leerraum dahinter, der gültig bleiben muss.
- Doppelte Schlüssel innerhalb des Manifests lehnt `json.Valid` nicht ab. Das ist hier kein Fehlerfall: Der Supervisor (`manifest.Parse`), der Kern (`CatalogManifest`) und die Oberfläche (`JSON.parse`) nehmen alle den letzten Wert. Die Oberfläche bekommt die Rechte außerdem aus der Katalogliste, die der Supervisor geparst hat. Der Hash läuft über dieselben Bytes. Ein Unterschied zwischen dem, was angezeigt wird, und dem, was installiert wird, entsteht dadurch nicht. Einträge aus dem signierten Katalog kommen als `RawMessage` und waren schon vorher genau ein Wert.
- Leerraum am Rand: `servedManifest` schneidet ihn ab. Der Hash bleibt deshalb gleich, egal ob vor dem Wert Leerraum steht oder dahinter.
- Die Prüfung liegt hinter der Größengrenze von 64 KiB (`readCatalogFile`). Es gibt keinen zusätzlichen Aufwand ohne Grenze. Der Log-Grund `not a single JSON value` enthält keinen Inhalt.
- Befund 2 aus Runde 1 ist behoben: `core/internal/modules/manage.go:457-460` schreibt bei `module.install_requested` die Felder `version` und `manifest_sha256`, bevor der Supervisor gefragt wird. Beide sind in `boundJob` vorher streng geprüft (`versionRe`, `^[0-9a-f]{64}$`, `DisallowUnknownFields`, EOF-Prüfung). Ins Prüfprotokoll gelangt deshalb kein freier Text. Beide Felder enthalten keine personenbezogenen Daten. Install wird nur über `boundJob` aufgerufen, es gibt keinen zweiten Weg ohne diese Prüfung. Der Test vergleicht die Details vollständig. `docs/datenschutz/pruefprotokoll.md` und `docs/supervisor.md` sind angepasst.
- Nacharbeit in der Oberfläche (`module-dialogs.tsx`, `admin-modules.tsx`): Hier wird nur der Katalog neu gelesen, `GET` mit der bestehenden Sitzung. `inFlight`/`pending` verhindern einen zweiten Auftrag mit dem alten Eintrag. Das Nachladen bricht ab, wenn der Dialog schließt. Es gibt kein neues `dangerouslySetInnerHTML`, Fehlertexte kommen über `errorText`/i18n. Die Server-Prüfung (`409 catalog_differs`) bleibt die maßgebliche Grenze.
- `go test ./core/internal/supervisor/ ./core/internal/modules/` ist grün.

Urteil: OK
