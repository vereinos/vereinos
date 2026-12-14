# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff/Sicht: `toolHiveSummary` liest das Volk über `Store.Hive` → `getHive` (`accessCTE` + `hivesFrom`, `actor.args` mit `:sub`/`:shares`), Durchsichten über `CompletedInspections` mit `accessCTE` + `inspectionsFrom` (`JOIN access x`). Freigaben nur bei `fresh` aus `s.Directory.Current` (fail closed, unverändert aus 29b-ii). Recht `imkerei.staende.lesen` und `core.mcp.use` prüft der Kern; Modul bleibt im SDK-Rahmen.
- Zwei Abfragen ohne Transaktion (Hinweis build.md): beide hängen unabhängig an `accessCTE`; ein Entzug dazwischen liefert höchstens Volk mit leerer Liste, nie fremde Durchsichten. Standname nur aus `Store.Apiaries(actor)` – nicht erreichbarer Stand ergibt `""`, kein Leck.
- Kein Existenz-Orakel: leeres `hive_id` und `ErrNotFound` (unbekannt, fremd, Freigabe ohne frisches Verzeichnis) geben dieselbe Struktur `{"hive":null,"inspections":[],"truncated":false}` zurück, vor jeder weiteren Abfrage; fremd und unbekannt laufen durch dieselbe SQL-Abfrage (kein Zeitunterschied über Code-Pfade). Test AK7 prüft Byte-Gleichheit.
- Datensparsamkeit: Ausgabe-Structs enthalten keine Felder für Notizen, Wetter, Temperatur, Aktionen, `created_by`, Kennung der Durchsicht, Ort/Koordinaten. `brood_pattern` nur bei Treffer in `broodPatterns`, `additional`/`reminders` über `observationsOut.set` nur aus den Enum-Listen (Flag-gesteuert, keine Texte). Warnungen sind Codes aus `effectiveScore`.
- Nur lesen: `CompletedInspections` ruft weder `markOverdue` noch `loadActions`; `Store.Hive` (`getHive`, `fillHives`, `lineageOf`) nur SELECT. Refaktor `queryInspections` → `scanInspections` + `loadObservations` + `loadActions` in gleicher Reihenfolge, Verhalten unverändert. Test AK10 (Dump vor/nach, überfällige Planung bleibt `SCHEDULED`).
- Eingaben: `hive_id` nur als SQL-Parameter (`sql.Named`), kein String-Bau; `LIMIT` als gebundene Ganzzahl (Konstante 6). Prüfung: genau ein `input`, Größengrenze vor Dekodierung, nur bekannte Schlüssel, nur Strings, `null` abgelehnt, `maxLength` 64 in Runen, neuer `required`-Check ⇒ `400 invalid`. Bestehende Werkzeuge haben keine Pflichtschlüssel, Verhalten gleich.
- Grenzen: höchstens 5 Durchsichten, Antwort mit Maximalnamen gegen `vosconform.ValidateMCPTool` getestet (AK11).
- Logs/Fehler: `vosFail` loggt nur `r.URL.Path` (ohne Query, also ohne `input`/`hive_id`) und den Fehler (SQL-Fehler ohne Argumente); Antwort nur `internal`. Test AK12.
- Manifest: `personal: false` passt (keine Personen, keine Freitexte außer Volk-/Standname wie `list_hives`), `additionalProperties: false`, `required`, Beschreibungen nur beschreibend.
- DSGVO: keine neue Datenart, keine Speicherung, `/vos/records`/`/vos/export`/`/vos/erase` unberührt.
- Lieferkette: keine neue Abhängigkeit. Container/Härtung unverändert.
- `go test ./modules/imkerei/...` grün.

Urteil: OK
