# Imkerei W4: Königinnen
## Ziel
Imkerinnen und Imker wissen heute in VereinOS nicht, welche Königin in welchem Volk sitzt: Jahrgang, Zeichnung, Herkunft und Umweiselungen stehen nur im Kopf oder auf Papier, und der Ableger-Assistent merkt sich nur den Verbleib, ohne die Königin mitzuführen. Danach führt jedes Volk seine Königin mit Jahrgang, internationaler Farbe und Verlauf. Ein Ableger mit `MOVED_TO_NEW` nimmt die Königin wirklich mit, und am Volk und in der Durchsicht ist zu sehen, welche Königin man suchen muss.

## Umfang
- **Migration `0022_queens.sql`** (`modules/imkerei/internal/store/migrations/`): Tabelle `queens` (`id`, `owner_sub`, `hive_id` NULL-bar, `year` NULL-bar, `marked`, `clipped`, `source`, `status`, `line` ≤ 200, `notes` ≤ 5000, `installed_at`, `replaced_at`, `status_changed_at`, `created_at`, `updated_at`) und `queen_events` (`id`, `queen_id` ON DELETE CASCADE, `from_hive_id`/`to_hive_id` ON DELETE SET NULL, `date`, `kind`, `notes`). Höchstens eine Königin mit Status `ACTIVE`/`VIRGIN` je Volk (partieller UNIQUE-Index).
- **Werte:** `source` ∈ `OWN_REARING`, `PURCHASED`, `SWARM`, `SUPERSEDURE` (stille Umweiselung); `status` ∈ `VIRGIN`, `ACTIVE`, `REPLACED`, `DEAD`, `UNKNOWN` (wie Stockkarte); `kind` ∈ `INSTALL` (Einweiselung), `REQUEEN` (Umweiselung, vorige Königin wird `REPLACED`), `SPLIT`, `SPLIT_UNDO`, `TRANSFER`, `REMOVED`.
- **Farbe** wird nie gespeichert, sondern aus `year` gerechnet (Endziffer 1/6 weiß, 2/7 gelb, 3/8 rot, 4/9 grün, 5/0 blau); JSON-Feld `color` = `WHITE|YELLOW|RED|GREEN|BLUE` oder `null`. Eine Funktion in `internal/store/queens.go`, im Browser gespiegelt in `src/lib/queens.ts`.
- **Store/API** (`internal/store/queens.go`, `internal/api/queens.go`), Pfade und JSON-Formen nach Stockkarte (`queens.controller.ts`, `queen.schema.ts`), Felder `marked`/`clipped` statt `marking`, keine Zuchtwerte:
  - `POST /api/queens` (mit `hiveId` und `installedAt` → Ereignis `INSTALL`; hat das Volk schon eine aktive Königin, wird diese `REPLACED` und das Ereignis heißt `REQUEEN`), `GET /api/queens?hiveId=`, `GET/PATCH/DELETE /api/queens/{id}`, `POST /api/queens/{id}/transfer` (`toHiveId` oder `null` mit `status` `DEAD`/`UNKNOWN` → `REMOVED`), `GET /api/queens/{id}/history`, `GET /api/queens/hive/{hiveId}/history`.
  - `hiveJSON.activeQueen` (Liste und Einzelvolk) = `{id, hiveId, year, color, marked, clipped, status, source, installedAt}` oder `null`.
- **Ableger** (`internal/api/split.go`, `internal/store/split.go`): `queenId` ist erlaubt. Bei `MOVED_TO_NEW` zieht die angegebene oder sonst die aktive Königin der Mutter in die Tochter (Ereignis `SPLIT`). Ohne aktive Königin geht der Ableger trotzdem, aber ohne Umzug. `queenId` passt nicht zur Mutter oder gehört zu einer anderen Verbleib-Art → `400`. Rückgängig setzt sie zurück (`SPLIT_UNDO`), falls sie noch in der Tochter ist.
- **Oberfläche** (`web/imkerei`): Abschnitt **Königin** auf `/hives/:id` (Farbpunkt mit Text, Jahrgang, gezeichnet, geschnitten, Herkunft, Linie, seit, Verlauf der Ereignisse). Knöpfe „Königin eintragen“, „Umweiseln“, „Bearbeiten“ und „Entfernen“ (Tod/unbekannt), ab `EDITOR`, nicht bei archivierten Völkern, nur mit Netz. Assistent `src/pages/queen-form.tsx`. Im Ableger-Schritt „Königin“ steht die aktive Königin der Mutter im Text der Optionen. Ein `queenId` wird nicht gesendet. In Durchsicht-Formular und Runde steht neben „Königin gesehen“ ein Hinweis „Gezeichnet, blau (2025)“ aus `activeQueen`, wenn bekannt (ohne Netz nur, wenn schon geladen).
- **Farben:** fünf Fachfarben-Tokens `--vos-queen-white|yellow|red|green|blue` (hell/dunkel) in `web/ui/src/tokens.css`. Die Farbe steht immer zusätzlich als Text da.
- **Pflicht-Endpunkte:** `/vos/export` enthält eigene Königinnen (`owner_sub`) mit Ereignissen. `/vos/erase` löscht sie. `/vos/records` bekommt Einträge `queens` und `queen_events` (Zweck Imkerei, Frist bis zur Löschung; Freitexte können Personen nennen). Endgültiges Löschen eines Volks löscht dessen aktuelle Königinnen.
- **Doku/Version:** README-Abschnitt „Königinnen“ samt Ablegerregel (Zeile 471), i18n de+en (andere Sprachen fallen auf en zurück), `module.json` auf `2026.11.18` (endgültig beim Merge), Pin `imkerei` in `packaging/module-images.json` entfernen.

## Nicht im Umfang
Zucht (Mutter/Töchter, Belegstelle, Paarungsart, Zuchtwerte Sanftmut usw.), Weiselzellen- und Unbegattet-Fristen samt Warnungen, Königinnen ohne Netz (Warteschlange), MCP-Werkzeug, Vereinsexport (`clubexport`), eigene Seite „Alle Königinnen“, Fotos.

## Akzeptanzkriterien
1. `./scripts/check` ist grün. Die Migration 0022 läuft auf einer Datenbank mit Stand 0018–0021 ohne Fehler.
2. Farbtabelle tabellengetrieben getestet (Go und vitest): 2021→WHITE, 2022→YELLOW, 2023→RED, 2024→GREEN, 2025→BLUE, 2026→WHITE, `null`→`null`.
3. `POST /api/queens` mit `hiveId` legt Ereignis `INSTALL` an. Ein zweites `POST` für dasselbe Volk setzt die erste auf `REPLACED` (mit `replacedAt`), legt `REQUEEN` an, und `GET /api/hives/{id}` zeigt die neue als `activeQueen`.
4. Rechte (Test): `VIEWER` liest, `EDITOR` schreibt, Fremde und Unbekannte bekommen dasselbe `404`. `transfer` in ein Volk einer anderen Halterin → `403`. Ohne Hive nur die Halterin.
5. Ableger mit `MOVED_TO_NEW` verschiebt die aktive Königin in die Tochter (`SPLIT`-Ereignis). Rückgängig holt sie zurück. `queenId` einer fremden Königin → `400`. Der alte Test „queens are not supported yet“ ist ersetzt.
6. `/vos/export` enthält Königinnen und Ereignisse der Person. Nach `/vos/erase` sind beide leer. `vos module validate` akzeptiert die neuen `records`-Einträge.
7. Oberfläche (vitest mit fake-server): Königin eintragen über den Assistenten, Umweiseln und Entfernen erscheinen im Abschnitt und im Verlauf. „Später“ merkt, „Jetzt nicht“ verwirft. `VIEWER` sieht keine Knöpfe.
8. Durchsicht-Formular und Runde zeigen bei `activeQueen` den Hinweis mit Farbe und Text. Ohne Königin kein Hinweis.
9. `./scripts/browsercheck` für `/hives/:id` mit Königin und `queen-form` ist grün: 360 px/Desktop, hell/dunkel, CSP, axe. `no-fixed-colors` bleibt grün.

## Sicherheit & Datenschutz
Rechte wie beim Volk über den Stand (`imkerei.staende.lesen/schreiben`, Rolle `VIEWER`/`EDITOR`/`OWNER`). Eine Königin ohne Volk sieht nur `owner_sub`. Kein `created_by_sub`. `line` und `notes` sind Freitext und können Züchter nennen: nie in Logs, im Export, in `records` als personenbezogen möglich ausgewiesen. Löschfrist: bis zum Löschen durch die Person oder das endgültige Löschen des Volks. Modulgrenze: nur Kern-API, keine Kern-Pakete.

## Bedienung
Assistent „Königin eintragen“ / „Umweiseln“ mit zwei Schritten: (1) Jahrgang (vorbelegt aktuelles Jahr, Farbe live mit Text), gezeichnet, geschnitten, Herkunft; (2) Datum der Einweiselung, Linie, Notiz, Zusammenfassung. „Später“ merkt den Entwurf ohne Notiz/Linie lokal je Volk (wie Ableger, `lib/drafts.ts`). „Jetzt nicht“ verlässt den Assistenten ohne Speichern. Alle Texte über i18n (de + en). Fokus auf die Schritt-Überschrift, `aria-current` am Schritt.

## Vorbild
Stockkarte `apps/backend/src/queens/` und `packages/shared-schemas/src/queens/`: Statuswerte, Bewegungen als eigene Tabelle, „neue aktive Königin ersetzt die alte“, Königin wandert beim Ableger (`split.service.ts`, inkl. Rückgängig). Anders als Stockkarte: Farbe gerechnet statt gespeichert, Herkunft als feste Liste, ohne Zuchtteil.

## Später
Zucht und Stammbaum (Mutter, Töchter, Belegstelle, Paarungsart, Bewertung), unbegattete Königin mit Fristen und Erinnerung (mit W3), Königin ohne Netz, MCP-Werkzeug und Vereinsexport, Übersicht aller Königinnen mit Filter nach Jahrgang, weitere Sprachen.
