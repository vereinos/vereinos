## Runde 1
Status: FERTIG
Commits: cdca331 imkerei: queens with year colour, history and split move · 0cddd55 imkerei: keep the queen form mounted while the hive reloads after saving
Geändert:
- `modules/imkerei/internal/store/migrations/0022_queens.sql` – Tabellen `queens` (partieller UNIQUE-Index für ACTIVE/VIRGIN je Volk, `hive_id` ON DELETE CASCADE) und `queen_events` (from/to ON DELETE SET NULL).
- `modules/imkerei/internal/store/migrations/0019–0021_placeholder.sql` – **Platzhalter `SELECT 1;`** für die Migrationen der parallelen Jobs W1–W3; beim Merge durch deren Dateien ersetzen (Nummern bleiben, 0022 bleibt Königinnen).
- `internal/store/queens.go` (+ `queens_test.go`) – Farbe `QueenColor` (gerechnet), Zugriff über den Stand des Volks bzw. `owner_sub` ohne Volk, Anlegen mit INSTALL/REQUEEN, Ändern, Löschen, Umzug/Entfernen (TRANSFER/REMOVED), Verlauf je Königin und je Volk, Ableger-Umzug und Rückgängig, Export.
- `internal/store/{hives,round,split,members}.go` – `activeQueen` in `fillHives` und in der Runde; Ableger nimmt die Königin mit (SPLIT), Rückgängig holt sie zurück (SPLIT_UNDO), neuer Konfliktgrund `queens`; Export/Erase.
- `internal/api/queens.go` (+ `queens_test.go`) – Endpunkte nach Stockkarte; `server.go` Routen, Store-Interface, `/api/queens` in `helperPrefixes`; `apiaries.go` Fehlerabbildung; `hives.go`/`round.go` `activeQueen`; `split.go` `queenId` erlaubt; `vos.go` Export `queens` + Records `queens`, `queen_events`.
- Tests/Goldens: `split_test.go` (alter Test „queens are not supported yet“ ersetzt), `vos_test.go`, `store_test.go`/`sales_test.go` (Version 22), `mcptool_test.go` (Version), `testdata/round.json`, `vos-export*.json`.
- `modules/imkerei/module.json` 2026.11.18, `packaging/module-images.json` Pin `imkerei` entfernt, `modules/imkerei/README.md` Abschnitt „Königinnen“ und Ablegerregel.
- `web/ui/src/tokens.css` – Fachfarben `--vos-queen-white|yellow|red|green|blue` hell und `.dark`, Tailwind-Farben `bg-queen-*`.
- `web/imkerei`: `types/queens.ts`, `lib/queens.ts` (Farbtabelle), `api/queen-hooks.ts`, `components/queen.tsx` (Abschnitt, Farbpunkt, Hinweis, Entfernen-Dialog), `pages/queen-form.tsx` (Assistent), `lib/drafts.ts` (Königinnen-Entwurf ohne Linie/Notiz), Route in `app.tsx`, eine Zeile in `hive-detail.tsx`, Hinweis in `inspection-form.tsx` und `round-page.tsx`, Optionstexte in `split-wizard.tsx`, `types/actions.ts` (Grund `queens`), Locales de/en (nur neue Schlüssel: `queen.*`, `split.undo.reason.queens`, `split.step3.withQueen`), Fake-Server, `queens.test.tsx`.
- `web/e2e/flows/imkerei/koenigin.spec.ts` – Browserablauf Volk ohne/mit Königin, Assistent, Durchsicht-Hinweis, Umweiseln.

Prüfungen:
- Go (gofmt, vet, `go test ./...` inkl. aller Imkerei-Pakete), Manifeste, `vos module validate`: grün.
- `./scripts/check` als Ganzes: **rot nur durch Zeitlimits unter Last** (Load-Average 100–150 durch parallele Fabrik-Jobs): `web/app` (290 Tests „Test timed out in 5000ms“) bzw. im zweiten Lauf `web/chat` (`i18n.test.tsx`, 2 Zeitüberschreitungen). Beide Pakete hat dieser Job nicht geändert (außer dem gemeinsamen `tokens.css`). Einzeln nacheinander laufen sie grün: `web/chat` 272/272; `web/app` 2157/2158 mit einer Zeitüberschreitung in `role-edit-groups.test.tsx`, die Datei allein 12/12; `pnpm --filter @vereinos/e2e unit` 59 bestanden, 0 übersprungen. Ein voller grüner `./scripts/check` sollte bei normaler Last vor dem Merge noch einmal laufen.
- `web/imkerei` vitest: 74 Dateien, 2083 Tests grün, `# skipped 0`; Typecheck aller Pakete grün.
- `./scripts/browsercheck --flow koenigin`: grün in desktop-hell/-dunkel, mobile-hell/-dunkel (CSP, Konsole, axe, Overflow). Der volle Lauf aller Imkerei-Abläufe brach unter der Last am Zeitlimit von 600 s ab (Exit 2), alle bis dahin gelaufenen 64 Ablauf×Projekt-Läufe waren grün, `koenigin` in drei Projekten.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Platzhalter 0019–0021** müssen beim Merge durch die Migrationen von W1–W3 ersetzt werden; `TestMigrations` erwartet 22, `TestMigration0022` migriert eine Datenbank mit Stand 21.
- Zugriff: Eine Königin im Volk folgt dem Stand des Volks (VIEWER liest, EDITOR schreibt, Fremde/Unbekannte 404). Ohne Volk sieht sie nur `owner_sub` (Halterin des Stands beim Eintragen). Entfernt ein EDITOR sie, sieht er sie danach nicht mehr; die Antwort des `transfer` zeigt sie ihm einmal (gelesen als Halterin, Ereignisse mit seinen Rechten). Konto nur mit `imkerei.helfen`: keine Königin ohne Volk (403).
- `GET /api/queens/hive/{id}/history` zeigt alle Königinnen, die je im Volk waren, mit `hiveId`/Namen nur, wo der Leser das jetzige Volk erreicht; Linie/Notizen sieht, wer das Volk sieht.
- Rückgängig eines Ablegers: Hat die Mutter inzwischen eine eigene aktuelle Königin, kommt die zurückkehrende als `REPLACED`. Andere Königinnen in der Tochter sind ein neuer Konfliktgrund `queens` (sonst würden sie still mitgelöscht).
- `activeQueen` steht auch in der Runde (`/api/today/round/{apiaryId}`), damit der Hinweis dort ohne Netz aus dem Schnappschuss der Runde kommt; im Durchsicht-Formular ohne Netz nur, wenn Volk oder Völkerliste schon im Cache sind.
- Farbtokens sind die einzigen festen Farbwerte in `tokens.css` (Kommentar angepasst); der Farbpunkt hat einen Rand und steht immer neben dem Farbnamen.
- Zweiter Commit behebt einen Fehler, den die Browserprüfung fand: Nach dem Speichern lud das Volk neu, der Assistent wechselte den `key` (neu → umweiseln), wurde neu gemountet und die Navigation des Speicherns ging verloren.

## Runde 2
Status: FERTIG
Commits: f5f7db9 Merge branch 'main' into factory/imkerei-koeniginnen-c75f · 96bdf35 imkerei: undo of a split always brings its queen back
Geändert:
- `git merge main` ohne Konflikte (W6-Begriffe, Konzept Beiträge). Platzhalter 0019–0021 bleiben, bis W1–W3 gemergt sind.
- `internal/store/queens.go` – `returnQueenOnUndo` holt **jede** per `SPLIT` gekommene Königin zurück, die noch in der Tochter ist, egal mit welchem Status (Verlauf bleibt). Nur eine noch aktuelle wird `REPLACED`, wenn die Mutter inzwischen eine eigene aktuelle hat. `moveQueenOnSplit` prüft `owner_sub` gegen die Halterin des Stands der Tochter (`ErrQueenOtherOwner` → 403, wie bei `transfer`). `HiveQueenHistory` leert `line`/`notes` bei Königinnen ohne Volk oder in einem Volk, das der Leser nicht erreicht, außer für die Halterin. Die Dummy-Joins (`ON 0`) sind ersetzt durch eine eigene Spaltenliste `queenOnlyColumns` (mit `NULL` für Namen und Rolle).
- `internal/store/split.go` – Kommentar zu `undoConflict` verweist auf das Zurückholen.
- `internal/api/queens_test.go` – neuer `TestQueenSplitUndoKeepsQueen` (tabellengetrieben: als EDITOR Ableger mit `MOVED_TO_NEW`, PATCH auf `UNKNOWN`/`DEAD`/`REPLACED`/`VIRGIN`, dazu `UNKNOWN`/`ACTIVE` mit neuer Königin in der Mutter; Rückgängig ohne `force` → 200, die Königin existiert danach in der Mutter mit `SPLIT_UNDO,SPLIT,INSTALL` und dem erwarteten Status). Neuer `TestQueenSplitOtherKeeper` (Königin mit fremder `owner_sub` → 403, keine Tochter angelegt). `TestQueenRights` prüft jetzt: VIEWER sieht im Volksverlauf bei der entfernten Königin `line`/`notes` als `null`, die Halterin sieht sie.
- `web/imkerei` – `queenColorVar` entfernt. Verlauf über `eventText`: „Aus dem Volk genommen – tot / – Verbleib unbekannt“ (Status der Königin, solange sie ohne Volk ist), „Zurück ins Volk (Ableger rückgängig)“, Umsetzen mit Richtung und Namen („In das Volk „X“ gesetzt“ / „Aus dem Volk „X“ hierher gesetzt“, ohne erreichbares Volk allgemein). Assistent: „Zeichenfarbe: …“ nur bei „Gezeichnet“, sonst „Farbe des Jahrgangs: …“, ebenso in Zusammenfassung und Karte (`queen.field.color` ersetzt durch `markColor`/`yearColor`). Datum der Einweiselung höchstens heute (`max` am Feld, zod-Prüfung „Das Datum liegt in der Zukunft. Bitte heute oder früher.“). Locales de/en angepasst, unbenutzter Schlüssel `queen.history.event.TRANSFER` entfernt. Tests in `queens.test.tsx` (Live-Farbe vor/nach Haken, Zukunftsdatum blockiert das Speichern, Tabelle für `eventText`), `koenigin.spec.ts` (beide Farbtexte).
- `modules/imkerei/README.md` – Rückgängig mit jedem Status, 403 bei fremder Halterin beim Ableger, Linie/Notiz im Volksverlauf nur für die Halterin.
- `module.json` 2026.11.19 (main hat seit W6 schon 2026.11.18), `mcptool_test.go` angepasst.

Prüfungen:
- `./scripts/check` – grün (`✓ all checks passed`, `# skipped 0`). Im ersten Lauf rot: ein echter Fehler (i18n-Quelltest las `=> v <= …` als festen Text, umgeschrieben) und Zeitlimits in `web/app` unter Last ~100; der zweite Lauf war vollständig grün (app 2158/2158, imkerei 2094/2094).
- `./scripts/browsercheck --flow koenigin` – grün, 4/4 (desktop/mobile, hell/dunkel), Exit 0.

Review-Punkte:
- Security mittel (Rückgängig löscht Königin still): behoben nach Variante (a), mit Test des nachgestellten Falls.
- Security niedrig (Linie/Notiz im Volksverlauf): behoben, Test angepasst, README ergänzt.
- Code niedrig 1 (Dummy-Joins): behoben (`queenOnlyColumns`).
- Code niedrig 2 (Ableger in einen Stand einer anderen Halterin): behoben, Prüfung von `owner_sub` in `moveQueenOnSplit`, Test. Über die API greift vorher schon `ErrSplitOtherOwner`. Der neue Test setzt `owner_sub` darum direkt in der Datenbank.
- Code niedrig 3 (voller Check): erledigt, grün.
- UX 1–3, 5: behoben wie oben. UX 4 („Rückgängig statt Rückfrage“) und UX 6: laut Review kein Handlungsbedarf, nicht übernommen.
- UI 2 (`queenColorVar`): entfernt. UI 1: kein Handlungsbedarf. UI 3 (Entfernen destruktiv absetzen): optional, nicht übernommen. Die Rückfrage im Dialog fängt es ab, und das Modul hat noch keine destruktive Knopfvariante neben Outline.

Hinweise für Reviewer:
- `returnQueenOnUndo` läuft vor `DELETE FROM hives`. Eine per SPLIT gekommene Königin, die inzwischen per `transfer` woanders ist oder entfernt wurde, ist nicht mehr in der Tochter und bleibt unberührt.
- Der Grund im Verlauf („– tot“) kommt aus dem heutigen Status der Königin und erscheint nur, solange sie ohne Volk ist. Wurde sie später wieder eingesetzt, steht nur „Aus dem Volk genommen“.

## Merge mit W1–W3
Status: FERTIG
Commits: 2a19875 Merge branch 'main' into factory/imkerei-koeniginnen-c75f
Geändert:
- Migrationen: 0019_varroa, 0020_offline_create, 0021_tasks von main, Platzhalter 0019–0021 entfernt; `0022_queens.sql` bleibt. `TestMigrations` erwartet 22, `TestMigration0022` prüft `latest(t)` statt fester 22.
- `module.json` zurück auf 2026.11.18 (wie main, noch unveröffentlicht), `mcptool_test.go` angepasst.
- `store/members.go` – Export hat `Queens` und `Tasks`/`TaskSettings`; Erase beider Seiten automatisch zusammengeführt.
- `api/vos.go`, `api/vos_test.go` – Export mit `tasks`, `taskSettings`, danach `queens`; Golden-Dateien `testdata/vos-export*.json` mit `go test -update` neu erzeugt.
- `api/server.go` – Helfer-Präfixe mit `/api/varroa-counts` und `/api/queens`.
- `store/split.go` – `undoConflict` zählt Varroa-Zählungen (W1) und fremde Königinnen (W4) und bekommt die Mutter; Reihenfolge der Gründe `…quickChecks, varroaCounts, offspring, batches, queens, daughterChanged`. `types/actions.ts` `SPLIT_CONFLICT_REASONS` gleich.
- `web/imkerei` – Locales mit `tasks` und `queen` (beide Blöcke), `fake-server.ts` mit Imports und Feldern beider Seiten; `hive-detail.tsx` automatisch (Varroa-Abschnitt, Offline-Aktionen, Königin).
- Text-Fix en: `queen.form.dayError` „Please enter a date.“, dazu `yearError` „Please enter a year between 1900 and 2200, or leave it empty.“ (gleicher Grammatikfehler).
- `modules/imkerei/README.md` – Gründe beim Rückgängig um `varroaCounts` ergänzt (fehlte auf main), Helfer-Routen um `/api/queens` (fehlte in W4).
- `docs/datenschutz/imkerei.md` – Zeilen für Königinnen mit Verlauf und für den Merker „Später“ des Königin-Assistenten (fehlten in W4).
Prüfungen:
- `./scripts/check` – grün im ersten Lauf (`✓ all checks passed`, `# skipped 0`; app 2218/2218, imkerei 2193/2193).
- `./scripts/browsercheck --flow koenigin` – grün 4/4, Exit 0; `--flow varroa` – grün 4/4, Exit 0; `--flow aktionen-offline` – grün, Exit 0 (je ein Hinweis „axe ungeprüft“, kein Fehler).
Review-Punkte: keine offenen (alle Reviews OK).
Hinweise für Reviewer:
- Der Fake-Server der Oberfläche nennt bei 409 weiterhin weder `varroaCounts` noch `queens` – so war es auf beiden Seiten schon; der Server-Test deckt die Gründe ab.
