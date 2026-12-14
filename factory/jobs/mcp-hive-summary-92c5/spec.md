# MCP: Imkerei-Werkzeug `hive_summary` (letzte Durchsichten eines Volks)

## Ziel
Mit `list_apiaries` und `list_hives` (29b-ii) erfährt eine verbundene KI-Anwendung nur den Tag, die Stärke und die Gesamtbewertung der letzten Durchsicht. Auf Fragen wie „Wie hat sich Volk 3 in den letzten Durchsichten entwickelt, gab es Weiselzellen, reicht das Futter?“ kann sie deshalb nicht antworten. Danach liefert `hive_summary` für ein Volk die letzten abgeschlossenen Durchsichten mit Bewertungen und Beobachtungen, lesend und ohne Freitexte oder Personen.

## Umfang
Nur `modules/imkerei` und eine Zeile plus eine Tabellenzeile in `docs/mcp.md`. Kein Kern, kein SDK, keine Oberfläche (parallel läuft „Modul-Feinschliff“ in `web/`).

- **`module.json`**: drittes Werkzeug in `provides.tools`: `hive_summary`, Titel „Volk zusammenfassen“ / „Summarize hive“, `"right": "imkerei.staende.lesen"`, `"personal": false`. Eingabe `{"hive_id": {"type":"string","maxLength":64,"description":…}}` mit `"required": ["hive_id"]`, `additionalProperties: false`. Die Beschreibungen (de+en, je ≤ 1024 Zeichen, nur beschreibend) nennen Felder, Grenze 5, „hive_id aus list_hives“ und „ohne Notizen, Wetter, Maßnahmen, Verfasser“. Version `2026.11.2` → `2026.11.3`.
- **Ergebnis** (Annahme, Schlüssel in snake_case wie die übrigen Werkzeuge):
  `{"hive":{"id","name","apiary_id","apiary","status"}|null,"inspections":[…],"truncated":bool}`.
  Je Durchsicht: `date` (Tag `JJJJ-MM-TT` in der Zeitzone des Vereins), `overall_score`, `population_score`, `stores_score`, `queen_score`, `warnings` (Codes aus `score`, z. B. `swarm_preparation`, nie `null`) und `observations` mit `strength`, `capped_brood`, `uncapped_brood`, `honey_stores`, `pollen_stores`, `queen_cells`, `swarm_cells`, `supersedure_cells`, `queen_seen`, `total_frames`, `eggs_frames`, `uncapped_brood_frames`, `capped_brood_frames`, `drone_brood_frames`, `pollen_frames`, `nectar_frames`, `honey_frames`, `empty_frames`, `brood_pattern`, `additional`, `reminders` (Listen der Enum-Codes, nie `null`). Nicht beobachtete Werte sind `null`.
  - Bewertungen genau wie die Oberfläche: Am Stand mit `data_driven` `effectiveScore` (Gespeichertes vor Berechnetem) samt Warnungen; am Stand mit `subjective` nur die gespeicherten Werte, `warnings: []` (wie `hiveOut`/`inspectionOut`).
  - `brood_pattern` nur, wenn der gespeicherte Text in `broodPatterns` steht, sonst `null` (Schutz vor Freitext aus alten oder importierten Daten).
- **Auswahl:** nur Durchsichten mit Status `COMPLETED`, neueste zuerst (`date DESC, id DESC`), höchstens **5**; `truncated: true`, wenn es mehr gibt (Annahme: 6 lesen, 5 ausgeben). Geplante, überfällige und abgesagte Durchsichten fehlen.
- **Store:** neue lesende Methode in `internal/store/inspections.go`, z. B. `CompletedInspections(ctx, actor, hiveID string, limit int) ([]Inspection, error)`: über `accessCTE` + `inspectionsFrom`, lädt Beobachtungen, **keine** Aktionen, **ohne `markOverdue`**. Das Volk selbst über `getHive` (oder `Store.Hive`, beides nur lesend) mit derselben Sicht; Standname über `Store.Apiaries` wie in `toolHives`.
- **Endpunkt** `GET /vos/mcp-tool/hive_summary` in `internal/api/mcptool.go`: `toolInputs` um `hive_id` erweitern; `toolProperty` bekommt `required bool`, fehlender Pflichtschlüssel ⇒ `400 invalid` (gilt für alle Werkzeuge, bestehende haben keine Pflichtschlüssel). Sicht wie bisher: `store.Actor{Sub, Shares: fresh}` aus `s.Directory.Current`.
- **Kein Orakel:** unbekanntes, fremdes, über eine abgelaufene Freigabe nicht mehr erreichbares Volk, leeres `hive_id` und unbekanntes Subject ergeben alle exakt `{"hive":null,"inspections":[],"truncated":false}`, `is_error: false`.
- **Grenze:** Antwort ≤ 64 KiB (`vosconform.ValidateMCPTool`); bei 5 Einträgen ohne Freitexte reicht das auch mit längsten Volk- und Standnamen, `toolEntries` muss nicht greifen.
- **`/vos/records`:** keine neue Datenart; `hives`, `inspections`, `inspection_observations` nennen die KI-Anwendung schon (29b-ii). Keine Änderung.
- **Doku:** `modules/imkerei/README.md` Abschnitt „KI-Anwendungen (MCP)“: „zwei“ → „drei“ Werkzeuge, Tabellenzeile `hive_summary`, Sicht/Nur lesen/Datensparsam ergänzen, Pfadliste bei den Pflicht-Endpunkten. `docs/mcp.md`: Zeile „Stand“ und eine Tabellenzeile `imkerei__hive_summary`.

## Nicht im Umfang
Notizen, Wetter (Freitext), Temperatur, Maßnahmen/Aktionen (Fütterung, Behandlung, Zargen), Verfasser und Kennungen der Durchsichten; geplante oder überfällige Durchsichten; wählbare Anzahl (`limit`); Zeitzone des Vereins als eigenes Feld; Termin-Text als persönliches Kern-Werkzeug; Änderungen an Kern, SDK, Oberfläche, `docs/datenschutz/`.

## Akzeptanzkriterien
1. `vos module validate modules/imkerei/module.json` grün; Version `2026.11.3`; drei Werkzeuge, `hive_summary` mit `required: ["hive_id"]` und `personal: false`.
2. `conformtest.MCPTool` läuft für `hive_summary` mit `{"hive_id": <eigenes Volk>}` und `Raw` grün (neben den beiden bestehenden).
3. Test: Volk mit 7 abgeschlossenen, einer geplanten und einer abgesagten Durchsicht ⇒ genau 5 Einträge, neueste zuerst, nur `COMPLETED`, `truncated: true`; mit 5 abgeschlossenen ⇒ `truncated: false`.
4. Test: `date` ist der Tag in der Zeitzone des Vereins (Durchsicht kurz nach Mitternacht Ortszeit, also am Vortag in UTC).
5. Test: Bewertungen und Warnungen am `data_driven`-Stand gleich `score` aus `GET /api/inspections/{id}` (auch mit von Hand gesetzter Gesamtbewertung); am `subjective`-Stand die gespeicherten Werte und `warnings: []`.
6. Test: Beobachtungen (Zahl, Flag, `brood_pattern`, `additional`, `reminders`) kommen an; ein direkt in die Datenbank geschriebenes `brood_pattern` außerhalb der Enum ergibt `null`.
7. Test: Anna sieht ein mit ihr geteiltes Volk; bei nicht frischem Verzeichnis ergibt dasselbe `hive_id` die leere Antwort. Bernd bekommt für Annas Volk, ein erfundenes `hive_id` und `""` byte-gleich `{"hive":null,"inspections":[],"truncated":false}`.
8. Test: Rumpf enthält weder Notiz- noch Wettertext einer Durchsicht oder Aktion, noch `created_by`/Subject/Verfassernamen, noch Ort/Koordinaten (Prüfung auf Schlüsselmengen und Texte).
9. Test: fehlendes `hive_id`, falscher Typ, `null`, mehr als 64 Zeichen, unbekannter Schlüssel ⇒ `400 invalid`; `list_apiaries`/`list_hives` verhalten sich unverändert.
10. Test: Nur lesen – Dump aller Tabellen vor/nach gleich; eine überfällige `SCHEDULED`-Planung desselben Volks bleibt `SCHEDULED`.
11. Test: Volk- und Standname mit je maximaler Länge (Steuer-/Mehrbytezeichen), 5 voll ausgefüllte Durchsichten ⇒ besteht `vosconform.ValidateMCPTool`.
12. `TestVosRecordsV2` unverändert grün; Log enthält weder Subject noch `hive_id`; `./scripts/check` grün.

## Sicherheit & Datenschutz
- Recht `imkerei.staende.lesen` und `core.mcp.use` prüft der Kern; neue Werkzeuge kommen ohne neue Zustimmung (Entscheidung 2026-11-10), deshalb strikt lesend und datensparsam.
- Sicht nur über `accessCTE` mit paarweisem Subject, Freigaben nur bei frischem Verzeichnis (fail closed). Gleiche leere Antwort für fremd/unbekannt verhindert, dass Kennungen fremder Völker bestätigt werden.
- Ausgabe nur Datum, Zahlen, Flags und Enum-Codes; keine Freitexte (auch gegen Prompt-Injection), keine Personen, keine Orte ⇒ `personal: false`. Volk- und Standnamen bleiben wie bei `list_hives`.
- Keine Speicherung, keine neue Datenart, Löschfristen unverändert; Eingabe, Subject und Ergebnis nie im Log.
- Modulgrenze: nur SDK (`vosconform`, `conformtest` in Tests), keine Kern-Pakete.

## Vorbild
29b-ii `list_hives` (gleiche Sicht, Eingabeprüfung, leere Antwort) und die Stockkarte-Ansicht der Durchsichten (`inspectionOut`, `score.Effective`). Home Assistant MCP: kleine, eng geschnittene Lese-Werkzeuge mit fester Grenze statt freier Abfragen.

## Später
- Maßnahmen der letzten Durchsichten (Fütterung, Behandlung) ohne Notizen.
- Fällige/überfällige Durchsichten (Lesevariante ohne `markOverdue`).
- Termin-Text als eigenes persönliches Kern-Werkzeug; Zeitzone des Vereins in den Antworten.
- Notizen als eigenes Werkzeug mit `personal: true`.
