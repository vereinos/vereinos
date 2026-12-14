# Imkerei W5: Wanderung mit Verlauf und Jahresübersicht

## Ziel
Wer ein Volk auf einen anderen Stand umsetzt, ändert heute in `UpdateHive` (`modules/imkerei/internal/store/hives.go`) still `apiary_id`. Danach weiß niemand mehr, wann das Volk wo stand. Für die Tierseuchenkasse und die Vereinsstatistik fehlt außerdem eine Jahreszahl je Volk und insgesamt. Danach ist jede Wanderung eine Aktion mit Datum, die im Verlauf des Volks steht. Die Halterin bekommt eine Jahresübersicht, die sie drucken und als CSV herunterladen kann.

## Umfang
- **Migration 0023** (`store/migrations/0023_hive_moves.sql`): Tabelle `hive_moves` mit `id`, `hive_id` (FK, CASCADE), `move_group_id` (gleiche Kennung für Völker, die zusammen umgesetzt werden; als Vorbereitung für das Wanderschild), `date`, `from_apiary_id`/`to_apiary_id` (FK, `ON DELETE SET NULL`), `from_name`/`to_name` (Kopie des Standnamens beim Schreiben), `notes`, `created_by_sub`, `created_at`. Index `(hive_id, date)`. Eine eigene Tabelle statt eines neuen Typs in `actions`, weil die CHECK-Liste dort sonst ein Neuaufbau der Tabelle wäre. In der Oberfläche erscheint sie trotzdem als Aktion „Umgesetzt“. Bestehende Völker bekommen keinen nachträglich erfundenen Verlauf.
- **Store** (`store/moves.go`): `MoveHives(actor, hiveIDs, toApiary, date, notes)` setzt in einer Transaktion um. Rechte wie bisher: Rolle Editor an beiden Ständen und dieselbe Halterin. Schnellkontrollen ziehen mit, offene Sammel-Durchsichten werden wie bisher behandelt. Für das Datum gilt: nicht in der Zukunft und nicht vor dem letzten Umzug desselben Volks. `UndoMove` macht nur den jüngsten Umzug eines Volks rückgängig, das Volk geht dann zurück auf `from_apiary_id`. `UpdateHive` mit geändertem `ApiaryID` läuft über denselben Weg mit Datum heute. Auch alte Clients und die Offline-Warteschlange schreiben damit Verlauf. Ein Umzug wird mit 409 abgelehnt, solange das Volk in einer nicht abgeschlossenen Ernte am alten Stand steht.
- **API**: `POST /api/hives/moves` (`hiveIds`, `toApiaryId`, `date`, `notes`), `GET /api/hives/{id}/moves`, `DELETE /api/hives/{id}/moves/{moveId}`.
- **Herkunft des Honigs**: Sie steckt schon in `harvests.apiary_id`, und die Ernte bleibt beim Umsetzen am alten Stand. Neu ist nur, dass der Verlauf am Volk bei HARVEST-Aktionen den Stand der Ernte zeigt.
- **Jahresübersicht** (`store/yearreport.go`, `api/yearreport.go`): `GET /api/reports/year?basis=calendar|beeyear&year=2026&cutoff=YYYY-MM-DD`, dazu `…/print` (HTML) und `…/csv` nach dem Muster des Bestandsbuchs (`api/medicinerecord.go`). Das Bienenjahr 2026/27 läuft vom 1.8.2026 bis 31.7.2027. Je Volk und insgesamt enthält die Übersicht:
  - kg Honig: Summe der HARVEST-Aktionen abgeschlossener Ernten. Insgesamt zusätzlich je Stand der Ernte.
  - kg Futter: Summe `feeding_actions.amount_g`. Einträge ohne Gewicht werden als Anzahl gezeigt.
  - Anzahl Behandlungen (TREATMENT) und abgeschlossener Durchsichten.
  - Einwinterung (Völker ACTIVE am 1.11.), Auswinterung (ACTIVE am 1.5.) und Verluste (STATUS_CHANGE nach DEAD dazwischen). Beim Bienenjahr zählt der Winter darin, beim Kalenderjahr der Winter, der im Jahr endet.
  - Völkerzahl am Stichtag (Vorgabe 1.1. des Jahres), insgesamt und je Stand. Status und Stand werden aus Statuswechseln und `hive_moves` zurückgerechnet. Ohne Einträge gelten der heutige Status und Stand ab `installation_date`, sonst ab `created_at`.
- **Oberfläche** (`web/imkerei`):
  - Neue Seite „Jahresübersicht“ in der Navigation, nur für die Halterin. Dort Wahl Kalender-/Bienenjahr, Jahr und Stichtag, eine Tabelle insgesamt und eine je Volk, dazu die Knöpfe „Drucken“ und „CSV“.
  - Am Volk ersetzt der Dialog „Umsetzen“ (Zielstand, Datum, Notiz) die Standwahl im Volksformular.
  - Auf der Standseite lassen sich mehrere Völker gemeinsam umsetzen.
  - Der Verlauf am Volk zeigt die Umzüge (Von → Nach). Der jüngste lässt sich rückgängig machen.
- **Pflicht-Endpunkte**: `hive_moves` steht in `/vos/export`, `/vos/erase` und `/vos/records`. Den Völker-Export (`hiveexport.go`) ergänzt der Job um „seit“ (Datum des letzten Umzugs).
- Modulversion `2026.11.18` (endgültig beim Merge). Den imkerei-Pin in `packaging/module-images.json` entfernen. Docs: `docs/datenschutz/imkerei.md` und Hilfe de/en.

## Nicht im Umfang
- Wanderschild und Stockkarte je Volk als Druck. Das Datenmodell ist nur vorbereitet (`move_group_id`, Namenskopien, Datum).
- Jahresübersicht für Helfer und vereinsweit (Vorstand), außerdem einstellbare Winter-Stichtage.
- Den Bienenjahr-Beginn je Halterin wählen, und Diagramme.
- Umzüge offline als eigener Eintrag: Der PATCH-Weg der Warteschlange bleibt und schreibt Verlauf mit dem Sendedatum.

## Akzeptanzkriterien
1. Ein Store-Test setzt ein Volk mit Datum D von A nach B um. Danach gilt `hives.apiary_id = B`, und es gibt eine `hive_moves`-Zeile mit A/B, D und den Namenskopien. Schnellkontrollen ziehen mit.
2. Ein Datum in der Zukunft oder vor dem letzten Umzug gibt 400. Ein Zielstand einer anderen Halterin oder ohne Rolle Editor gibt 403 oder 404 wie bei `UpdateHive`. Steht das Volk in einer offenen Ernte am alten Stand, gibt es 409.
3. `PATCH /api/hives/{id}` mit neuem `apiaryId` schreibt ebenfalls eine `hive_moves`-Zeile mit dem Datum von heute (Test).
4. Rückgängig wird getestet: Nur der jüngste Umzug lässt sich löschen, das Volk steht danach wieder auf A. Ein älterer Umzug gibt 409.
5. Eine Ernte an A, danach der Umzug nach B: Die Ernte nennt weiter A. In der Jahresübersicht zählt der Honig zu Stand A, im Verlauf am Volk steht die Ernte mit Stand A (Test).
6. Ein tabellengetriebener Test der Jahresübersicht deckt ab: Kalender- gegen Bienenjahr (Grenzen 31.7./1.8., 31.12./1.1.), kg Honig, kg Futter (g/kg/l mit Dichte, Eintrag ohne Gewicht), Behandlungen, Durchsichten, Ein- und Auswinterung mit Verlust, und die Völkerzahl am Stichtag vor und nach einem Umzug bzw. Statuswechsel.
7. Die CSV hat eine Kopfzeile und Zahlen mit Punkt und schützt gegen Formel-Injektion (`=`, `+`, `-`, `@` am Anfang von Namen). Die Druckseite kommt unter der Modul-CSP ohne Inline-Skript aus (Test wie bei `printMedicineRecord`).
8. Ein Helfer bekommt auf `/api/reports/year*` 403. Im Verlauf eines Volks sieht er den Namen eines Stands, der nicht für ihn freigegeben ist, nicht, nur „anderer Stand“ (Test).
9. `/vos/export` enthält die Umzüge der Person, `/vos/erase` löscht sie bzw. ihre Verfasserangabe (Test). `./scripts/check` ist grün.
10. Oberfläche: vitest für Dialog „Umsetzen“, Mehrfachumsetzen, Verlauf und Jahresübersicht. Alle Texte stehen in de und en. `./scripts/browsercheck` ist grün für Volk, Stand und Jahresübersicht (360 px/Desktop, hell/dunkel, axe), und die Druckansicht wurde einmal mit Druckvorschau geprüft.

## Sicherheit & Datenschutz
- Für die Jahresübersicht gilt Recht `imkerei.voelker.lesen` und Rolle Owner. Gezählt werden nur Stände und Völker der Halterin. Umsetzen braucht `imkerei.voelker.schreiben` und Rolle Editor an Quelle und Ziel. Ein Umzug über Halterinnen hinweg ist nicht möglich.
- `hive_moves.notes` sind personenbezogen und werden nie geloggt. `created_by_sub` folgt den Regeln der Aktionen beim Löschen. Die Löschfrist ist die des Volks: Der Eintrag verschwindet mit dem Volk (CASCADE). Ein gelöschter Stand setzt die FK auf NULL, die Namenskopie bleibt.
- Die Übersicht enthält nur Zahlen und Volks- bzw. Standnamen, keine Notizen. Druck und CSV gehen nicht in Logs, und für CSV und Druck gilt `Cache-Control: no-store`.
- Modulgrenze: Das Modul nutzt nur die eigene SQLite-Datenbank und die Kern-API. Die neue Tabelle steht im Verarbeitungsverzeichnis.

## Bedienung
- Der Dialog „Umsetzen“ ist kein Assistent. Er hat „Abbrechen“ und „Umsetzen“, als Datum ist heute vorbelegt, und er weist auf eine offene Ernte hin.
- Die Jahresübersicht nimmt keine Eingaben auf, deshalb gibt es dort kein „Später“ oder „Jetzt nicht“. Ein Infotext erklärt das Bienenjahr und die Winter-Stichtage.
- Alle Texte laufen über i18n (`web/imkerei/src/locales/de.json`, `en.json`). Zahlen und Daten werden über die Locale formatiert. Die Druckseite wird über die Go-Locales des Moduls übersetzt, wie das Bestandsbuch.

## Vorbild
Stockkarte: Aktionen am Volk mit Datum (Verlauf) und Namenskopien wie bei `harvest_hives.hive_name`. Die Wanderung als eigene Aktion übernehmen wir aus der Wanderimkerei-Praxis (Von/Nach-Stand, gemeinsamer Umzug mehrerer Völker = Wanderschild-Grundlage). Druck und CSV folgen dem Muster des eigenen Bestandsbuchs.

## Später
- Wanderschild (Druck je `move_group_id` mit Betriebsdaten aus `keeper-profile`) und Stockkarte je Volk.
- Jahresübersicht für Helfer (nur freigegebene Stände) und vereinsweit für den Vorstand (eigenes Recht, nur Summen). Dazu der Export-Assistent als Art „Jahresübersicht“.
- Einstellbare Winter-Stichtage und Bienenjahr-Beginn; Umzug als eigener Offline-Eintrag mit Client-ID (zusammen mit W2).
- Kennzahlen aus W1 (Varroa) und W4 (Königinnen) in der Übersicht.
