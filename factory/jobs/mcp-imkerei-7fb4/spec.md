# MCP-Gateway Teil 29b-ii: erste Werkzeuge der Imkerei (#29)

## Ziel
Imkerinnen und Imker, die eine KI-Anwendung über das MCP-Gateway verbunden haben, können bisher nur Werkzeuge des Kerns aufrufen und nichts über ihre Stände und Völker fragen. Danach bietet die Imkerei über `provides.tools` (Vertrag `vos-mcp-tool.v1`, 29b) zwei lesende, datensparsame Werkzeuge an: Fragen wie „Welche Völker habe ich am Stand Garten, und wann war die letzte Durchsicht?“ lassen sich dann beantworten, ohne Notizen, Orte oder Namen von Personen weiterzugeben.

## Umfang
Nur `modules/imkerei` und Doku, kein Kern-Code (parallel läuft ein Sammeljob im Kern).

- **`module.json`**: `provides.tools` mit zwei Werkzeugen, beide `"right": "imkerei.staende.lesen"`, `"personal": false`, Titel/Beschreibung de+en (nur beschreibend, keine Anweisungen). Version `2026.11.1` → `2026.11.2`.
  1. `list_apiaries` („Stände auflisten“): Eingabe `{}` (keine Eigenschaften). Ergebnis `{"apiaries":[{"id","name","role","shared","hive_count"}],"truncated":bool}`. `role` = `OWNER`/`EDITOR`/`VIEWER`, `shared` = nicht eigener Stand, `hive_count` wie in `GET /api/apiaries`. **Nicht** enthalten: Ort, Koordinaten, Name der Halterin/des Halters, Foto, Einstellungen.
  2. `list_hives` („Völker auflisten“): Eingabe optional `apiary_id` (string, `maxLength` 64) und `status` (string, `enum` = `store.Statuses`, `maxLength` 20). Ohne `status` ohne `ARCHIVED` (wie die Oberfläche). Ergebnis `{"hives":[{"id","name","apiary_id","apiary","status","last_inspection","strength","overall_score"}],"truncated":bool}`. `last_inspection` nur als Datum `JJJJ-MM-TT` (Zeitzone des Vereins), `strength` und `overall_score` genau wie `lastInspectionStrength`/`lastInspectionOverallScore` in `GET /api/hives` (bei `data_driven` berechnet, sonst gespeichert; `null` ohne Durchsicht). **Nicht** enthalten: Notizen, Einweiselung, Position, Boxen, Abstammung, Warnungen.
- **Endpunkt** `GET /vos/mcp-tool/{name}` in neuer Datei `internal/api/mcptool.go`, registriert wie `/vos/club-export/{kind}` (Token zuerst, `vosMethod`, `subject()`): `input` als base64url ohne Padding → JSON-Objekt, selbst geprüft gegen dieselben Regeln wie das Manifest (unbekannte Schlüssel, falscher Typ, Länge, Enum ⇒ `400 invalid`); unbekanntes Werkzeug `404 not_found`; Antwort `{"contract":"vos-mcp-tool.v1","module":"imkerei","tool":…,"result":…,"is_error":false}` über `writeJSON` (no-store, nosniff).
- **Sichtbarkeit** wie in der Oberfläche und im Club-Export: `store.Actor{Sub: subject, Shares: fresh}` mit `fresh` aus `s.Directory.Current` (ohne frisches Verzeichnis nur eigene Stände, fail closed); alle Abfragen über `accessCTE` (`Store.Apiaries`, `Store.Hives`). Ein nicht erreichbarer oder unbekannter `apiary_id` ergibt eine leere Liste (keine Fehlermeldung, kein Rückschluss auf Existenz) – dieselbe Form wie für ein unbekanntes Subject.
- **Nur lesen:** keine Schreibzugriffe, auch keine Nebenwirkungen (also nicht `Store.Inspections`, das `markOverdue` ausführt).
- **Antwortgrenzen:** höchstens 100 Einträge je Antwort und höchstens ~56 KiB Ergebnis (gemessen wie in `clubExport`), danach `truncated: true`; Reihenfolge wie `Store.Hives`/`Store.Apiaries`. Die Beschreibung von `list_hives` nennt, dass man mit `apiary_id` eingrenzen kann.
- **Verarbeitungsverzeichnis** (`/vos/records`): bei `apiaries`, `hives`, `inspections`, `inspection_observations` Empfänger ergänzen („auf Abruf des Kontos über den Kern an eine KI-Anwendung, die die Person selbst verbunden hat – Dritte in eigener Verantwortung“) und `third_party` in `recipient_categories`; keine Drittlandübermittlung (wie Kern, `docs/datenschutz/mcp.md`).
- **Doku:** `modules/imkerei/README.md` neuer Abschnitt „KI-Anwendungen (MCP)“ (Werkzeuge, Felder, Grenzen, Datenschutz); `docs/datenschutz/imkerei.md` (Empfänger); `docs/mcp.md` nur die Zeile „Stand“ und eine kurze Tabelle der Imkerei-Werkzeuge; Beispiel `count_hives` in `sdk/pflicht-endpunkte.md` bleibt (ist nur Beispiel).

## Nicht im Umfang
Werkzeug `hive_summary` mit Durchsichtsdetails; Notizen oder andere Freitexte; Ort/Koordinaten; Namen von Halterinnen, Helfern, Verfassern; Bestandsbuch, Behandlungen, Lager; schreibende Werkzeuge; Änderungen am Kern, am SDK oder an der Oberfläche.

## Akzeptanzkriterien
1. `vos module validate modules/imkerei/module.json` ist grün; Version `2026.11.2`.
2. `conformtest.MCPTool` läuft im Imkerei-Test für beide Werkzeuge (`list_apiaries` mit `{}`, `list_hives` mit `{"status":"ACTIVE"}`) mit `Raw` grün.
3. Test: Anna sieht eigene Stände und einen mit ihr geteilten Stand (`shared: true`, `role: VIEWER`); ist das Verzeichnis nicht frisch, fehlt der geteilte Stand in beiden Werkzeugen.
4. Test: Bernd sieht Annas nicht geteilten Stand nicht; `list_hives` mit dessen `apiary_id` liefert `{"hives":[],"truncated":false}` ohne `is_error`.
5. Test: Antworten enthalten keine Notizen, keinen Ort, keine Koordinaten, keinen `owner_sub`/Namen (Prüfung auf die Schlüssel und auf einen Notiztext im Rumpf).
6. Test: `list_hives` ohne `status` ohne archivierte Völker, mit `status: "ARCHIVED"` nur diese; `last_inspection` ist ein Datum, `overall_score` gleich dem Wert aus `GET /api/hives`.
7. Test: Eingaben mit unbekanntem Schlüssel, falschem Typ, zu langem `apiary_id` oder Status außerhalb der Enum ⇒ `400 invalid`.
8. Test: Bei 150 Völkern höchstens 100 Einträge, `truncated: true`, Antwort besteht `vosconform.ValidateMCPTool` (≤ 64 KiB, auch mit langen Namen).
9. Test: Ein Aufruf ändert nichts (Daten/`updated_at` vorher = nachher, keine überfälligen Planungen umgestellt).
10. `/vos/records` besteht weiterhin die Konformität; die vier Einträge nennen `third_party`.
11. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Recht `imkerei.staende.lesen` und `core.mcp.use` prüft der Kern bei jedem Aufruf; das Modul begrenzt per paarweisem Subject und `accessCTE` auf die Sicht des Kontos, Freigaben nur bei frischem Verzeichnis.
- Datensparsam: nur Name, Rolle, Status, Zähler, Datum und Kennzahlen; keine Freitexte (verhindert auch Prompt-Injection über Notizen), keine Orte (oft Wohnort), keine Personennamen ⇒ `personal: false` vertretbar. Stand- und Volknamen können im Einzelfall auf Personen deuten (wie im Club-Export, dort ebenfalls nicht `personal`).
- Keine neue Datenart, keine Speicherung; Eingaben, Subject und Ergebnisse nie in Logs (Fehlerlog nur Route).
- Modulgrenze: nur Kern-API/SDK (`sdk/vosconform`, `conformtest`), kein Import von Kern-Paketen.

## Vorbild
Kern-Werkzeug `member_statistics` (29a) und `/vos/club-export/{kind}` der Imkerei (gleiche Sichtbarkeitslogik, Größenbegrenzung). Home Assistant MCP-Server: wenige, klar beschriebene Lese-Werkzeuge statt generischer Abfragen.

## Später
- `hive_summary` (letzte Durchsicht mit Bewertungen und Warnungen eines Volks).
- Optional Notizen als eigenes Werkzeug mit `personal: true`.
- Fällige/überfällige Durchsichten (braucht eine Lesevariante ohne `markOverdue`).
- Hilfe-Seite `/hilfe/ki-anwendungen` um Beispiele der Imkerei ergänzen.
