## Runde 1
Status: FERTIG
Commits: 69f404c imkerei: reading MCP tools list_apiaries and list_hives
Geändert:
- `modules/imkerei/module.json` – `provides.tools` mit `list_apiaries` und `list_hives` (Recht `imkerei.staende.lesen`, `personal: false`, Texte de+en nur beschreibend), Version 2026.11.2.
- `modules/imkerei/internal/api/mcptool.go` (neu) – `GET /vos/mcp-tool/{name}`: Eingabe base64url → JSON-Objekt, eigene Prüfung (unbekannter Schlüssel, Typ/`null`, Länge in Zeichen, Enum, ≤ 1 KiB, genau ein `input`) ⇒ `400 invalid`; unbekanntes Werkzeug `404`; Sicht `store.Actor{Sub, Shares: fresh}` über `Store.Apiaries`/`Store.Hives`; `ErrNotFound` bei `apiary_id` und leerer `apiary_id` ⇒ leere Liste; Grenzen 100 Einträge / ~56 KiB (gemessen wie `clubExport`) ⇒ `truncated`; Stärke/Gesamtbewertung über `hiveOut` (identisch zu `GET /api/hives`), Datum in der Zeitzone des Vereins.
- `modules/imkerei/internal/api/server.go` – Route hinter `Calls.Wrap` mit `vosMethod(GET)`, wie `/vos/club-export/{kind}`.
- `modules/imkerei/internal/api/vos.go` – `/vos/records`: `apiaries`, `hives`, `inspections`, `inspection_observations` mit Empfänger KI-Anwendung (Text aus der Spec) und `["internal","third_party"]`, keine Drittlandübermittlung.
- `modules/imkerei/internal/api/mcptool_test.go` (neu) – Manifest, `conformtest.MCPTool` (beide Werkzeuge, mit `Raw`), Sichtbarkeit (eigen/geteilt/Verzeichnis veraltet), fremder/unbekannter Stand ⇒ exakt `{"hives":[],"truncated":false}` ohne `is_error`, Datensparsamkeit (Schlüsselmengen + Notiz-/Ort-/Namens-/Subject-Texte), Status-Filter/Datum/Score gegen `GET /api/hives` (data_driven und subjective), Eingabefehler, Grenzen (150 echte Völker ⇒ 100; 150 Einträge mit 200 Steuerzeichen-Namen ⇒ ≤ 64 KiB, `truncated`), Nur-lesen (Dump aller Tabellen vor/nach, überfällige Planung bleibt `SCHEDULED`, Gegenprobe über `/api/inspections`), Log ohne Subject/Eingabe.
- `modules/imkerei/internal/api/vos_test.go` – `TestVosRecordsV2` erwartet die vier Einträge mit `internal` + `third_party`.
- `modules/imkerei/README.md` – Abschnitt „KI-Anwendungen (MCP)“, Hinweis bei den Pflicht-Endpunkten.
- `docs/datenschutz/imkerei.md` – Empfänger KI-Anwendung, Empfängerkategorien.
- `docs/mcp.md` – nur Zeile „Stand“ und Tabelle der Imkerei-Werkzeuge.
- `core/internal/roles/catalog_test.go` – siehe Hinweise.
Prüfungen: ./scripts/check – grün (`vos module validate modules/imkerei/module.json` ✓)
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Eine Zeile Kern-Test** trotz „kein Kern-Code“: `TestNewCatalogErrors` lädt das echte Imkerei-Manifest und ersetzt `provides.rights`; mit den neuen Werkzeugen meldete es „right … is not in provides.rights“ statt des erwarteten Fehlers. Der Test setzt jetzt neben `Exports` auch `Tools` auf `nil` (wie schon für Exporte). Nur Testcode, kein Produktivcode; mögliche Berührung mit dem parallelen Kern-Sammeljob ist eine Zeile.
- Leere `apiary_id` (`""`) ergibt bewusst eine leere Liste statt „alle Stände“ (sonst hieße ein leerer Wert das Gegenteil eines Filters).
- `list_hives` ruft nach `Store.Hives` zusätzlich `Store.Apiaries` für die Stand-Namen (beide nur lesend, über `accessCTE`); bei leerer Völkerliste entfällt der zweite Aufruf.
- Konstante `mcpToolInputBytes` spiegelt `vosconform.MaxMCPToolInput`, damit der Produktivcode `vosconform` (eingebettete Schemas) nicht importiert.
- Protokolle der Prüfung: `WT/.cache/check.log`.
