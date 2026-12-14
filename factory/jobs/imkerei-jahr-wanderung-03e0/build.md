## Runde 1
Status: FERTIG
Commits: 5b5f4a0 imkerei: hive moves with history and a year report (W5) · 102532f e2e: check the print preview of the year report
Geändert:
- `modules/imkerei/internal/store/migrations/0019–0022_reserved.sql` – **Platzhalter `SELECT 1;`** für die parallelen Jobs W1–W4/W6; beim Merge durch deren echte Migrationen ersetzen (Nummernfolge muss lückenlos bleiben).
- `…/migrations/0023_hive_moves.sql` – Tabelle `hive_moves` (FKs CASCADE/SET NULL, Namenskopien, `move_group_id`, Index `(hive_id, date)`, Indizes für Stände und Verfasser).
- `store/moves.go` (neu) – `MoveHives`, `UndoMove`, `HiveMoves`, `moveHive` (gemeinsamer Weg), `moveFromUpdate` (eigene Funktion für den PATCH-Verlauf), `relocateHive`, `notInOpenHarvest`, Namen fremder Stände ausblenden, `authoredMoves`.
- `store/hives.go` – `UpdateHive`: bei neuem `ApiaryID` nur noch ein Aufruf `s.moveFromUpdate(…)`; der alte Block für Schnellkontrollen/Sammel-Durchsichten wanderte nach `relocateHive` (kleiner, klarer Eingriff wegen W2).
- `store/actions.go` – `Action.HarvestApiary` (`ApiaryRef`) für HARVEST-Aktionen, mit einer Abfrage, ohne Name/ID für unerreichte Stände.
- `store/yearreport.go` (neu) – `NewYearPeriod`, `YearReport` mit Rückrechnung von Status und Stand.
- `store/members.go` – Export (`Moves` je Volk, `AuthoredMoves`), `hive_moves` in `authoredTables` (Erase und Abgleich fehlender Verfasser).
- `store/hiveexport.go`, `module.json` – Spalte `since` („Am Stand seit“) im Völker-Export; Version 2026.11.18.
- `api/moves.go`, `api/yearreport.go` (neu), `api/server.go`, `api/apiaries.go` (`MoveError` → 400/409), `api/actions.go` (`harvestApiary`), `api/vos.go` (Export, `/vos/records` mit `hive_moves`).
- `ui/yearreport.go`, `ui/yearreport.css` (neu) – Druckseite (eine Stilangabe per Hash, kein Skript) und CSV (Punkt als Dezimalzeichen, Formelschutz), Texte de/en.
- Tests: `store/moves_test.go`, `store/yearreport_test.go` (tabellengetrieben, AK 6), `api/moves_test.go` (AK 2–5, 7–9), `ui/yearreport_test.go`; angepasst: Migrations-Zähler, `hiveexport_test` (Spalte `since`), Goldens `vos-export*.json` (nur `moves: []`/`authoredMoves: []`), `harvests_test.go` (siehe Hinweise), `mcptool_test` (Version).
- `packaging/module-images.json` – imkerei-Pin entfernt.
- Oberfläche: `components/move-dialog.tsx` (Dialog „Umsetzen“, auch für mehrere Völker), `components/hive-moves.tsx` (Eintrag „Umgesetzt“ Von → Nach, Rückgängig), `components/hive-actions.tsx` (Umzüge im Verlauf, Stand der Ernte), `pages/hive-detail.tsx` (Knopf „Umsetzen“), `pages/apiary-detail.tsx` („Völker umsetzen“), `pages/hive-form.tsx` (Standwahl nur noch beim Anlegen), `pages/year-report.tsx` (neu), Route/Menü (`app.tsx`, `lib/nav.ts`), Hooks/API/Typen, Fake-Server, Locales de/en (nur neue Schlüssel: `nav.yearReport`, `move.*`, `yearReport.*`).
- Tests Oberfläche: `src/moves.test.tsx` (Dialog, Mehrfachumsetzen, Verlauf, Jahresübersicht), Menü-Tests angepasst.
- e2e: `web/e2e/flows/imkerei/wanderung.spec.ts` (neu: Volk, Stand, Jahresübersicht, Druckvorschau per `emulateMedia('print')`), `grundablauf.spec.ts`/`steps.ts` (neuer Menüeintrag unter „Mehr“).
- Doku: `docs/datenschutz/imkerei.md` (neue Zeile `hive_moves`, Jahresübersicht bei Empfängern, Auskunft/Löschung), `modules/imkerei/README.md` (API-Tabelle, Abschnitte „Wanderung“ und „Jahresübersicht“).
Prüfungen: ./scripts/check – Go/gofmt/vet/Manifeste/i18n/shellcheck grün, keine übersprungenen Tests. Go (alle Pakete), imkerei-vitest (2085/2085), chat, topbar, ui grün. `web/app` (von diesem Job nicht berührt) hatte unter Last (load ~130 durch parallele Jobs) wechselnde Timeouts (domain-setup, admin-modules, export-access); einzeln laufen diese Tests grün. Endlauf nach dem letzten Commit: alles grün bis auf `web/app`-vitest (unter Last 59–270 Ausfälle, „Cannot read properties of null“/Timeouts); `role-edit` und `domain-setup` einzeln: 52/52 grün. Formal also **rot wegen Last**, nicht wegen dieses Jobs; bitte bei ruhiger Maschine `./scripts/check` erneut laufen lassen.
Browserprüfung: `./scripts/browsercheck` vollständig: 62/62 Läufe grün, aber Exit 2 wegen des 600-s-Zeitlimits unter Last (desktop-hell nicht ganz durch). Danach `--flow wanderung` in allen vier Projekten grün (Exit 0), zuletzt mit Druckvorschau. Hinweise „axe ungeprüft“ (color-contrast im geöffneten Dialog) wie bei den übrigen Abläufen, keine Befunde.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **Migrationen 0019–0022 sind Platzhalter** (`SELECT 1;`, Dateien `00NN_reserved.sql`). Beim Merge mit W1–W4/W6 die Platzhalter durch deren Migrationen ersetzen; eine Datenbank, die schon mit Platzhaltern auf 23 migriert ist, bekäme deren Inhalt nicht (nur Entwicklungsstände betroffen).
- Rechte: Die Spec nennt `imkerei.voelker.lesen/schreiben`; das Modul hat diese Rechte nicht. Umgesetzt mit den bestehenden `imkerei.staende.lesen` (Jahresübersicht, nur eigene Stände über `store.Owner(sub)`) und `imkerei.staende.schreiben` (Umsetzen, Rolle EDITOR an Quelle und Ziel).
- Datum: Ein Umzug speichert den Beginn des Tags in der Zeitzone des Vereins; „vor dem letzten Umzug“ und „in der Zukunft“ werden tagesgenau geprüft. Mehrere Umzüge am selben Tag sind erlaubt; der jüngste ist der zuletzt geschriebene (`rowid`).
- Jahresübersicht: Zustand „am Tag D“ = nach allen Einträgen von D. Verluste = Statuswechsel nach DEAD nach dem 1.11. bis einschließlich 1.5. Völkerzahl zählt nur `ACTIVE`. Ein Volk erscheint, wenn es Zahlen hat oder im Zeitraum bestand und zu Beginn nicht aufgegeben war.
- `TestHarvestMovedHive` (api) bewegte ein Volk aus einer offenen Ernte – das ist jetzt 409 (Spec). Der Test prüft das nun und stellt den Altfall (vor W5 verschobenes Volk) per SQL her; der Rest des Tests ist unverändert.
- „Hilfe de/en“: Eine Hilfeseite der Imkerei gibt es in `docs/hilfe` nicht; eine neue Kernhilfeseite hätte `web/app` (HELP_PAGES) und `hilfe_test.go` berührt und mit parallelen Jobs kollidiert. Die Hilfe steckt in den Texten der Oberfläche (Infotext der Jahresübersicht, Hinweise im Dialog, de+en) und in README/Verarbeitungsverzeichnis. Falls eine eigene Hilfeseite gewünscht ist, als Folge.
- Menülabel „Jahreszahlen“ (≤ 12 Zeichen-Regel des Menüs), Seitentitel „Jahresübersicht“.

## Runde 2
Status: FERTIG
Commits: a33c60b Merge branch 'main' into factory/imkerei-jahr-wanderung-03e0 · 77a1b89 imkerei: hide deleted apiary names from helpers, clearer moves
Geändert:
- Merge mit main: einziger Konflikt `docs/datenschutz/imkerei.md` (main benennt „Charge“ → „Honigcharge“); main-Fassung übernommen, Zeile `hive_moves`, Absatz Jahresbilanz, Auskunft (`moves`/`authoredMoves`) und Löschung („auch an Umzügen“) wieder eingesetzt. Platzhalter 0019–0022 unverändert.
- `store/moves.go` – `hideApiaries(…, owner, …)`: Ist `from_apiary_id`/`to_apiary_id` NULL (Stand gelöscht), bekommt nur die Rolle OWNER am heutigen Stand des Volks die Namenskopie, alle anderen `nil`. `MoveError` mit `Reason` (`openHarvest`/`notLatest`/`sourceGone`) und `HarvestID`; `Is` vergleicht nach Meldung, damit `errors.Is` mit den Sentinels weiter geht.
- `store/moves_test.go` – Stand A gelöscht: Halterin sieht „Garten“, Editor und Helfer nur `nil`.
- `api/moves.go`, `api/apiaries.go` – 409 eines Umzugs/Rückgängig als `{…, reason, harvestId?}`; `api/moves_test.go` prüft beides.
- `web/imkerei`: `useOpenHarvestHives` (hooks.ts) liest die offenen Ernten des Stands mit ihren Völkern; `move-dialog.tsx` zeigt den Hinweis nur, wenn ein gewähltes Volk darin steht, mit Link „Zur Ernte“, und sperrt „Umsetzen“ (mit `aria-describedby`); 409 nach dem Absenden ebenfalls mit Link. `hive-moves.tsx` – `moveConflict`, `HarvestLink`, Rückgängig mit einer Meldung je Ursache und Handlungshinweis (`move.undo.conflict.{notLatest,sourceGone,openHarvest,other}`).
- Begriff: überall „Jahresbilanz“ (Menü, Seitentitel, Offline-Text, Druckseite, CSV-Datei `jahresbilanz-JJJJ.csv`, README, Datenschutz, e2e). Englisch blieb „Year report“.
- `year-report.tsx` – Offline ein fokussierbarer Knopf (`aria-disabled`, nicht `disabled`) mit `aria-describedby`; Jahreswechsel setzt den Stichtag auf den 1.1. zurück; Spaltenköpfe ausgeschrieben (Behandlungen, Durchsichten, Eingewintert, Ausgewintert, Am Stichtag), Tabelle `min-w-[56rem]` in der scrollbaren Region; Satz, wofür die CSV ist.
- Fake-Server und `moves.test.tsx`: Hinweis nur bei betroffenem Volk, kein Hinweis bei fremdem Volk, 409 mit Link, Rückgängig je Ursache, Stichtag-Reset, Offline-Knopf fokussierbar.
Prüfungen: ./scripts/check – gofmt, vet, Go-Tests (alle Pakete, keine übersprungenen), fuzz, Signaturen, Manifeste, i18n, shellcheck grün; ui/topbar/chat-vitest grün. Unter Last (load 90–117 durch parallele Jobs) brachen `web/app` (nicht berührt) und einmal ein Timeout in `imkerei/src/i18n.test.tsx` (30 s) bzw. SIGKILL ab. Danach nacheinander wiederholt (`vitest run --maxWorkers=4 --testTimeout=60000`): imkerei 2093/2093, app 2171/2171 grün. Formal: grün bis auf lastbedingte Abbrüche; bitte bei ruhiger Maschine noch einmal `./scripts/check`.
Browserprüfung: `./scripts/browsercheck --flow wanderung` – 4/4 grün (Exit 0), Hinweise „axe ungeprüft“ wie Runde 1.
Review-Punkte:
- Security 1 (mittel, gelöschter Stand) – behoben, mit Store-Test.
- UX 1 (Begriff) – behoben: „Jahresübersicht“ (15 Zeichen) passt nicht in die 12-Zeichen-Regel des Menüs, daher überall „Jahresbilanz“ (Vorschlag des Reviews). Bewusste Abweichung vom Spec-Wort „Jahresübersicht“.
- UX 2 (Hinweis offene Ernte) – behoben: nur bei betroffenem Volk, Link zur Ernte, Knopf gesperrt; 409 ebenfalls mit Link.
- UX 3 (`move.undo.conflict`) – behoben: eine Meldung je Ursache mit Handlungshinweis (Server liefert `reason`).
- UX 4 / Code 4 (Hilfeseite) – **bewusste Abweichung**: keine Seite unter `docs/hilfe`. Eine neue Hilfeseite berührt `web/app` (HELP_PAGES) und `docs/hilfe/hilfe_test.go`, wo parallele Jobs gerade ändern (gerade kam `kalender` aus main). Erklärungen stehen in der Oberfläche (Infotext Jahresbilanz, Dialoghinweise, Fehlermeldungen mit Handlungshinweis, de+en), im README und im Verarbeitungsverzeichnis. Als Folge für das Backlog: „Hilfeseite Imkerei: Wanderung, Rückgängig, Jahresbilanz (de/en)“.
- UX 5 (Kurzformen) – behoben, ausgeschrieben.
- UX 6 (wofür CSV) – behoben, ein Satz unter den Knöpfen.
- UX 7 (Link „Umsetzen“ im Formularhinweis) – nicht übernommen: optional, der Knopf steht eine Seite zurück im Kopf des Volks; ein zweiter Einstieg aus dem Formular würde den Dialog über dem Formular öffnen.
- UX 8 (Rückgängig ohne Rückfrage) – nicht übernommen: optional; Rückgängig verschiebt das Volk und löscht einen Verlaufseintrag, die Rückfrage nennt den Zielstand.
- UI 1 (Offline-Link) – behoben. UI 2 (Stichtag) – behoben. UI 3 (Kartenansicht schmal) – optional, nicht übernommen; die Tabelle scrollt in einer fokussierbaren Region. UI 4 – kein Handlungsbedarf.
- Code 1–3, 5 – zur Kenntnis, nichts zu tun.
Hinweise für Reviewer:
- `hideApiaries` nutzt bei `HiveMoves` die Rolle am heutigen Stand des Volks, bei `MoveHives` die Rolle am Ziel (dort steht das Volk danach).
- `harvestId` im 409 nennt nur eine Ernte am Stand, den der Aufrufer mit Rolle EDITOR erreicht; kein neues Leck.
- Der Dialog lädt die Details offener Ernten des Stands (meist 0–1 Abfrage); der Server bleibt die Prüfung.

## Runde 3
Status: FERTIG
Commits: 14c8579 imkerei: undo the reformatting of the web files
Geändert:
- web/imkerei/src/api/hooks.ts, components/hive-moves.tsx, components/move-dialog.tsx, moves.test.tsx, pages/year-report.tsx, test/fake-server.ts – auf den Stand vor 77a1b89 (a33c60b) zurückgesetzt und nur die inhaltlichen Änderungen jener Runde im Stil des Pakets (einfache Anführungszeichen, bisherige Umbrüche) von Hand neu eingespielt; kein Formatierer. hive-moves.tsx war ebenfalls umformatiert und ist mit erfasst; die übrigen Dateien aus 77a1b89 (Go, Locales, e2e, app-nav.test.tsx) waren nicht umformatiert.
- Gleichheit belegt: beide Fassungen (77a1b89 und neu) über den TypeScript-Parser ohne Kommentare, Anführungszeichen-Stil und Umbrüche normalisiert – identisch; Kommentare einzeln verglichen – identisch. Einzige Abweichung: in move-dialog.tsx ein Leerzeichen als Text zwischen `{t(…)}` und `{conflict.harvestId && …}` statt `{" "}` (gleiche Ausgabe).
Diff-Größe (`git diff main...HEAD`, die sechs Dateien):
- vorher: hooks.ts +741/−246, fake-server.ts +1785/−670, moves.test.tsx +617, year-report.tsx +406, move-dialog.tsx +259, hive-moves.tsx +157
- nachher: hooks.ts +55, fake-server.ts +98, moves.test.tsx +384, year-report.tsx +286, move-dialog.tsx +184, hive-moves.tsx +121 (nur hinzugefügte Zeilen, keine gelöschten)
- ganzer Job: 7088+/1004− → 4251+/88−; Änderung von 77a1b89 an diesen Dateien: 3340+/1275− → 175+/31−
Prüfungen: ./scripts/check – grün (skipped 0, beim ersten Lauf ohne Wiederholung); ./scripts/browsercheck --flow wanderung – grün, Exit 0, 4/4 (desktop/mobile, hell/dunkel)
Review-Punkte:
- review-code-2 Nr. 1 (Umformatierung): behoben.
- review-code-2 Nr. 2, 3: kein Handlungsbedarf laut Review.
Hinweise für Reviewer: `git diff main...HEAD -- web/imkerei/src` zeigt jetzt nur inhaltliche Zeilen; das Verhalten ist gegenüber Runde 2 unverändert.

## Merge mit W1–W4
Status: FERTIG
Commits: 46ffc74 Merge branch 'main' into factory/imkerei-jahr-wanderung-03e0
Konflikte und Auflösung (Absicht beider Seiten erhalten):
- Migrationen: die Platzhalter 0019–0022_reserved.sql entfallen, es gelten 0019_varroa, 0020_offline_create, 0021_tasks, 0022_queens von main; 0023_hive_moves bleibt. TestMigrations erwartet 23; alle Migrationstests prüfen gegen latest(t).
- store/hives.go + store/moves.go: UpdateHive behält den Weg von W5 (moveFromUpdate → moveHive → relocateHive). Der Nachlauf von main in UpdateHive (Schnellkontrollen **und Varroa-Zählungen** mitnehmen, Sammel-Durchsichten verlassen) steckt jetzt in relocateHive, das auch Umzug und „Rückgängig“ nutzen. Aufgaben (W3) folgen über den Trigger tasks_follow_hive beim UPDATE von hives.apiary_id, Königinnen (W4) über ihr Volk; beides ohne Code.
- store/members.go: authoredTables um varroa_counts und hive_moves; dropUnlinkedClientIDs (W2) bleibt; HiveExport mit Moves und VarroaCounts; Export mit AuthoredMoves, Tasks/TaskSettings, AuthoredVarroaCounts, VarroaThresholds; Kommentare nennen Umzüge und Varroa-Zählungen.
- api/vos.go, vos_test.go: Export-JSON mit moves/varroaCounts je Volk und authoredMoves vor authoredVarroaCounts; Golden-Dateien per `go test -run Golden -update` neu (Unterschied zu main nur `moves: []` und `authoredMoves: []`).
- api/server.go, apiaries.go: Store-Interface und Routen beider Seiten; Fehlerfälle für Königin, client_id_reused und MoveError nebeneinander; Helfer-Präfixe von main (varroa-counts, queens) – Umzüge liegen unter /api/hives, der Jahresbericht bleibt ohne Helfer.
- api/moves.go: parseDay von W5 hieß wie parseDay von W1 (andere Signatur) → in parseLocalDay umbenannt (auch yearreport.go). inspections_test.go: das doppelte env.exec von W5 entfernt (main hat dasselbe in queens_test.go).
- web: app.tsx (beide Seiten), types/index.ts (moves + queens + tasks), apiary-detail.tsx/hive-detail.tsx (Icons Truck + Weight, Kommentar von main, MoveDialog + apiaryName), hive-actions.tsx auf der Fassung von main (Warteschlange W2, Bearbeiten aus der Warteschlange) mit den Umzügen von W5 in derselben Liste (entries aus Aktionen + Umzügen; „noch nichts“ erst, wenn beides leer ist), Erntestand-Hinweis und MoveUndo.
Zusätzlich angepasst:
- web/imkerei/src/api/hooks.ts: invalidateMoved lädt nach Umzug/Rückgängig auch Aufgaben, Varroa-Daten und Königinnen neu (sie tragen den Stand ihres Volks).
- web/imkerei/src/test/fake-server.ts: Umzug und Rückgängig nehmen die Aufgaben des Volks mit (wie der Trigger).
- Tests: store/moves_test.go TestMoveTakesAlong – Volk mit offener Aufgabe, Varroa-Zählung und aktiver Königin: Umzug, Rückgängig und Standwechsel im Formular nehmen alles mit; der Betrachter mit Freigabe nur für den alten Stand sieht sie danach nicht mehr (geprüft: ohne varroa_counts in relocateHive rot). moves.test.tsx „takes the open task and the queen of the hive along“.
- Doku: modules/imkerei/README.md (Wanderung → Mitziehen), docs/datenschutz/imkerei.md (Zeile Umzüge: was mitzieht und wer es danach sieht).
- Modulversion bleibt 2026.11.18 (stand schon so).
Prüfungen: ./scripts/check – grün (# skipped 0, ohne Wiederholung); ./scripts/browsercheck --flow wanderung, koenigin, aktionen-offline – je grün, Exit 0, 4/4 (der rote Selbsttest ist absichtlich).
Hinweise für Reviewer: hive-actions.tsx gegen main lesen (`git diff main -- web/imkerei/src/components/hive-actions.tsx`); relocateHive in store/moves.go ist jetzt die einzige Stelle, die beim Standwechsel abhängige Tabellen mitnimmt.
