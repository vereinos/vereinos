# MCP-Gateway Teil 29c: eigene Termine und Ungelesenes als Kern-Werkzeuge

## Ziel
Wer eine KI-Anwendung mit dem eigenen Konto verbunden hat, kann bisher nur Vereinsname, eigene Rechte und Mitgliederzahlen abfragen. Danach beantwortet die Anwendung die häufigsten Alltagsfragen: „Welche Termine habe ich in den nächsten zwei Wochen?“ und „Habe ich etwas Neues?“. Die Werkzeuge bleiben lesend und datensparsam, und auch Kern-Werkzeuge werden jetzt gekennzeichnet, wenn ihr Ergebnis personenbezogene Daten enthalten kann.

## Umfang
- **`my_events`** (`core/internal/mcp/tools.go`, Katalog nach `member_statistics`): Termine, die das Konto im Kalender sieht (eigene, über Rolle, für alle), über `calendar.Service.Events` mit `source=""`. Kein Recht neben `core.mcp.use`: Der Kalender ist für jedes aktive Konto da, die Sichtbarkeit je Modul und Zielgruppe prüft `calendar` selbst.
  - Eingabe (typisiert über das SDK, `additionalProperties: false`): `from` (optional, `YYYY-MM-DD`, Vorgabe heute) und `days` (optional, ganze Zahl 1–31, Vorgabe 14). `from` muss zwischen heute − 30 Tagen und heute + 365 Tagen liegen. Zeitzone ist `calendar.DefaultZone` über `Location("")` (Annahme: der Verein hat noch keine eigene Zeitzone).
  - Ergebnis: `{time_zone, from, to (exklusiv), events: [{module, module_name: {de,en}, title: {de,en}, location?, all_day, start, end}], truncated}`; zeitgebundene Termine als RFC 3339 mit Offset in der Zeitzone, ganztägige als `YYYY-MM-DD` (Ende exklusiv). Höchstens 100 Termine, nach Beginn sortiert; `truncated` ist true, wenn mehr da sind. **Ohne** Text (Freitext bis 300 Zeichen), URL, ID und Zielgruppe.
  - Ungültige Eingabe ⇒ Fehlerergebnis (`isError`) mit kurzem Grund, ohne Kalenderabfrage, Prüfprotokoll `error`.
- **`my_unread`**: nur Zahlen – `{notifications, documents}` = ungelesene Benachrichtigungen (`notify.Service.UnreadCount`) und ungeöffnete Dokumente im eigenen Postfach (`inbox.Service.UnopenedCount`; ohne verknüpftes Mitglied 0). Keine Eingabe, kein Recht neben `core.mcp.use`, keine Titel, keine Absender.
- **Anbindung:** `mcp.Options` bekommt schmale Schnittstellen `Calendar` (Events + Location) und `Unread` (zwei Zähler); `core/cmd/vos-core/mcp_wiring.go` reicht die Dienste durch. Fehlt eine Schnittstelle (nil), fehlt das Werkzeug in `tools/list` und auf der Zustimmungsseite.
- **Kennzeichnung `personal` für Kern-Werkzeuge:** Katalogeintrag `tool` bekommt `personal bool`; `my_events` ist `personal: true` (Titel und Ort können Namen oder Adressen enthalten). Die Zustimmungsanfrage (`GET /api/v1/mcp/requests/{id}`) liefert zusätzlich `personal_tools: []string` (Teilmenge von `tools`, nie `null`).
- **Oberfläche** (`web/app/src/lib/mcp.ts`, `pages/connect.tsx`, Locales de/en): `MCP_TOOLS` um `my_events`, `my_unread`; Texte `mcp.tools.my_events`, `mcp.tools.my_unread`; unter einem Kern-Werkzeug aus `personal_tools` steht derselbe Hinweis wie bei Modulwerkzeugen (`mcp.connect.personal`). Fehlt `personal_tools` in der Antwort (älterer Kern), gilt die leere Liste.
- **Verzeichnis:** `core/internal/records` Eintrag `calendar_events`: Empfänger um „KI-Anwendungen, die das Konto selbst verbindet“ ergänzen (de/en), Golden-Dateien nachziehen.
- **Doku:** `docs/mcp.md` (Stand-Zeile, Werkzeugtabelle mit Spalte bzw. Hinweis „personenbezogen“), `docs/datenschutz/mcp.md` (Betroffene: in Terminen genannte Personen; was die Werkzeuge herausgeben), `docs/datenschutz/kalender.md` (Empfänger), `docs/hilfe/de|en/ki-anwendungen.md` (zwei Beispielfragen), `docs/architektur.md` Abschnitt 6 (Ist-Stand 29c, eine Zeile).
- Keine Migration, keine neue Abhängigkeit, kein neues Recht.

## Nicht im Umfang
- Inhalte von Benachrichtigungen oder Dokumenten, Titel der Absender, Termin-Texte und -Links.
- Eigene Zeitzone des Vereins oder je Konto; ein Eingabeparameter für die Zeitzone.
- Imkerei `hive_summary` (siehe Später); keine Änderung an Modulen oder am Modul-Vertrag.
- Schreibende Werkzeuge, z. B. „als gelesen markieren“.

## Akzeptanzkriterien
1. `tools/list` eines Kontos mit `core.mcp.use` (ohne `core.members.read`) enthält in dieser Reihenfolge `club_info`, `whoami`, `my_events`, `my_unread`; mit `core.members.read` steht `member_statistics` zwischen `whoami` und `my_events`. Alle tragen `readOnlyHint: true`, `idempotentHint: true`, `openWorldHint: false`.
2. `my_events` liefert genau die Termine, die `GET /api/v1/calendar` demselben Konto im selben Zeitraum zeigt: Test mit Terminen für das Konto, eine Rolle des Kontos, eine fremde Rolle, ein anderes Konto und `all`, sowie einem Modul, das das Konto nicht sehen darf – nur die sichtbaren erscheinen.
3. Ergebnis von `my_events` enthält kein Feld `text`, `url`, `id` oder Zielgruppe (Test prüft die JSON-Schlüssel); ganztägige Termine haben Datumswerte, zeitgebundene RFC 3339 mit Offset.
4. Vorgaben: ohne Eingabe Zeitraum heute bis heute + 14 Tage; `days: 0`, `days: 32`, `from` außerhalb [heute − 30, heute + 365], `from` kein Datum oder unbekannter Schlüssel ⇒ Fehlerergebnis ohne Daten, Prüfprotokoll `mcp.tool_call` mit Ausgang `error` (bzw. SDK-Schemafehler), keine Kalenderabfrage (Test mit zählendem Fake).
5. Mehr als 100 sichtbare Termine ⇒ genau 100, `truncated: true`.
6. `my_unread` liefert `{notifications, documents}` als Zahlen; gelesene Benachrichtigungen und geöffnete Dokumente zählen nicht; Konto ohne Mitglied ⇒ `documents: 0`; keine Titel im Ergebnis.
7. Gesperrtes Konto oder entzogenes `core.mcp.use` zwischen Liste und Aufruf ⇒ Fehlerergebnis ohne Daten, Prüfprotokoll `denied` (tabellengetriebener Test wie bei `member_statistics`).
8. `GET /api/v1/mcp/requests/{id}` enthält `personal_tools: ["my_events"]`; ohne Calendar-Option fehlt `my_events` in `tools` und `personal_tools`.
9. Oberfläche: `connect.test.tsx` zeigt unter `my_events` den Personen-Hinweis, unter `my_unread` nicht; `mcp.test.ts` parst `personal_tools` und fehlendes Feld als leere Liste; de und en haben alle neuen Schlüssel.
10. Prüfprotokoll und Log enthalten bei allen Aufrufen weder Eingabe noch Ergebnis (bestehender Test für `member_statistics` auf die neuen Werkzeuge ausgedehnt).
11. `./scripts/check` grün; `./scripts/browsercheck --core` für `/verbinden` ohne neue Befunde.

## Sicherheit & Datenschutz
- Nur lesend, nur Daten, die das Konto in der Oberfläche selbst sieht; Rechte live bei jedem Aufruf (`mayCall`), Sichtbarkeit der Termine wie im Kalender (aktives Konto, Modul sichtbar, Zielgruppe).
- `my_events` kann Namen und Orte anderer Personen enthalten ⇒ `personal: true`, Hinweis auf der Zustimmungsseite. Termin-Texte bleiben weg (Datensparsamkeit, weniger Anweisungsfläche für das Modell); Titel und Orte sind Inhalt, keine Anweisung (wie in `docs/mcp.md`).
- `my_unread` nur Zahlen über das eigene Konto.
- Keine neue Datenart, keine Speicherung, Löschfristen unverändert. Neue Werkzeuge kommen ohne neue Zustimmung (Entscheidung 2026-11-10), die Zustimmungsseite sagt das bereits.
- Modulgrenzen unberührt: Module erfahren nichts; Kalender- und Benachrichtigungsdienst werden nur über schmale Schnittstellen im Kern angebunden.

## Bedienung
Kein Assistent, nur die bestehende Seite `/verbinden`: zwei neue Zeilen in der Liste der Kern-Werkzeuge, bei `my_events` der vorhandene Hinweis „gibt personenbezogene Daten an die Anwendung weiter“. Alle Texte über i18n (de + en), Material-3-Tokens wie bisher.

## Vorbild
Stockkarte (MCP mit OAuth): Werkzeuge mit fest begrenztem Zeitraum und Höchstzahl samt `truncated`, statt offener Abfragen.

## Später
- Imkerei `hive_summary` (letzte abgeschlossene Durchsicht eines Volks: Datum, alle Bewertungen, Warnungs-Codes, Beobachtungen ohne Freitext; ohne Notizen) – eigener Modul-Job; `list_hives` liefert Datum, Stärke und Gesamtbewertung bereits.
- Termin-Text als eigenes `personal`-Werkzeug oder Parameter, falls gewünscht.
- Zeitzone des Vereins (Einstellung) statt `Europe/Berlin` für Kalender und `my_events`.
- Titel der ungelesenen Benachrichtigungen (`personal: true`) nach eigener Entscheidung.
