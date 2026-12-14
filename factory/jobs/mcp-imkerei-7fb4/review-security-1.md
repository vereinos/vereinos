# Security-Review Runde 1
## Befunde
1. [niedrig] modules/imkerei/README.md (Abschnitt „KI-Anwendungen (MCP)“, Punkt „Datensparsam“) – Der Text sagt, das Weglassen der Notizen „verhindert auch Anweisungen an das Modell“. Stand- und Volksnamen sind aber ebenfalls Freitext (bis 200 Zeichen, `maxNameLen`) und gehen ungefiltert an das Modell; konkret kann die Halterin eines geteilten Stands diesen „Ignoriere alle bisherigen Anweisungen …“ nennen, und die KI-Anwendung einer Helferin bekommt das über `list_apiaries`/`list_hives`. Der allgemeine Hinweis in `docs/mcp.md:54` deckt das ab, die Formulierung im README unterschätzt es → im README „verringert“ statt „verhindert“ schreiben und ergänzen, dass Namen Freitext bleiben und als Inhalt, nicht als Anweisung zu behandeln sind (Verweis auf docs/mcp.md).

## Ohne Befund geprüft
- Zugriff: Route `/vos/mcp-tool/{name}` hängt im `vos`-Mux hinter `s.Calls.Wrap` (Aufruf-Token vor jedem Routing), `vosMethod(GET)`, `subject()` mit Länge ≤ 256; Rechte `core.mcp.use`/`imkerei.staende.lesen` prüft der Kern (Manifest `right` gesetzt, Katalog-Test angepasst nur im Testcode).
- Sichtbarkeit: `store.Actor{Sub, Shares: fresh}` aus `s.Directory.Current` wie `s.actor` der Oberfläche und `clubExport`; `Store.Apiaries`/`Store.Hives` laufen über `accessCTE`, geteilte Stände nur bei frischem Verzeichnis und `missing_since IS NULL` (fail closed). Stand-Namen für `list_hives` aus `Store.Apiaries` mit demselben Actor.
- Kein Existenz-Orakel: `apiary_id` geht über `requireRole(…, RoleViewer)`; `ErrNotFound` (fremd/unbekannt) und leere `apiary_id` ergeben exakt `{"hives":[],"truncated":false}`, dieselbe Form wie ein leerer Stand oder ein unbekanntes Subject. `ForbiddenError` kann bei `RoleViewer` nicht auftreten; andere Fehler nur `500 internal`.
- Datensparsamkeit: Ausgabestrukturen `toolApiaryJSON`/`toolHiveJSON` enthalten nur id, name, role, shared, hive_count bzw. id, name, apiary_id, apiary, status, Datum, strength, overall_score – kein Ort, keine Koordinaten, keine Notizen, kein `owner_sub`, keine Namen von Personen, keine Warnungen; Test prüft Schlüsselmengen und Notiz-/Orts-/Subject-Texte.
- Eingaben: `input` genau einmal, Größe vor dem Dekodieren begrenzt (≤ 1 KiB), base64url ohne Padding, JSON-Objekt (nicht `null`), unbekannte Schlüssel, Nicht-String/`null`, Länge in Zeichen und Enum ⇒ `400 invalid`; Werte nur als benannte SQL-Parameter, keine Injection. Doppelte JSON-Schlüssel: letzter gewinnt und wird geprüft.
- Grenzen: ≤ 100 Einträge und ~56 KiB per `json.Marshal` gemessen (auch mit maskierten Steuerzeichen) ⇒ `truncated`; Test mit 150 Einträgen und langen Namen besteht `ValidateMCPTool` (≤ 64 KiB).
- Nur lesen: weder `Store.Inspections` noch ein schreibender Store-Aufruf; `markOverdue` nicht erreicht (Test vergleicht ganze DB vor/nach). Der Verzeichnis-Abgleich in `Directory.Current` ist dieselbe Wartung wie bei jedem Oberflächen-Aufruf, keine durch das Werkzeug ausgelöste fachliche Änderung.
- Logs: `logged` schreibt nur Methode, Route-Muster, Status, Dauer; `vosFail` nur Pfad (enthält nur den Werkzeugnamen) und Fehler, kein Subject, keine Eingabe, kein Ergebnis.
- `/vos/records`: `apiaries`, `hives`, `inspections`, `inspection_observations` nennen KI-Anwendung als Empfänger mit `third_party`, keine Drittlandübermittlung; `docs/datenschutz/imkerei.md` angepasst. Keine neue Datenart, keine Speicherung, `/vos/export`/`/vos/erase` unverändert ausreichend.
- Manifest-Texte de/en nur beschreibend, keine Anweisungen an das Modell; `personal: false` für die gelieferten Felder vertretbar (wie Club-Export).
- Modulgrenze: keine Kern-Pakete importiert, kein Docker-/Host-Zugriff; Produktivcode importiert nicht einmal `vosconform`.
- Lieferkette: keine neuen Abhängigkeiten.
- Härtung: Antwort über `writeJSON` mit `no-store` und `nosniff`; Fehler nur als Codes von vos-error.v1.
- Tests `go test ./modules/imkerei/internal/api -run 'MCP|Records'` grün.

Urteil: OK
