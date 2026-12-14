# Code-Review Runde 1
Prüfungen: ./scripts/check – nicht ausgeführt (laut Anweisung); laut build.md grün (inkl. web nach `pnpm install --frozen-lockfile`)

## Befunde
Keine.

Geprüft:
- Refaktor `queryInspections` → `scanInspections` + `loadObservations`/`loadActions`: reines Extrahieren, Verhalten unverändert; `queryInspections` ruft weiterhin beide Lade-Schritte in derselben Reihenfolge auf. Bestehende Aufrufer (`Store.Inspections`, `Store.Inspection`, `members.go`) unverändert. Neue `CompletedInspections` nutzt `scanInspections` + `loadObservations` ohne `loadActions` und ohne `markOverdue` – passt zur Spec (keine Nebenwirkung, keine Aktionen).
- `CompletedInspections` folgt demselben `accessCTE`-Muster wie `Store.Inspection`/`Store.Inspections`; Filter auf `hive_id` und `status = 'COMPLETED'`, Sortierung `date DESC, id DESC`, `LIMIT`; Store gibt bei fehlendem Zugriff einfach eine leere Liste (kein Fehler), was zur „kein Orakel“-Anforderung passt.
- `toolHiveSummary`: liest 6 (`summaryInspections+1`), gibt höchstens 5 aus, `truncated` korrekt über `len(list) > summaryInspections`; leere Antwort bei leerem `hive_id` und bei `ErrNotFound` identisch (AK7); Standname über `Store.Apiaries` wie `toolHives`.
- `toolInspectionOut`: Bewertungen exakt wie `inspectionOut`/`effectiveScore` (data-driven: gespeichert vor berechnet inkl. Warnungen; subjektiv: nur gespeichert, `warnings: []`); `brood_pattern` nur bei Treffer in der bestehenden `broodPatterns`-Liste (keine Dopplung, wiederverwendet aus `inspections.go`); `additional`/`reminders` nie `null` (Default `[]string{}`).
- `toolProperty.required` korrekt rückwärtskompatibel: bestehende Werkzeuge haben keine Pflichtfelder, daher unverändertes Verhalten für `list_apiaries`/`list_hives` (passend zu AK9).
- Tests (`mcptool_summary_test.go`, Ergänzungen in `mcptool_test.go`/`vos_test.go`) decken die Akzeptanzkriterien 1–12 ab: Auswahl/Truncation, Zeitzone, Scores (data-driven inkl. Hand-Override, subjektiv), Beobachtungen inkl. Enum-Schutz gegen Prompt-Injection-Text, Sicht/Freigabe/abgelaufenes Verzeichnis mit byte-gleichen leeren Antworten, Datensparsamkeit (Schlüsselmengen + Textsuche), Eingabefehler, Nur-Lesen-Dump mit überfälliger Planung, Grenzfall 64 KiB mit Maximalnamen und vollen Beobachtungen über eine Fake-`summaryStore`. Tests prüfen Verhalten über die HTTP-Schnittstelle, nicht Interna.
- Dokumentation (`module.json`, README, `docs/mcp.md`) konsistent mit Code: drei Werkzeuge, Pflichtfeld, Grenzen, Datensparsamkeit, Pfadliste bei Pflicht-Endpunkten aktualisiert.
- Keine neue Abhängigkeit, keine Kern-Pakete, Modul spricht nur über `sdk/` in Tests.

Urteil: OK
