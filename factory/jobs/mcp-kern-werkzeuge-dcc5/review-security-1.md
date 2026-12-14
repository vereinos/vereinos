# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff `my_events`/`my_unread`: Beide laufen über `addTool` (`core/internal/mcp/tools.go`), d. h. `mayCall` prüft bei jedem Aufruf aktives Konto und `core.mcp.use` live. Bei Sperre oder Entzug kommt ein Fehlerergebnis ohne Daten, Prüfprotokoll `denied`. `TestCoreToolsRefusedAtCall` deckt das ab. Konto-ID kommt nur aus dem Token (`c.account`), kein Eingabeparameter, also keine Möglichkeit, fremde Konten abzufragen (IDOR).
- Sichtbarkeit `my_events`: Der Aufruf `calendar.Service.Events(ctx, c.account, from, to, loc, "")` ist derselbe Weg wie `GET /api/v1/calendar` (`calendar/http.go:132`). Damit gelten dieselben Filter: `visibleSources` mit Modulrechten (`provides.rights`) und `visibleWhere` für Konto, Rolle und `all`. Es gibt keinen Parameter für Quelle oder Zeitzone, also keine Erweiterung gegenüber der Oberfläche. `TestMyEventsLikeCalendar` vergleicht mit dem echten Kalender-Handler: eigene Rolle ja, fremde Rolle nein, fremdes Konto nein, verstecktes Modul nein.
- Verbotene Felder: `MyEvent` enthält kein `text`, `url`, `id` und keine Zielgruppe. Titel und Modulname sind auf `de`/`en` beschränkt (`deEn`). Der Test prüft die JSON-Schlüssel und dass „Geheimtext“ und „/kalender“ nicht im Ergebnis stehen.
- Eingabegrenzen: Das SDK-Schema (`additionalProperties: false`, `days` 1–31, Muster für `from`) prüft vor dem Handler. `eventsWindow` prüft zusätzlich das Kalenderdatum und das Fenster [heute − 30, heute + 365]. Die Abfrage umfasst höchstens 31 Tage und liefert höchstens 1000 Termine vom Kalender bzw. 100 im Ergebnis, mit `truncated`. Bei Fehlern kommt kein Kalenderaufruf (zählender Fake). `inputError` gibt nur feste Gründe zurück, die Eingabe wird nicht wiederholt.
- `my_unread`: Es kommen nur zwei Zahlen zurück. `notify.UnreadCount` filtert nach `account_id`, `inbox.UnopenedCount` nach dem Mitglied des eigenen Kontos. Ohne Mitglied ist das Ergebnis 0. Keine Titel oder Absender.
- Prüfprotokoll und Log: `recordCall` speichert nur Werkzeug und Ausgang. Ins Log kommen nur der Werkzeugname und Fehler aus Kalender oder Datenbank, ohne Inhalte. Eingabefehler werden nicht geloggt. `TestCoreToolsKeepNothing` prüft, dass Titel, Ort, Eingabedaten und die Zahlen weder im Prüfprotokoll noch im Log stehen.
- Kennzeichnung `personal`: `personal_tools` in `consent.go` ist eine Teilmenge von `tools`, nie `null`. Die Oberfläche filtert gegen `MCP_TOOLS` und `tools` und zeigt den Hinweis unter `my_events`. `my_unread` braucht als reine Zahl keinen Hinweis.
- `refuseHidden`: Prüft jetzt gegen `s.coreTools()`. Fehlt die Calendar-Option, gilt ein Aufruf von `my_events` als unbekanntes Werkzeug und wird nicht an ein Modul weitergeleitet. Modulwerkzeuge haben ein eigenes Namensschema.
- Verdrahtung: `mcp_wiring.go` setzt keine typisierten nil-Werte. Der Kalender wird in `newCore` früher gebaut, `wireCalendar` nutzt denselben Dienst wieder (genau eine Instanz, Purge unverändert).
- Nebenwirkung Schreibtisch-Export (`newClubExport` in `newDesk`): Der Desk-Teil (`clubexport/desk.go`) liest nur den Assistentenstand und Rechte und greift nicht auf `s.calendar` zu. Den Kalender nutzen nur `count`/`write` über `clubexport.NewHandler` (eigene Rechteprüfung), und dort war er schon vorher gesetzt. Die Rechte werden also nicht erweitert und die Desk-Ausgabe ändert sich nicht.
- Modulgrenzen: Module bekommen keine neuen Daten. Kalender und Benachrichtigungen werden nur über schmale Kern-Schnittstellen angebunden. Kein Modul-Vertrag geändert.
- DSGVO: Im Verzeichnis `calendar_events` sind KI-Anwendungen als Empfänger ergänzt (de/en), bei `mcp_connections` ist ergänzt, dass der Kern die Antworten nicht speichert. Keine neue Datenart, keine Speicherung, Löschfristen unverändert.
- Lieferkette: keine neue Abhängigkeit. `jsonschema-go` kam schon über das MCP-SDK.
- Tests `core/internal/mcp`, `calendar`, `records` und `cmd/vos-core -run MCP` laufen grün.

Urteil: OK
