## Runde 1
Status: FERTIG
Commits: 1488c8a mcp: add core tools my_events and my_unread
Geändert:
- `core/internal/mcp/tools.go` – Katalog um `my_events` (personal) und `my_unread`; Feld `personal` und `needs` (Werkzeug nur mit Calendar- bzw. Unread-Option); `coreTools()`; `inputError` für Eingabefehler mit kurzem Grund (Prüfprotokoll `error`, kein Log); Eingabeschema von `my_events` mit `days` 1–31 und Muster für `from`; Schnittstellen `Calendar` und `Unread`.
- `core/internal/mcp/mcp.go` – `Options.Calendar`, `Options.Unread`.
- `core/internal/mcp/consent.go` – `personal_tools` in `GET /api/v1/mcp/requests/{id}` (nie `null`).
- `core/internal/mcp/endpoint.go` – `refuseHidden` nimmt die verfügbaren Kern-Werkzeuge, damit ein fehlendes `my_events` ein unbekanntes Werkzeug bleibt (kein `denied`-Eintrag).
- `core/cmd/vos-core/main.go`, `calendar_wiring.go`, `clubexport_wiring.go` – Kalenderdienst wird in `newCore` vor dem Gateway gebaut (vorher erst in `newHandler`); `wireCalendar` nutzt ihn, Kommentar in `newClubExport` angepasst.
- `core/cmd/vos-core/mcp_wiring.go` – reicht Kalender und `mcpUnread{notify, inbox}` durch, nur wenn vorhanden (kein typisiertes nil).
- `core/internal/records/records.go` – `calendar_events`: Empfänger um KI-Anwendungen ergänzt (de/en); `mcp_connections`: Liste der nicht gespeicherten Antworten um Termine und Ungelesenes ergänzt.
- `web/app/src/lib/mcp.ts`, `pages/connect.tsx`, Locales de/en – `MCP_TOOLS` + `my_events`, `my_unread`; `personalTools` (fehlt/kein Array ⇒ `[]`); Hinweis `mcp.connect.personal` unter Kern-Werkzeugen aus `personal_tools`. Nur `de.json`/`en.json` geändert.
- `web/e2e/flows/core/ki-anwendungen.spec.ts` – Anfrage mit den neuen Werkzeugen und `personal_tools`; Hinweis erscheint jetzt zweimal.
- Doku: `docs/mcp.md` (Stand 29c, Tabelle mit Spalte „personenbezogen“, Abschnitt zu `my_events`, `personal_tools` in der Endpunkttabelle), `docs/datenschutz/mcp.md`, `docs/datenschutz/kalender.md`, `docs/hilfe/de|en/ki-anwendungen.md` (zwei Beispielfragen), `docs/architektur.md` Abschnitt 6.
- Tests: `core/internal/mcp/tools_test.go` (neu), `helpers_test.go` (zählender Fake-Kalender, Unread-Fake), `mcp_test.go`, `modules_test.go` (`call`/`list` jetzt auf `env`), `core/cmd/vos-core/mcp_wiring_test.go` (`TestMCPUnreadWiring` mit echtem notify/inbox), `web/app/src/lib/mcp.test.ts`, `pages/connect.test.tsx`.
Prüfungen: ./scripts/check – grün (erster Lauf rot durch `admin-terminal.test.tsx` unter Last – nicht berührt, einzeln und im zweiten Gesamtlauf grün). `./scripts/browsercheck --core` – grün, 52/52, inkl. `core/ki-anwendungen` (Bericht `WT/.cache/browsercheck/20261111T073218Z`, Log `WT/.cache/browsercheck-core.log`).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AK 1 „in dieser Reihenfolge“: Das SDK sortiert `tools/list` nach Namen (schon bisher, siehe `names()` in `modules_test.go`). Die Katalogreihenfolge `club_info, whoami, [member_statistics,] my_events, my_unread` zeigt die Zustimmungsanfrage (`tools`); der Test prüft diese Reihenfolge dort und in `tools/list` die Menge samt Annotationen.
- AK 4: `days` 0/32/1,5, `from` nicht in der Form `YYYY-MM-DD` und unbekannte Schlüssel weist schon das Schema des SDK ab (kein Prüfprotokolleintrag, wie bei `club_info` mit fremden Argumenten). Ein unmögliches Datum (`2026-02-30`) und `from` außerhalb [heute − 30, heute + 365] lehnt der Handler ab: Fehlerergebnis „invalid input: …“, Prüfprotokoll `error`. In keinem Fall wird der Kalender gefragt (zählender Fake).
- AK 7: Sperre bzw. Entzug von `core.mcp.use` wird im Test innerhalb derselben Anfrage nach dem Bau der Werkzeugliste ausgelöst (über `Options.Modules`, das `allowedTools` zuletzt aufruft); zwischen zwei Anfragen greifen ohnehin 401/403 vor dem SDK.
- `my_events` nutzt `calendar.Service.Events` (max. 1000) und kürzt selbst auf 100; `truncated` ist auch true, wenn der Kalender selbst `more` meldet.
- Titel und Modulname werden auf die Schlüssel `de`/`en` beschränkt.
- Golden-Dateien: Die Berichts-Goldens in `core/internal/dataexport/testdata` nutzen ein festes `goldenCore`, nicht `records.Core`; die Änderung am Verzeichnis braucht daher keine neuen Goldens (records-, ropa- und dataexport-Tests grün).
- Der Kalenderdienst entsteht jetzt früher; dadurch bekommt auch die Export-Kachel des Schreibtischs (`newClubExport` in `newDesk`) den Kalender. Vorher war `Options.Calendar` dort nil; Tests grün, bitte kurz prüfen, ob das unerwünscht ist (sonst den Kalender nur an das Gateway geben).
