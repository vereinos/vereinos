## Runde 1
Status: FERTIG
Commits:
- c717d690 spenden: time budget for the year-end run, wizard error, records
- f5567748 e2e: setup wizard step 2 shows the way back to refused club data

Geändert:
- `modules/spenden/internal/api/runs.go`: Zeitbudget des Jahreslaufs (`runBudget` 20 s ab Beginn der Anfrage, injizierbare Uhr `runNow`, Blockgröße `runBatch` für Tests absenkbar); Prüfung vor jedem weiteren Spender und vor jedem weiteren Anschriftblock in `runSelect`; `remaining = len(list) − Index des ersten nicht bearbeiteten`; Log zusätzlich `budget_hit`.
- `modules/spenden/internal/api/runbudget_test.go` (neu): AK 1–3 und Fortschrittsregel.
- `modules/spenden/internal/api/records.go`: neuer Empfänger `noReaders` („Im Verein niemand über das Modul; Auskunft über /vos/export“, `recipient_categories: []`) für die sieben Datenarten.
- `modules/spenden/internal/api/vos_test.go`: `TestRecordsNoReaders` hält Verzeichnis und Doku-Tabelle gleich.
- `modules/spenden/internal/api/rolehints_test.go`: `TestRolesDocumented` verlangt die neue Formulierung und verbietet den alten Halbsatz.
- `docs/datenschutz/spenden.md`: Empfängerspalte der sieben Zeilen; Absatz S7-ii „Sie sehen dann, was die lesenden Routen des Moduls zeigen:“ (Liste unverändert) plus ein Satz, dass Kontokennungen und Prüfprotokoll keine Route zeigt.
- `modules/spenden/module.json`: nur `version` 2026.11.19 → 2026.11.20.
- `modules/spenden/README.md`: Jahreslauf (Zeitbudget, Fortschrittsregel, `budget_hit` im Log), Prüfprotokoll (keine lesende Route, Verzeichnis-Angabe seit 2026.11.20).
- `web/spenden/src/pages/setup.tsx`: 400 von `PUT /api/settings` in Schritt 1 am Feld aus `field` (Zuordnung `SERVER_FIELDS`, Rückfall `club_name`); in Schritt 2–5 Alert (`role="alert"`, destructive) mit Knopf „Zu den Vereinsdaten“ → Schritt 1.
- `web/spenden/src/locales/{de,en}.json`: neue Schlüssel `setup.club.needed`, `setup.club.goTo`; `setup.club.refused` feldbezogen formuliert („So lässt sich die Angabe nicht speichern …“), weil er jetzt an jedem Feld stehen kann.
- `web/spenden/src/setup.test.tsx`: zwei Vitests (AK 5, 6).
- `web/e2e/flows/spenden/einrichtung.spec.ts`, `docs/browserpruefung.md`: Browsercheck zeigt Schritt 2 mit abgefangenem 400 und den Weg zurück (Foto).

### Akzeptanzkriterien
| AK | Code | Test |
| --- | --- | --- |
| 1 | `runs.go` `run`: Abbruch der Schleife bei `len(out.Issued) > 0 && !runNow().Before(deadline)` | `TestRunBudget` (Budget 0, stehende Uhr: 1 ausgestellt, `remaining` 2, kein `stopped`, 200; Log `budget_hit:true`; die Bestätigung dieses Aufrufs lässt sich drucken) |
| 2 | wie 1; Folgeaufrufe lesen die offenen Spender neu | `TestRunBudget` (zweiter Aufruf mit 20 s stellt 2 aus, Nummern 2026-0001…0003 lückenlos, keine Spender doppelt, alle Bestätigungen der Datenbank standen in einer Antwort, dritter Aufruf leer; Vergleichslauf ohne Budget in frischer Umgebung stellt gleich viele aus) |
| 3 | `runs.go` `runSelect`: Budgetprüfung vor jedem weiteren Block | `TestRunBudgetAddresses` (`runBatch` 1: genau 1 Anschriftanfrage an den Fake-Kern, `remaining` 2; danach 2 Anfragen für den Rest) |
| 4 | Budget 20 s, `runLimit` unverändert | `TestRun`, `TestRunSkipsMissing`, `TestRunQueuesMails` u. a. unverändert grün |
| 5 | `setup.tsx` `save`/`clubNeeded` | Vitest „step 2 opened without club data shows the refusal with a way to the club data“ |
| 6 | `setup.tsx` `SERVER_FIELDS` | Vitest „step 1 shows a 400 at the field it names, not at the name“ (`aria-invalid`, Fokus am Finanzamt, Name ohne Fehler) |
| 7 | `locales/de.json`, `en.json` | `i18n.test.tsx` grün |
| 8 | `records.go` `noReaders` | `TestRecordsNoReaders` (sieben IDs: `noReaders`, keine Kategorien, Doku-Zelle identisch; `signer_name`/`donors` behalten `spenden.lesen`); `TestRecordsDocumented` grün (Schema `vos-records.v2`) |
| 9 | `docs/datenschutz/spenden.md` Z. 32 | `TestRolesDocumented` (neue Formulierung verlangt, alter Halbsatz verboten) |
| 10 | `module.json`, README | `./scripts/check` grün, Browsercheck spenden Exit 0 |

### Entscheidungen
- **Fortschrittsregel:** Das Budget greift erst, wenn der Aufruf mindestens eine Bestätigung ausgestellt hat (in `runSelect`: mindestens ein ausstellbarer Spender gefunden). Sonst würde ein Aufruf, der das Budget vor dem ersten Ausstellen reißt (langsamer Kern, viele Spender ohne Anschrift vorn), nichts ausstellen; da jeder Aufruf die offenen Spender neu von vorn liest, käme der nächste genau gleich weit – die Oberfläche riefe 20-mal ohne Fortschritt. Das entspricht AK 1 („höchstens einen“) und ist durch `TestRunBudgetProgress` belegt. Grenzfall: Stehen sehr viele Mitglieder ohne Anschrift vor dem ersten ausstellbaren, kann der erste Aufruf weiter lange dauern – wie vor dieser Änderung; ein Cursor über Aufrufe hinweg wäre eine API-Änderung.
- **Injizierbare Uhr** als Paketvariable `runNow` neben `runLimit`/`runBudget`/`runBatch` (Tests in `api` laufen nicht parallel). `runBatch` ist neu, damit AK 3 ohne über 100 Spender prüfbar ist; im Betrieb gleich `coredir.MaxAddressBatch`.
- **Empfängerkategorie** der sieben Datenarten: `[]` („empty when there are none“), wie bei `role_directory`; die Auskunft über `/vos/export` war auch vorher nicht als Kategorie geführt.
- **400 außerhalb von Schritt 1:** auch `unknown_role` führt dort zum Hinweis „Zu den Vereinsdaten“, denn die Rolle gehört zu den Vereinsdaten und ist nur in Schritt 1 änderbar.
- **Browsercheck:** Das 400 wird mit `page.route` nur für `PUT /api/settings` abgefangen (`vos.expectAnswer`), die Antwort vorher auf „Ja“ zurückgesetzt; so ändert der Ablauf keine Daten anderer Projekte. `core/cmd/vos-testcore` unverändert, daher keine Läufe für beitraege/finanzen.

Prüfungen:
- `./scripts/check` auf c717d690: grün („✓ all checks passed“, `# skipped 0`); auf dem Endstand f5567748 nach dem Browsercheck erneut grün („✓ all checks passed“, `# skipped 0`, Vitest u. a. spenden 534 Tests). Keine wackligen Tests aufgetreten, keine Wiederholung nötig.
- `./scripts/browsercheck --module spenden` auf f5567748: Exit 0, 48/48 grün, 52 Tests bestanden; Ordner `.cache/browsercheck/20261204T123230Z`. Neues Foto je Projekt: `screenshots/spenden/einrichtung/<projekt>/einrichtung/11-einrichtung-mitgliedsbeitrag-ohne-vereinsdaten.png` (360 px: `mobile-hell`, `mobile-dunkel`).

Review-Punkte: – (Runde 1)

Offen für später:
- (c) Jahreslauf-Vorschau: Ist der Kern nicht erreichbar, erscheinen alle Mitglieder als „Anschrift fehlt“ ohne Hinweis auf die Ursache (`runs.go` `runDonors`). Laut Spec in `factory/ideen.md` aufzunehmen – nicht hier geändert, weil dieser Job `factory/` nicht anfasst.

Hinweise für Reviewer:
- `remaining` zählt nach Budgetende ab dem ersten nicht bearbeiteten Spender, auch übersprungene dahinter (`donors[i]` entspricht `list[i]`).
- Der Text `setup.club.refused` ist neu formuliert (de+en), weil er jetzt an jedem Feld stehen kann.
- `simple_proofs.issued_by_sub` zeigt ebenfalls keine Route; der Datensatz `simple_proofs` bleibt aber unverändert (nicht in den sieben der Spec, dort überwiegen Daten mit Lesern).

## Runde 2
Status: FERTIG
Commits: 6be9bff7 Merge branch 'main' into factory/sammeljob-spenden-release-0105 (ohne Konflikte) · 5df304f6 spenden: name the refused field of PUT /api/settings · 1bf5b82e spenden: start an address block only if it ends within the budget
Geändert:
- `modules/spenden/internal/store/settings.go`: `Validate` liefert je Feld `&RowError{Field, Err: ErrInvalid}` (Helfer `fieldInvalid`), damit `fail` `field` schreibt; `errors.Is(err, ErrInvalid)` bleibt wahr.
- `modules/spenden/internal/api/api_test.go`: Tabelle der ungültigen `PUT /api/settings` am echten Server um Spalte `want` erweitert (genanntes Feld bzw. kein `field` bei nicht lesbarem Körper), dazu Bidi in `tax_office` und Nullbreite in `club_address.city`.
- `web/spenden/src/pages/setup.tsx`, `locales/de.json`/`en.json`: unbekanntes oder fehlendes `field` beschuldigt kein Feld mehr, sondern zeigt den allgemeinen Hinweis `setup.club.refusedAll` (`role="alert"`); Kommentar zu `SERVER_FIELDS` angepasst.
- `web/spenden/src/setup.test.tsx`: alter Test „400 ohne field am Namen“ ersetzt durch `it.each` ohne Feld und mit unbekanntem Feld (allgemeiner Hinweis, kein `aria-invalid`).
- `modules/spenden/internal/api/runs.go`: `runSelect` beginnt einen Anschriftblock nur vor `deadline − runBlockTime` (`coredir.CoreTimeout + coredir.RegisterTimeout` = 13 s); Fortschrittsregel (`issuable > 0`) unverändert.
- `modules/spenden/internal/api/runbudget_test.go`: `TestRunBudgetSlowCore` – injizierte Uhr, die je Adressanfrage des Fake-Kerns 6 s vorrückt; Budget 20 s, Block je Spender: genau 2 Blöcke (0 s, 6 s), Ende ≤ Budget, 2 ausgestellt, `remaining` 1, Folgeaufruf stellt den Rest aus.
- `modules/spenden/README.md`: `PUT /api/settings` nennt `field` mit allen Werten; Jahreslauf nennt die 13 s Restlaufzeit für einen Block.
Prüfungen: ./scripts/check – grün auf dem Endstand 1bf5b82e (Inhalt identisch, „✓ all checks passed“, `# skipped 0`, Vitest spenden 22 Dateien/475 Tests); ./scripts/browsercheck --module spenden – Exit 0, 48/48 grün, 52 Tests bestanden, Ordner `.cache/browsercheck/20261204T155208Z`.
Review-Punkte:
- Code 1 [hoch] AK 6: behoben (s. o.). Andere Aufrufer von `Validate`: `PutSettings` (Store) und `putSettings` (Handler) – beide reichen den Fehler an `fail`/den Aufrufer weiter; `errors.Is(…, ErrInvalid)` unverändert, nur die Antwort trägt jetzt `field`. Die Einstellungsseite (`settings.tsx`) wertet `field` nicht aus und zeigt weiter den allgemeinen Fehler.
- Security 1 [niedrig] Block nach letzter Budgetprüfung: behoben mit `runBlockTime`, Test `TestRunBudgetSlowCore`.
- Code 2 / Security 2 (Budget-Anteil, unterschiedliche Fortschrittsregel): laut Auftrag nicht geändert („Sonst nichts ändern“); Code 2 ist durch den 13-s-Vorlauf weitgehend entschärft, da die Auswahl jetzt spätestens bei 7 s endet und Zeit zum Ausstellen bleibt.
- Code 3: kein Handlungsbedarf laut Review.
Hinweise für Reviewer:
- `RowError.Error()` lautet für Einstellungen „invalid: row 0: <feld>“; es erscheint nirgends in Antworten oder Logs (400 wird nicht geloggt).
- Ein `field` für nicht lesbare Körper (falscher Typ, unbekanntes Feld) gibt es bewusst nicht – dort greift der allgemeine Hinweis.
