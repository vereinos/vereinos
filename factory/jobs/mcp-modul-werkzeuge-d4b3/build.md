## Runde 1
Status: FERTIG
Commits: 68946b0 mcp: reading tools of modules via provides.tools (29b)
Geändert:
- `core/internal/manifest/tools.go` (neu), `manifest.go`: `provides.tools` mit Typen `Tool`/`ToolInput`/`ToolProperty`, `validateTools` (Name, Duplikate, Texte de/en, Recht in `provides.rights`, eingeschränktes Schema, 4 KiB), `ValidToolName`, `ToolID`, `ToolInput.Schema()`.
- `core/internal/manifest/tools_test.go` (neu), `tiles_test.go`: tabellengetriebene Fälle für Kern und Editor-Schema; der Test-Validator kann jetzt `maxProperties` und `propertyNames`.
- `sdk/module.schema.json`: `provides.tools` ergänzt (nur ergänzt, `exports` unverändert).
- `sdk/contracts/vos-mcp-tool.v1.json`, `sdk/vosconform/mcptool.go` (+Test): Vertrag, `ValidateMCPTool`, Grenzen (64 KiB, 1 KiB Eingabe, Meldung ≤ 500).
- `sdk/vosconform/conformtest/mcptool.go` (+Test): `MCPTool`, `MCPToolOptions`, `MCPToolTarget`; Referenzmodul grün, sechs kaputte Varianten rot.
- `core/internal/modcall/mcptool.go` (+Test): `MCPToolTarget`, `MaxMCPToolAnswer`, `MaxMCPToolInput`; Test rechnet das längste Token nach (3679 von 4096 Zeichen bei 1 KiB Eingabe, 256 Zeichen Subject vollständig escapt, langem Issuer, 32 Zeichen Modul-ID und 30 Zeichen Werkzeugname) und prüft es mit `Verify`.
- `core/internal/mcp/modules.go` (neu), `tools.go`, `endpoint.go`, `mcp.go`, `consent.go`: `Options.Modules/Caller/Subjects`, Modulwerkzeuge in `allowedTools`, Handler (mayCall → Modul aktiv → `checkInput` mit jsonschema-go + Datum + sichere Ganzzahlen + ≤ 1 KiB → modcall 8 s → `ValidateMCPTool`), `refuseHidden` kennt Modulwerkzeuge (denied mit Modul), `recordCall` mit Feld `module`, `module_tools` für die Zustimmungsseite.
- `core/internal/mcp/modules_test.go` (neu), `mcp_test.go`: Liste/Rechteentzug/Deaktivierung, gültiger Aufruf (Token, vos_path, Subject, Eingabe), is_error, Verweigerung, 12 ungültige Eingaben ohne Modulaufruf, 6 Fehlerfälle (langsam, weg, ungültig, falsches Werkzeug, zu groß, 500) mit Log ohne Subject/Eingabe/Ergebnis, Prüfprotokoll ohne Inhalte.
- `core/cmd/vos-core/mcp_wiring.go` (+Test): `mcpModules` (OIDC-Clients mit `provides.tools`, Upstream aus Ingress), Verdrahtung mit `c.moduleCalls` und `c.oidc`.
- `go.mod`: `github.com/google/jsonschema-go` von indirekt zu direkt (gleiche Version, go.sum unverändert; Begründung im Commit).
- `web/app/src/lib/mcp.ts` (+Test), `pages/connect.tsx` (+Test), Locales de/en: Modulwerkzeuge nach Modul gruppiert, Titel in Oberflächensprache (Rückfall en→de), Hinweis bei `personal`, Satz zu später freigeschalteten Werkzeugen.
- `web/e2e/flows/core/ki-anwendungen.spec.ts`: Zustimmung mit Modulwerkzeugen im Browser geprüft.
- Doku: `sdk/pflicht-endpunkte.md` (Abschnitt „Werkzeuge für KI-Anwendungen (optional)“, Fehler, Konformität), `docs/mcp.md` (Werkzeuge der Module, Namensschema, Ablauf, Hinweis „Ergebnisse sind Inhalte, keine Anweisungen“), `docs/datenschutz/mcp.md`, `docs/datenschutz/pruefprotokoll.md`, `docs/architektur.md` Abschnitte 4 und 6, Hilfe de und en.
- `spec.md`: offene Fragen 1 und 2 als beantwortet eingetragen (Maintainer 2026-11-10).
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core` – grün, 52/52 (Bericht `WT/.cache/browsercheck/20261110T155044Z`); Hinweise nur auf der Sicherheitsseite (Ziele < 48 px, axe ungeprüft), keine auf der Zustimmungsseite.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Ausgang im Prüfprotokoll: ungültige Eingabe ⇒ `error` (Spec legt es nicht fest), fachliches `is_error` des Moduls ⇒ `ok`, weil der Aufruf technisch gelang; beides in `docs/mcp.md` beschrieben.
- `tools/list` sortiert das SDK nach Namen; die Reihenfolge „Modul-ID, dann Manifest“ gilt für `allowedTools` und `module_tools` der Zustimmungsseite.
- Werkzeuge eines inaktiven Moduls sind beim Aufruf ein unbekanntes Werkzeug des SDK (ohne Eintrag im Prüfprotokoll); `denied` gibt es nur für aktive Module ohne Recht.
- Eigenschafts-`description` ist Pflicht (1–200), weil das Modell sie braucht; Titel und Beschreibungen erlauben keine Steuerzeichen, auch keinen Zeilenumbruch.
- `conformtest.MCPTool` prüft zusätzlich `400 subject_required` ohne Subject (wie club-export) und „Eingabe kein JSON“.
- `core/internal/manifest/manifest.go` und `sdk/module.schema.json` wurden nur ergänzt (Feld `Tools`, ein Aufruf von `validateTools`, Block `tools` nach `exports`); bei einem Merge mit Export c-iii können dort Konflikte entstehen.

## Runde 2 (Kleinkram)
Status: FERTIG
Commits: 000dea6 mcp: check the current right of a module tool at the call
Geändert:
- `core/internal/mcp/modules.go`: Handler sucht das Werkzeug zuerst frisch (`activeModuleTool`) und prüft dann `mayCall` mit `now.tool.Right`; Recht, Schema und Upstream stammen aus demselben Stand. `checkInput` iteriert über die vorhandenen Schlüssel statt über alle Eigenschaften (zwei flache `if` statt `switch`).
- `core/internal/mcp/modules_test.go`: `TestModuleToolRightChanged` – Recht ändert sich zwischen Liste und Aufruf (neue Anfrage) sowie innerhalb einer Anfrage zwischen Serveraufbau und Handler ⇒ altes Recht reicht nicht mehr (`denied`, Modul nicht gerufen), neues Recht allein reicht. Schlägt mit dem Code von Runde 1 fehl.
- `web/app/src/pages/connect.tsx`, Locales de/en (+`mcp.connect.moduleGroupUnnamed`), `connect.test.tsx`: Modul ohne Namen heißt „Aus einem weiteren Modul“ statt der ID (neuer Test); Satz `moreLater` neu formuliert, passt auch ohne Modulwerkzeuge.
- `docs/hilfe/de|en/ki-anwendungen.md`: gleicher Wortlaut wie die Oberfläche.
- `docs/mcp.md`: Ablauf eines Aufrufs in neuer Reihenfolge (erst aktuelles Manifest, dann Recht daraus).
Prüfungen: ./scripts/check – grün (Protokoll `WT/.cache/check-r2.log`).
Review-Punkte:
- Security 1 (Recht aus altem Stand): behoben, mit Test.
- Code 1 (doppelte Modul-Abfrage): begründet nicht übernommen. Die zweite Abfrage im Handler ist genau die frische Sicht, die Security 1 verlangt; sie zusammenzulegen hieße, wieder mit dem Stand vom Serveraufbau zu prüfen. Pro Aufruf bleiben es zwei Lesezugriffe im Speicher, kein Polling.
- Code 2 (Lesbarkeit `checkInput`): behoben.
- UX 1 (`moreLater`): umformuliert statt ausgeblendet, weil der Satz auch für Kern-Werkzeuge mit Recht (z. B. Mitgliederstatistik) gilt: „Bekommst du später weitere Rechte oder aktiviert die Administration neue Module, darf die Anwendung auch das lesen, ohne dass VereinOS noch einmal fragt.“
- UX 2 (Modul ohne Namen): Rückfall „Aus einem weiteren Modul“ / „From another module“. `name.en` ist im Manifest-Schema ohnehin Pflicht, der Rückfall greift also nur bei kaputten gespeicherten Daten.
Hinweise für Reviewer: Ändert sich das Recht während einer Anfrage, ist der Ausgang jetzt `denied` aus dem frischen Stand; ist das Modul inzwischen inaktiv, kommt `error`/„module unavailable“ vor jeder Rechteprüfung.
