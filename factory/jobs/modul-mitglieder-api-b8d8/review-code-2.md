# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (gofmt, vet, go test ./... inkl. `core/internal/oidc`, `core/internal/audit`, `core/internal/memberdir`; Modul-Manifeste, shellcheck via Docker; Oberfläche übersprungen, da `web/node_modules` fehlt, unverändert). Zusätzlich gezielt `./scripts/go-run go test ./core/internal/oidc/... ./core/internal/audit/... ./core/internal/memberdir/... -count=1 -v` laufen lassen: alle Tests grün, inklusive `TestClientSetPermissions` mit allen vier Tabellenfällen.

## Befunde
1. [niedrig] `core/internal/memberdir/memberdir.go:11` – Der angepasste Paketkommentar ist nach dem Edit ungleichmäßig umgebrochen: Zeile 11 hat nur 43 Zeichen (`// oidc.client_set. Logs name the module, a`), während die Nachbarzeilen 60–76 Zeichen füllen. Rein kosmetisch, gofmt lässt Kommentartext unverändert. → Absatz einmal neu umbrechen (z. B. mit dem Editor-Rewrap), damit die Zeilenlängen wieder einheitlich sind.

## Korrektheit
- `clientSetDetails` (core/internal/oidc/clients.go:202–218) baut die sortierten, doppelfreien Berechtigungen (`slices.Compact(slices.Sorted(slices.Values(m.Permissions)))`) per Greedy-Packung in `permissions`, `permissions_2`, …: Vor jedem Anfügen prüft es, ob `aktuelles Bucket + "," + nächste Berechtigung` die 128 Zeichen (`audit.MaxDetailValue`) überschreitet, und beginnt dann ein neues Bucket. Das ist die Standard-Greedy-Strategie für Bin-Packing nach Zeilenlänge und liefert für die gegebene Eingabemenge (11 feste, kurze ASCII-Kennungen aus `manifest.CorePermissions`) immer eine korrekte, verlustfreie Zerlegung – per Test für „none“, „members“, „sorted without repeats“ und „all“ (201 Zeichen, zwei Buckets) belegt.
- `permissions` steht laut Code immer im Eintrag, auch leer (`d[key] = cur` am Ende, auch wenn `cur == ""`), wie von der Spec/Doku gefordert („damit auch ein Entzug sichtbar ist“).
- `permissions_2` erfüllt `detailKeyPattern` (`^[a-z][a-z0-9_]{0,31}$`), geprüft durch den grünen Testlauf; keine Kollision mit `redirect_uris`/`rights`.
- `json.Marshal` auf `map[string]string` sortiert die Schlüssel alphabetisch (Go-Standardverhalten), daher ist die in der Hash-Kette gespeicherte JSON-Darstellung unabhängig von der (ohnehin undefinierten) Map-Iterationsreihenfolge deterministisch – kein Risiko für die Prüfkette.
- `MaxDetailValue`-Umbenennung ist reines Exportieren ohne Verhaltensänderung; keine verbliebenen Referenzen auf das alte `maxDetailValue` (grep bestätigt).

## Einfachheit – Aufteilung `permissions_2…`
Angemessen. Die Alternative aus Runde 1 (`maxPermissions`) existiert an der Stelle nicht und wäre nur eine zusätzliche, unbegründete Konstante gewesen; die tatsächliche, bereits vorhandene Grenze ist `audit.MaxDetailValue`. Eine Umstellung auf JSON-kodierte Liste oder einen Hash hätte entweder dasselbe Längenproblem oder den geforderten Nachweis einzelner Berechtigungen zerstört. Die gewählte Lösung kommt ohne neue Abhängigkeit, Tabelle oder Migration aus, bleibt mit ~16 Zeilen Code klein und die Fortsetzung in `permissions_2` ist in allen fünf betroffenen Docs konsistent beschrieben.

## Tests
`TestClientSetPermissions` ist tabellengetrieben (CLAUDE.md-Konvention) und prüft Verhalten (den gespeicherten Audit-Eintrag), nicht Implementierung; der Fall „all“ dient bewusst als Wächter, falls der Berechtigungskatalog über die 128-Zeichen-Grenze eines einzelnen Werts hinauswächst. Die Rekonstruktion über `permissions`, `permissions_2`, … im Test bricht korrekt ab, sobald ein Schlüssel fehlt, und verlangt, dass eine Fortsetzung nie leer ist.

## Doku
Die fünf angepassten Dateien (`mitgliederverzeichnis.md`, `kern-erreichen.md`, `pruefprotokoll.md`, `module-anmeldung.md`, `anmeldung.md`) sind inhaltlich konsistent zum Code: Detail `permissions`, Fortsetzung in `permissions_2…`, Ende einer Berechtigung durch späteres `oidc.client_set` ohne sie oder `oidc.client_remove`. Sprache wie gefordert (Doku Deutsch, Code/Kommentare/Commit Englisch).

Urteil: OK
