## Runde 1
Status: FERTIG
Commits: d9dc3796 finanzen: require lines_sha256 on PUT budget lines
Geändert:
- `modules/finanzen/internal/store/budgets.go` – `SetBudgetLines(ctx, id, in, seen, sub)`: Vergleich `seen != d.LinesSHA256` → `ErrBudgetChanged` direkt nach `draftBudget`, vor Kategorieprüfung und DELETE/INSERT, im bestehenden `inTx` (`_txlock=immediate`); Doc-Kommentar (Errors) ergänzt.
- `modules/finanzen/internal/api/budgets.go`, `server.go` – `budgetLinesInput.LinesSHA256 *string`; fehlt/`null` → `ErrInvalid` (400) vor allem anderen; Interface-Signatur angepasst.
- `modules/finanzen/internal/store/budgetseen_test.go` (neu) – AK 2/3: tabellengetrieben (veralteter, formloser, leerer Hash, veralteter Hash + unbekannte Kategorie → `ErrBudgetChanged`; Reihenfolge `ErrInvalid`/`ErrNotFound`/`ErrBudgetAdopted` vor `ErrBudgetChanged` vor `ErrUnknownCategory`; Positionen und Prüfprotokoll unverändert), Konstante `emptyLinesSHA256` fest geprüft; AK 4: Wettlauf zweier Goroutinen mit gemeinsamem Startsignal auf der echten SQLite-Datei (genau einer `nil`, einer `ErrBudgetChanged`, Stand = Gewinner, genau ein `LINES_SET`).
- `modules/finanzen/internal/store/budgets_test.go`, `budgetcompare_test.go` – bestehende Aufrufe reichen den passenden Hash durch.
- `modules/finanzen/internal/api/budgets_test.go` – Helfer `setLines` liest den Stand vorher per GET; Ablehnungstabelle mit Hash, neue Fälle (ohne/`null`/Zahl → 400, unbekannte Version ohne Hash → 400 vor 404, fremder/formloser/großgeschriebener Hash → 409, falscher Hash + unbekannte Kategorie → 409), Hash des leeren Entwurfs fest geprüft, veralteter PUT auf befülltem Entwurf ändert weder Positionen noch Prüfprotokoll, beschlossene Version mit falschem Hash → `409 budget_adopted`.
- `web/finanzen/src/lib/api.ts` – `putBudgetLines(bid, lines, linesSha256)` sendet `lines_sha256`.
- `web/finanzen/src/pages/budget.tsx` – `save(lines, seen, done)`; Hinzufügen/Ändern (`LineDialog.onSave`) und Entfernen geben `b.lines_sha256` derselben `b` mit, aus deren `b.lines` `changedLines` gebaut hat; `send` reicht den Kontext `budgetLines` an `run` weiter (Ablauf bei 409 unverändert: Dialog zu, neu laden, Fehler auf der Seite).
- `web/finanzen/src/lib/errors.ts`, `locales/de.json`, `locales/en.json` – Kontext `budgetLines` für `budget_changed`, Text `error.code.budget_changed_budgetLines` im vom Maintainer bestätigten Wortlaut.
- `web/finanzen/src/test/fake-server.ts` – PUT prüft `lines_sha256` wie der Server (400 ohne String, 409 bei Abweichung; nach der Formprüfung der Positionen, vor den Kategorien).
- `web/finanzen/src/budget.test.tsx` – AK 5: Body-Hash bei Hinzufügen, Ändern, Entfernen; AK 6 (`it.each` für Hinzufügen und Entfernen): Fake-Server ändert zwischen Laden und Speichern, Dialog schließt, Liste/Version neu geladen, Hinweis `budget_changed_budgetLines`, Positionen auf dem Server unverändert; errorKey-/i18n-Test de+en; bestehender Body-Test um `lines_sha256` ergänzt.
- `web/e2e/flows/finanzen/haushalt.spec.ts` – AK 7 im `withLock('finanzen-budget')`: zweiter Zugriff per `fetch` (GET + PUT mit Hash) ändert „Versicherungen“, die Seite ändert dieselbe Position → Hinweis sichtbar, neuer Betrag gezeigt, erneutes Ändern gelingt; Bildschirmfoto „Haushaltsplan anderswo geändert“; die absichtliche 409 per `vos.expectAnswer` erlaubt; Zeitlimit 240 s → 480 s (siehe Hinweise).
- `docs/finanzen-verfahren.md` – Abschnitt 14: neuer Absatz „Stand-Schutz“ (Pflichtfeld, 400/409, Atomarität, keine Spur, Reihenfolge der Fehler), Routentabelle „mit `lines_sha256`“, Oberflächen-Absatz mit dem Hinweistext; Änderungsverzeichnis 2026.11.43 mit „Vertragsänderung an `PUT /api/budgets/{id}/lines`“.
- `modules/finanzen/README.md` – Stand 2026.11.43, Zeile zu `PUT …/lines` (Pflichtfeld, 400/409, leerer Entwurf = Hash von `[]`, Reihenfolge), Oberflächen-Absatz.
- `modules/finanzen/module.json` – Version 2026.11.43.
Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, „# skipped 0“).
- `./scripts/go-run go test -count=20 -run TestSetBudgetLinesRace ./modules/finanzen/internal/store/` – 20/20 PASS (zusätzlich mit `TestBudgetParallel` -count=20 grün). `-race` geht im Docker-Image ohne cgo nicht.
- vitest finanzen: 31 Dateien, 901 Tests grün; `pnpm -r typecheck` grün.
- `./scripts/browsercheck --module finanzen` – Exit 0, 80/80 grün, 171 Tests bestanden (Abläufe 467 s, Vorjahr 133 s, gesamt 601 s), Ordner `.cache/browsercheck/20261130T090729Z`.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Zeitlimit des E2E-Ablaufs: Der erste Browserlauf (240 s) scheiterte nur an der Zeit – die vier Projekte warten nacheinander auf den Lock `finanzen-budget`, der letzte brauchte zuletzt 5,3–5,9 min. Die Oberfläche war dabei richtig (Bildschirmfoto im Fehler zeigt den gespeicherten zweiten Versuch). Darum 480 s mit Kommentar.
- Die absichtliche 409 im E2E-Schritt löst sonst einen Konsolenbefund aus; erlaubt ist genau dieser Pfad mit Status 409 (`vos.expectAnswer`).
- Fake-Server: Die Reihenfolge 404/`budget_adopted` vor der Formprüfung war dort schon vorher anders als beim echten Server; nicht angefasst (enger Umfang).
- Enge Änderung ohne Umbenennen/Umsortieren wegen `finanzen-plan-folgejahr-cc7e`; die neuen Store-Tests stehen in einer eigenen Datei, um Konflikte in `budgets_test.go` klein zu halten.
- Der Hash wird nicht geloggt und steht nicht im Prüfprotokoll; keine Migration, kein neues Recht, keine andere Route berührt.

## Runde 2
Status: FERTIG
Commits: 652a2378 Merge main into factory/finanzen-plan-standschutz-d82e (Merge-Commit mit Konfliktauflösung und allen Nacharbeiten dieser Runde)
Geändert:
- Merge mit `main` (Plan Folgejahr, 2026.11.44): Konflikte nur in `modules/finanzen/module.json`, `modules/finanzen/README.md`, `docs/finanzen-verfahren.md` – Version **2026.11.46** (2026.11.45 bleibt frei für den vorher gemergten Job), README-Stand „2026.11.46, Stand-Schutz Haushaltsplan, Plan Folgejahr, …“, Änderungsverzeichnis: Eintrag 2026.11.46 nach 2026.11.44; „Pflicht seit“ (README) und Absatzüberschrift „Stand-Schutz … (2026.11.46)“ (Abschnitt 14) nachgezogen. `budget.tsx`, `fake-server.ts`, Locales, `budgets.go` automatisch gemergt, Folgejahr- und Stand-Schutz-Teile beide vorhanden.
- `modules/finanzen/internal/store/budgetnext_test.go` (aus main) – zwei `SetBudgetLines`-Aufrufe ohne Hash (Kompilierfehler nach dem Merge) senden jetzt `draft.LinesSHA256`/`copied.LinesSHA256`. Gesucht im ganzen Repo nach `SetBudgetLines`, `putBudgetLines`, `setLines(`, `/lines`: die API-Tests aus main (`budgetnext_test.go`, `sollist_test.go`, `budgetcompare_test.go`) gehen über den Helfer `setLines`, der den Hash schon liest; `folgejahr.spec.ts` und `finanzen-vorjahr/*` ändern Positionen nur über die Oberfläche, senden also keinen eigenen PUT; vitest von Folgejahr geht über den Fake-Server mit Hash.
- `web/e2e/flows/finanzen/haushalt.spec.ts` – **Ursache der langen Laufzeit gefunden und behoben:** Der in Runde 1 eingefügte zweite Zugriff (`page.evaluate` mit `fetch` PUT) las den Antwort-Body nicht. Chromium hielt die Anfrage dadurch offen, `networkidle` kam nach dem Neuladen nie, und jedes folgende `vos.check` wartete das volle `navigationTimeout` von 20 s (`check.ts`, `waitForLoadState('networkidle').catch(…)`). Nur das erste Projekt war nicht betroffen (dort kam `networkidle` vor dem PUT). Jetzt `await r.text()` mit Kommentar. Lock enger: „frühere Version“ und Druckansicht (beschlossene, unveränderliche Version, kein Zugriff auf den Entwurf) laufen nach dem Lock; `first` dafür außerhalb deklariert. Zeitlimit zurück auf **240 s** mit Rechnung im Kommentar. Kopfkommentar neu umbrochen. Hinweis „anderswo geändert“ wird vor dem Foto in die Mitte gescrollt (`scrollIntoView({ block: 'center' })`).
- `web/finanzen/src/budget.test.tsx` – 409-Test (`it.each`) um „change“ ergänzt (Ändern von Mitgliedsbeiträge → 409, Dialog zu, neu geladen, Hinweis, Server unverändert).
- `web/finanzen/src/test/fake-server.ts` – Kommentar zur abweichenden Fehlerreihenfolge (404/`budget_adopted` vor 400 bei PUT lines und adopt).
- `modules/finanzen/internal/store/budgetseen_test.go` – Kommentar „run with -count=20“.
Messung (Punkt 2), mit vorübergehenden Zeitstempeln je Projekt in einer Datei (nicht committet), Lauf `--flow finanzen/haushalt`:
- Vorher (Runde-1-Stand, nur Lock schon enger), Last 18 → 30, Ordner `.cache/browsercheck/probe-haushalt-1`: Lock gehalten mobile-hell 5,2 s, desktop-dunkel 88,2 s, desktop-hell 85,2 s, mobile-dunkel 85,6 s; der vierte Test 5,5 min. Instrumentierung von `vos.check` (`probe-haushalt-3`, Last ~25): in den Projekten 2–4 jede Prüfung `idle` = 20 004–20 009 ms, Screenshot+axe zusammen < 1 s; im ersten Projekt `idle` = 0 ms. Daraus die Ursache oben.
- Nachher (Body gelesen, Lock enger), `uptime` vorher 0,96 / nachher 1,85 (1-min-Load), Ordner `.cache/browsercheck/probe-haushalt-4`: Lock gehalten mobile-hell 3,3 s, desktop-hell 3,8 s, mobile-dunkel 4,0 s, desktop-dunkel 4,4 s; Test gesamt 9,8 / 12,8 / 16,8 / 21,3 s (der letzte inkl. Wartezeit auf drei Vorgänger); Durchgang 29 s.
- Rechnung: 4 × 5 s Lock + ~5 s außerhalb ≈ 25 s ruhig; selbst Faktor 10 unter Last (≈ 210 s) bleibt unter 240 s. Darum 240 s statt 480 s/360 s.
Prüfungen:
- `./scripts/check` – grün („✓ all checks passed“, „# skipped 0“), nach dem Commit noch einmal.
- `./scripts/browsercheck --module finanzen` – Exit 0, **84/84** grün, 175 Tests bestanden, Dauer 171 s (Runde 1: 601 s); Haushaltsplan je Projekt 7,9–10,5 s. Ordner `.cache/browsercheck/20261130T094959Z` (im WT). Last: `uptime` vorher 28,03 / 13,49 / 17,65 (Spitze durch andere Prozesse beim Start), nachher 5,03 / 9,48 / 15,40.
- Go-Tests `modules/finanzen/...` grün; vitest finanzen 31 Dateien, 907 Tests grün.
Review-Punkte:
- Code 1 (mittel, Zeitlimit): behoben – gemessen, Ursache (offener PUT ⇒ 20 s je Prüfung) behoben, Lock enger, Limit 240 s mit Rechnung; Kommentar neu umbrochen.
- Code 2 (niedrig, Fake-Server-Reihenfolge): Kommentar im Fake-Server ergänzt.
- Code 3 (niedrig, `-race`): Kommentar auf „-count=20“ gekürzt.
- Code 4 (niedrig, 409 bei „Ändern“): `it.each`-Fall „change“ ergänzt. Test „nach Neuladen mit neuem Hash“ nicht ergänzt (kein Kriterium; E2E deckt Hinweis → erneut speichern ab).
- Code 5: kein Handlungsbedarf.
- Code „Konflikte mit main“: aufgelöst wie oben, Version 2026.11.46 statt 45 (Vorgabe des Auftrags).
- UI 2 (Foto ohne Hinweis): behoben, angesehen: `.cache/browsercheck/20261130T094959Z/screenshots/finanzen/haushalt/mobile-hell/haushaltsplan/02-haushaltsplan-anderswo-geandert.png` (360 px hell, Hinweis vollständig unter der Kopfleiste im Bild); ebenso mobile-dunkel in `probe-haushalt-1`.
- UI 1 / UX 1 (Fokus auf Überschrift statt Hinweis): nicht geändert – gleiches Muster wie die anderen `budget_changed`-Hinweise, Reviews „hinnehmbar/optional“; gehört als gemeinsame Änderung aller Hinweise ins Backlog.
- UI 3, UX 2, Security: kein Handlungsbedarf, Wortlaut unverändert.
Hinweise für Reviewer:
- Die 20-s-Falle betrifft jeden E2E-Ablauf, der in `page.evaluate` ein `fetch` macht und den Body nicht liest; `check.ts` verschluckt den Timeout still. Ein Hinweis in `docs/browserpruefung.md` oder eine Warnung in `check.ts` bei `networkidle`-Timeout wäre ein guter Backlog-Eintrag (nicht in diesem Job geändert).
- Nach dem Lock: Anzeige `?version=<first>` und Druck lesen nur eine beschlossene Version; andere Projekte können in der Zeit einen neuen Entwurf anlegen, das ändert diese Seite nicht.
- Ordner `probe-haushalt-1…4` unter `.cache/browsercheck/` im WT sind Messläufe mit der vorübergehenden Instrumentierung.

## Abgleich mit main (nach F6-i)
Merge 06dbefa4: Konflikte in Verfahrensdoku, README, module.json aufgelöst (F6-i 2026.11.45 behalten, Stand-Schutz bleibt 2026.11.46, Änderungsverzeichnis 44 → 45 → 46); ./scripts/check grün (skipped 0).
