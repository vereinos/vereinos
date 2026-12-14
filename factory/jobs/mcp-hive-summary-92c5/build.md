## Runde 1
Status: FERTIG
Commits: 0e85a47 Add read-only MCP tool hive_summary to beekeeping
Geändert:
- `modules/imkerei/module.json`: drittes Werkzeug `hive_summary` (Titel/Beschreibung de+en, `required: ["hive_id"]`, `personal: false`, Recht `imkerei.staende.lesen`), Version 2026.11.3.
- `modules/imkerei/internal/store/inspections.go`: `CompletedInspections(ctx, actor, hiveID, limit)` – nur `COMPLETED`, `date DESC, id DESC`, `LIMIT`, über `accessCTE` + `inspectionsFrom`, lädt Beobachtungen, keine Aktionen, kein `markOverdue`; `queryInspections` dafür in `scanInspections` + Laden aufgeteilt (Verhalten gleich).
- `modules/imkerei/internal/api/server.go`: `Store`-Interface um `CompletedInspections` ergänzt.
- `modules/imkerei/internal/api/mcptool.go`: `toolProperty.required` (fehlender Pflichtschlüssel ⇒ `400 invalid`, für alle Werkzeuge), `toolInputs["hive_summary"]`, `toolHiveSummary` (Volk über `Store.Hive`, Standname über `Store.Apiaries`, 6 lesen/5 ausgeben, leere Antwort für leer/fremd/unbekannt), `toolInspectionOut` (Tag in Vereinszeitzone, Bewertungen wie `inspectionOut`: `data_driven` ⇒ `effectiveScore` + Warnungen, `subjective` ⇒ gespeichert + `warnings: []`; `brood_pattern` nur aus `broodPatterns`; Listen nie `null`).
- `modules/imkerei/internal/api/mcptool_summary_test.go` (neu): Auswahl/Grenze 5/`truncated` (AK3), Datum Ortszeit (AK4), Bewertungen gegen `GET /api/inspections/{id}` und subjektiv (AK5), Beobachtungen + Enum-Schutz per direktem DB-Update (AK6), Sicht/Freigabe/abgelaufenes Verzeichnis/byte-gleiche leere Antwort (AK7), Schlüsselmengen und verbotene Texte (AK8), Maximalnamen mit Steuer-/Mehrbytezeichen + 5 volle Durchsichten gegen `vosconform.ValidateMCPTool` (AK11).
- `modules/imkerei/internal/api/mcptool_test.go`: Manifest-Test (3 Werkzeuge, Version, required), `conformtest.MCPTool` für `hive_summary` (AK2), Eingabefehler für `hive_summary` inkl. fehlendem Pflichtschlüssel und `hive_id` an `list_hives` (AK9), Log ohne Subject/`hive_id` (AK12), Nur-lesen-Dump mit `hive_summary` auf dem Volk mit überfälliger Planung (AK10).
- `modules/imkerei/internal/api/vos_test.go`: `failingStore.CompletedInspections`.
- `modules/imkerei/README.md`: Abschnitt „KI-Anwendungen (MCP)“ (drei Werkzeuge, Tabellenzeile, Sicht, Nur lesen, Grenzen, Datensparsam), Pfadliste bei den Pflicht-Endpunkten.
- `docs/mcp.md`: Zeile „Stand“ und Tabellenzeile `imkerei__hive_summary`.
Prüfungen: ./scripts/check – grün (inkl. web nach `pnpm install --frozen-lockfile`; Protokoll `WT/.cache/check.log`)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Volk und Durchsichten werden in zwei Abfragen gelesen (`Store.Hive`, dann `CompletedInspections`), nicht in einer Transaktion; ein gleichzeitiges Löschen/Entziehen ergibt höchstens ein Volk mit leerer Liste, nie fremde Daten (beide über `accessCTE`).
- `Store.Hive` lädt zusätzlich Zargen und Abstammung (nur lesend), ausgegeben werden davon nur die fünf Felder.
- `toolEntries` greift bei `hive_summary` bewusst nicht (Grenze 5, AK11 prüft die 64 KiB mit Maximalnamen).
- `/vos/records` und `docs/datenschutz/` unverändert (laut Spec); `TestVosRecordsV2` grün.
- Paralleler Job in `web/imkerei/src/map-pick.test.tsx` nicht angefasst.
