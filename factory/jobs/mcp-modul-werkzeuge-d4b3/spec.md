# MCP-Gateway Teil 29b (#29): lesende Werkzeuge der Module über provides.tools

## Ziel
Wer eine KI-Anwendung mit seinem Konto verbunden hat, sieht bisher nur drei Kern-Werkzeuge; die eigentlichen Vereinsdaten liegen in Modulen. Danach meldet ein Modul lesende Werkzeuge im Manifest an, der Kern listet sie je Konto (aktives Modul, Recht vorhanden), prüft die Eingabe und ruft das Modul mit Aufruf-Token und paarweisem Subject auf – mit denselben Regeln wie 29a (live geprüfte Rechte, Prüfprotokoll ohne Inhalte, Ratenbegrenzung).

## Umfang
- **Manifest** (`sdk/module.schema.json`, `core/internal/manifest`, Muster wie `validateExports`): `provides.tools`, 1–10 je `{name, title{de,en}, description{de,en}, right, personal, input}`.
  - `name` `^[a-z][a-z0-9]*(_[a-z0-9]+)*$`, 1–30 Zeichen (kein `__`), eindeutig. `title` je 1–60, `description` je 1–1024 Zeichen. `right` Pflicht und muss in `provides.rights` stehen (Go-Prüfung). `personal: bool` (Ergebnis enthält personenbezogene Daten).
  - `input`: eingeschränktes JSON-Schema, höchstens 4 KiB: `type: "object"`, `additionalProperties: false`, `properties` 0–8, `required` ⊆ Eigenschaften; Eigenschaft je `{type: string|integer|boolean, description ≤ 200}` plus bei string `maxLength` (Pflicht, ≤ 200), optional `enum` (≤ 20) oder `format: "date"`; bei integer optional `minimum`/`maximum`. Nichts sonst (kein `$ref`, keine Verschachtelung). Kein Feld für Schreibzugriff: **alle Modulwerkzeuge in 29b sind lesend**.
- **Name nach außen:** `<modul-id>__<name>` (z. B. `imkerei__count_hives`), höchstens 64 Zeichen und nur `[a-z0-9_-]` – passt zu den Namensgrenzen der verbreiteten Clients. Eindeutig, weil Modul-IDs keinen `_` enthalten und Namen kein `__`; Kern-Werkzeuge haben kein `__`.
- **Vertrag** `sdk/contracts/vos-mcp-tool.v1.json` + Abschnitt „Werkzeuge für KI-Anwendungen (optional)“ in `sdk/pflicht-endpunkte.md`: `GET /vos/mcp-tool/{name}?subject=…&input=<base64url ohne Padding des JSON-Objekts>`.
  - Annahme **GET statt POST:** `modcall` sendet keinen Rumpf, und das Aufruf-Token bindet über `vos_path` den ganzen Pfad samt Query – damit auch die Eingabe. Rohes JSON höchstens 1 KiB, damit das Token unter `MaxTokenLen` (4096) bleibt (Test rechnet das nach).
  - Antwort `200 {"contract":"vos-mcp-tool.v1","module","tool","result":{…},"is_error":bool}`; `result` ein JSON-Objekt, Antwort höchstens 64 KiB. `is_error: true` = fachlicher Fehler (z. B. „Stand nicht gefunden“), `result` dann `{"message": string ≤ 500}`. Sonst `vos-error.v1` (401 vor allem anderen, 400 `invalid`, 404 `not_found` für unbekanntes Werkzeug, 405).
  - Das Modul liefert nur, was das Konto hinter `subject` in seiner Oberfläche sehen darf, und ändert nichts. Unbekanntes Subject: leeres Ergebnis, kein Fehler.
- **SDK** `sdk/vosconform`: `ValidateMCPTool(body, module, tool)`; `conformtest.MCPTool(t, call, opts{ModuleID, Tool, Input, Subject, UnknownSubject})` prüft 401 ohne Token, gültige Antwort, 400 bei kaputtem `input`, 404 unbekanntes Werkzeug, 405 bei POST.
- **Kern** `core/internal/modcall`: `MCPToolTarget(name, subject, input []byte)`, `MaxMCPToolAnswer = 64 KiB`. `core/internal/mcp`:
  - `Options.Modules` (aktive Module mit Manifest und Upstream, wie bei `clubexport`), `Options.Caller` (`modcall.Client`), `Options.Subjects` (`oidc.Provider.Subject`). Verdrahtung in `core/cmd/vos-core`.
  - `allowedTools` ergänzt nach den Kern-Werkzeugen die Modulwerkzeuge aktiver Module, deren `right` das Konto hat (sortiert nach Modul-ID, dann Manifest-Reihenfolge). `tools/list` liefert Name, Titel (en), Beschreibung (en), `inputSchema` aus dem Manifest, Annotationen `readOnlyHint`, `idempotentHint`, `openWorldHint:false` – gesetzt vom Kern, nicht vom Modul.
  - Aufruf: `mayCall` (Konto aktiv, `core.mcp.use`, `right`) → Modul noch aktiv → Eingabe gegen das Schema prüfen (`jsonschema-go`, schon Abhängigkeit; ungültig ⇒ Werkzeugfehler ohne Modulaufruf) → kanonisches JSON → `modcall.Do` mit 8 s Zeitlimit (innerhalb der 10 s von `/mcp`) → Antwort prüfen (`contract`, `module`, `tool`, Objekt, Größe). Ergebnis als `structuredContent` plus JSON-Text in `content`; `is_error` ⇒ `isError` mit der Meldung. Modul nicht erreichbar, Zeitüberschreitung oder ungültige Antwort ⇒ generischer Fehler „module unavailable“, Ausgang `error`.
  - Prüfprotokoll `mcp.tool_call` wie bisher plus Feld `module`; nie Eingabe, Ergebnis, Subject.
  - Zustimmungsseite: `GET /api/v1/mcp/requests/{id}` bekommt zusätzlich `module_tools: [{name, module, module_name{de,en}, title{de,en}, personal}]` (`tools` bleibt für Kern-Werkzeuge).
- **Oberfläche** `web/app/src/pages/connect.tsx`: Modulwerkzeuge unter den Kern-Werkzeugen, gruppiert nach Modul, Titel in der Sprache der Oberfläche (Rückfall en→de); bei `personal` der Hinweis „gibt personenbezogene Daten an die Anwendung weiter“; Satz, dass später aktivierte Module und neu vergebene Rechte weitere lesende Werkzeuge freischalten. Texte über i18n (de + en).
- **Doku:** `docs/mcp.md` (Abschnitt Modulwerkzeuge, Namensschema, Ablauf), `docs/datenschutz/mcp.md` (Betroffene/Empfänger bei `personal`), `docs/architektur.md` Abschnitte 4 und 6, `docs/hilfe/de/ki-anwendungen.md`.
- Keine Migration (Verbindungen speichern keine Werkzeugliste). Erster Nutzer ist ein **Testmodul** (httptest, prüft das Token mit `modcall.Verify`); `modules/imkerei` bleibt unberührt, dort läuft gerade Export c-iii.

## Nicht im Umfang
Schreibende Werkzeuge; Werkzeuge der Imkerei (Später); `outputSchema`; Ressourcen und Prompts von MCP; Werkzeugwahl je Verbindung; Pseudonymisierung der Ergebnisse; Kern-Werkzeuge aus 29c; die zwei Punkte zur Ratenbegrenzung aus mcp-gateway-b5e0 (eigener kleiner Job).

## Akzeptanzkriterien
1. `vos module validate` lehnt ab: `right` nicht in `provides.rights`, doppelter oder ungültiger `name` (auch mit `__`, > 30 Zeichen), fehlendes `title`/`description` de/en, `input` mit `$ref`, Verschachtelung, fehlendem `maxLength`, `additionalProperties` ≠ false, > 8 Eigenschaften oder > 4 KiB; nimmt ein gültiges Beispiel an (Tests in `manifest`, Schema-Testdaten).
2. `vosconform.ValidateMCPTool` erkennt gültige und ungültige Antworten (falscher `contract`/`tool`, `result` kein Objekt, `is_error` ohne `message`, > 64 KiB) – tabellengetrieben; `conformtest.MCPTool` läuft grün gegen das Referenzmodul und rot gegen kaputte Varianten.
3. `tools/list` zeigt `testmod__count_items` nur bei aktivem Modul und vorhandenem Recht, mit `readOnlyHint: true` und dem Schema aus dem Manifest; Recht entzogen oder Modul deaktiviert ⇒ beim nächsten Request weg.
4. Aufruf ohne Recht ⇒ Fehlerergebnis ohne Daten, Ausgang `denied`; ungültige Eingabe (falscher Typ, zusätzliche Eigenschaft, zu lang) ⇒ Fehlerergebnis – jeweils **ohne** Aufruf beim Testmodul (zählt Aufrufe).
5. Gültiger Aufruf: Testmodul sah ein gültiges Aufruf-Token mit passendem `vos_path`, das paarweise Subject des Kontos für dieses Modul und die Eingabe; der Client bekommt `structuredContent` und Text. `is_error: true` kommt als `isError` mit der Meldung an.
6. Testmodul langsamer als 8 s, nicht erreichbar, Antwort ungültig oder zu groß ⇒ generischer Fehler, Ausgang `error`, Log ohne Subject/Eingabe/Ergebnis.
7. Prüfprotokoll `mcp.tool_call` enthält Werkzeug, Modul, Ausgang, aber keine Eingabe, kein Ergebnis, kein Subject (Test durchsucht den Eintrag nach den Werten).
8. Größte erlaubte Eingabe (1 KiB) mit längstem Subject ergibt ein Token ≤ `MaxTokenLen`.
9. Zustimmungsseite zeigt Modulwerkzeuge gruppiert mit Titel und `personal`-Hinweis (vitest, de + en); `./scripts/browsercheck --core` ohne neue Befunde.
10. `./scripts/check` grün.

## Sicherheit & Datenschutz
- Drei Ebenen: Kern prüft `core.mcp.use` + Werkzeugrecht bei jedem Aufruf live; Kern validiert die Eingabe vor dem Modulaufruf; das Modul begrenzt per paarweisem Subject auf die Sicht des Kontos. Module erfahren nicht, dass es ein MCP-Aufruf ist, und sehen weder Token noch Client.
- `readOnlyHint` setzt der Kern; ein Modul kann sich nicht als schreibend oder offen ausgeben. Titel und Beschreibungen erreichen das Modell – sie stammen aus dem vom Admin bestätigten Manifest; Ergebnistexte sind Inhalte, keine Anweisungen (Hinweis in `docs/mcp.md`).
- Personenbezogene Daten: Empfänger bleibt die selbst gewählte Anwendung (Art. 6 Abs. 1 lit. a, wie 29a); `personal` macht das auf der Zustimmungsseite je Werkzeug sichtbar. Der Kern speichert weder Eingaben noch Ergebnisse; neue Datenart entsteht nicht, Löschfristen unverändert.
- Grenzen: 1 KiB Eingabe, 64 KiB Antwort, 8 s, ≤ 10 Werkzeuge je Modul, bestehende Ratenbegrenzung je Konto; `modcall` loggt nie das Ziel.
- Modulgrenzen: Module importieren nur `sdk/`; Kern kennt keine Modultabellen.

## Bedienung
Kein Assistent; nur die bestehende Zustimmungsseite `/verbinden` wird ergänzt (Material-3-Tokens, i18n de + en, 360 px tauglich).

## Vorbild
Export-Vertrag `vos-club-export.v1` (Manifest-Anmeldung mit Recht, `modcall` mit Aufruf-Token und Subject, Antwortprüfung im Kern, `conformtest`); Home Assistant (Fähigkeiten deklarativ im Manifest); Stockkarte (MCP mit OAuth, nur lesend zuerst).

## Später
- **29b-ii Imkerei:** `imkerei__count_hives` (Zahl der Völker je Status auf den eigenen/geteilten Ständen, nicht `personal`) und `imkerei__list_hives` (Stand, Volk, Status, optional Filter `status`), Recht `imkerei.staende.lesen`, `conformtest`-Lauf – nach Export c-iii.
- Schreibende Werkzeuge mit eigener Kennzeichnung und erneuter Zustimmung; `outputSchema`; Beschreibung in Kontosprache.
- Eintrag „KI-Anwendungen“ im `vos-records`-Beitrag von Modulen mit `personal`-Werkzeugen.

## Offene Fragen
1. **Neue Werkzeuge in bestehenden Verbindungen** – *beantwortet (Maintainer, 2026-11-10): automatisch, ohne neue Zustimmung, keine Migration.* (nicht blockierend). Empfehlung: automatisch, ohne neue Zustimmung – wie in 29a folgt die Liste den Rechten; die Zustimmung lautet „lesen mit meinen Rechten“, ein Modul aktiviert nur die Administration, und die Person kann jederzeit trennen. Alternative (Werkzeugliste je Verbindung speichern, Migration 0038, neue Zustimmung bei Neuem) kostet Bedienung für wenig Gewinn.
2. **`personal`-Werkzeuge zulassen?** – *beantwortet (Maintainer, 2026-11-10): ja, mit Kennzeichnung und Hinweis auf der Zustimmungsseite.* (nicht blockierend). Empfehlung: ja, mit Kennzeichnung und Hinweis; die Person holt nur Daten, die sie selbst sehen darf, an eine selbst gewählte Anwendung. Alternative: in 29b nur nicht-personenbezogene Werkzeuge (dann entfällt `list_hives` mit Notizen u. ä.).
