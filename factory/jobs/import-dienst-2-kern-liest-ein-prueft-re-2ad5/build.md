## Runde 1
Status: FERTIG
Commits:
- 5505b863f Import tables into module lists, with consent for members
- 05fa15146 Test a module that lists only part of its row errors
- 46b63ac00 Test the import consent after an install by another publisher

Geändert:
- `core/internal/clubimport/lists.go`: Listen, Rechte, Zuordnung, Mitgliedersuche, Zeilenprüfung, `digest`
- `core/internal/clubimport/modulecall.go`: `callModule`, der einzige Weg zum Modul; Sperre, Protokoll
- `core/internal/clubimport/lists_http.go`, `lists_wizard.go`: API und „Später“-Stand je Liste
- `core/internal/clubimport/{clubimport,http,wizard}.go`: gemeinsame Teile (Upload, Stand, Bereinigung) für beide Importe nutzbar gemacht
- `core/internal/importgate/`: Zustimmung und Sperre in der Datenbank, von `modules`, `clubimport` und `erasure` genutzt
- `core/internal/modules/importconsents.go` und `handler`, `updates`, `origin`, `capabilities`: Zustimmen, Zurücknehmen, Verhalten bei Update, Zurücksetzen und Anbieterwechsel
- `core/internal/erasure/erasure.go`: kein `/vos/erase`, solange in das Modul gespeichert wird
- `core/internal/{roles/scoped,members/import,manifest/imports}.go`: Lesen in der laufenden Transaktion (`ScopeTx`, `ActiveIn`), `ColumnKey` exportiert
- `core/internal/store/migrations/0059_module_imports.sql`: drei Tabellen, ohne Einträge
- `core/internal/{records,dataexport}`, `core/cmd/vos-core/*_wiring.go`: Verarbeitungsverzeichnis, Auskunft, Verdrahtung
- Doku nach Spec 9, dazu `docs/module-anbieten.md` und `docs/datenschutz/rueckweg-mitglieder.md`, weil dort noch „folgt“ stand

Prüfungen:
- `./scripts/check` – grün auf 46b63ac00, mit Oberflächentests (vorher `pnpm install --frozen-lockfile` im Worktree)
- `./scripts/browsercheck --core` – grün (Exit 0, 903 s, `.cache/browsercheck/20261229T112853Z`). Er begann vor dem Commit; danach kam im Kern nur noch `errors_truncated` für volle Fehlerlisten des Moduls dazu.
- Kein „disk I/O error“ im Lauf von `check`.
- Nicht gelaufen: `go test -race` (das Go-Image hat kein cgo).

Review-Punkte: keine (Runde 1)

### Akzeptanzkriterien und Tests
1. `TestListWithoutConsentSendsNothing`, `TestCallModuleChecksAgain`, `TestImportIntoModule`, `TestMigration0059ModuleImports` (vorher installiertes Modul)
2. `TestOneWayToModule` liest den Quelltext des Kerns
3. `TestImportConsentEndpoints`, `TestImportConsentAfterUpdate`, `TestImportConsentAfterRollback`, `TestReconcileImportConsents`, `TestImportConsentAfterInstallFromAnotherPublisher`, `TestShownSHA256`
4. `TestListRights`, `TestCallModuleChecksAgain`
5. `TestListMembers`, `TestListMembersInScope`
6. `TestListRequest`
7. `TestListSaveResults`, `TestListSaveUnclearThenAgain`, `TestImportSlowModule`, `TestImportUnclear` (Zeiten verkürzt)
8. `TestListSaveChanged`, `TestImportAndErasure`, `TestImportSaveHoldsErasure`
9. `TestListWizard`, Auskunft im bestehenden Test in `dataexport_wiring_test.go`
10. `TestListLogsHoldNoData`, `noSecrets` in `TestListSaveResults`
11. siehe oben

### Abweichungen und Auslegungen, bitte ansehen
1. **`DELETE` der Zustimmung verlangt weder `publisher` noch `shown_sha256`.** Die Spec nennt beides für `PUT` und `DELETE`. Sonst ließe sich eine Zustimmung nach geänderter Liste oder ohne Supervisor nicht zurücknehmen. Ein mitgeschickter Body wird ignoriert.
2. **„Später“-Stand braucht nur das Recht der Liste,** nicht `core.members.read` und nicht die Zustimmung. Spec 2 sagt „bei jedem Aufruf“. Der Stand enthält weder Datei noch Zeilen und erreicht das Modul nicht; so kann jemand „Später“ wählen, während er auf die Zustimmung wartet.
3. **`import.module` gibt es auch bei unklarem Ausgang,** mit `outcome=unclear` und ohne Anzahlen. Ein Start ganz ohne Ende heißt weiter „unklar“ (Kern beendet oder Eintrag gescheitert).
4. **Offenes Update oder Zurücksetzen:** Die Zustimmung zählt so lange nur, wenn sie auch zur neuen Version passt, beim Zurücksetzen gar nicht. Strenger als die Spec, weil der neue Code schon laufen kann.
5. **Module nur über die Kommandozeile** (`vos-core oidc-client set`) können keine Zustimmung bekommen: Der Supervisor kennt ihren Anbieter nicht.
6. **Entfernen des Moduls** löscht die Zustimmung über den Fremdschlüssel, ohne eigenen Eintrag `module.import_members_revoked`.
7. Eine Wiederherstellung von `core.db` bringt damalige Zustimmungen zurück, wie bei Fähigkeiten. Passen Liste oder Anbieter nicht mehr, gelten sie nicht.

Hinweise für Reviewer:
- `callModule` und `openList`: Reihenfolge der Prüfungen, und dass in Transaktionen nur Funktionen mit `tx` lesen (Pool mit 4 Verbindungen).
- `importgate.Read`: jeder Zweifel muss „nein“ heißen.
- `readList` verlängert Lese- und Schreibfrist; ohne die Lesefrist bräche der Server die Vorschau nach 30 Sekunden ab.
- Die Tests zum Update rufen `applyUpdate` direkt auf, nicht über einen ganzen Auftrag des Supervisors.

## Runde 2
Status: FERTIG
Commits: 0933d4c92 Count an import consent only for the confirmed publisher

Geändert:
- `core/internal/importgate/importgate.go`: `Read` verlangt den bestätigten Anbieter; Spielraum der Sperre, Bereinigung, Grund `removed`
- `core/internal/clubimport/{lists,modulecall,lists_http,http}.go`: Supervisor vor jeder Vorschau, jedem Speichern und `GET /lists` fragen; höchstens 4 Läufe gleichzeitig
- `core/internal/modules/{importconsents,origin}.go`: gleicher Zustand in `GET /modules`; ein Abgleich mit einer Antwort
- `core/internal/members/{scope,import}.go`, `core/internal/departments/memberships.go`: Bereich mit einer Abfrage, auch in der Transaktion
- `core/internal/oidc/clients.go`: Entfernen eines Moduls protokolliert das Ende der Zustimmungen
- `core/cmd/vos-core/{clubimport,departments}_wiring.go`: Verdrahtung
- Tests dazu; `docs/import.md`, `docs/supervisor-schnittstelle.md`, `docs/datenschutz/{import,loeschung,pruefprotokoll}.md`

Prüfungen:
- `./scripts/check` – grün, auf dem Stand, der danach unverändert committet wurde
- `./scripts/browsercheck --core` – grün auf 0933d4c92 (Exit 0, 888 s, `.cache/browsercheck/20261229T124728Z`)
- Kein „disk I/O error“ in den Ausgaben beider Läufe.
- Nicht gelaufen: `go test -race` (wie Runde 1)

Review-Punkte:
- Security 1 (mittel): behoben. Der Kern fragt den Supervisor direkt vor der Prüftransaktion. Unbekannt oder anderer Anbieter heißt nein, `GET /lists` und `GET /modules` zeigen dann `missing`. Tests: `TestImportNeedsConfirmedPublisher` (anderer Anbieter vor dem Abgleich, Supervisor beim Start nicht erreichbar, kein Supervisor), neue Fälle in `TestListWithoutConsentSendsNothing` und `TestCallModuleChecksAgain`.
- Security 2: behoben, je ein Absatz in beiden Dokumenten.
- Security 3: behoben, Grenze `2 * LockFor` in `Locked`. `PurgeLocks` braucht keine Obergrenze mehr (siehe Code 1).
- Security 4: behoben, 4 Plätze für Vorschau und Speichern zusammen, vor dem Lesen der Datei, sonst `409 busy` (`TestListRunsAtATime`).
- Code 1 (mittel): behoben, `PurgeLocks` löscht nur Abgelaufenes; Test in `TestLock`.
- Code 2 (mittel): behoben, `ActiveIn` stellt für den Bereich eine Abfrage (`TestListScoped`).
- Code 3: behoben, `module.import_members_revoked` mit `reason=removed` in derselben Transaktion (`TestSetListRemoveClient`). Abweichung 6 aus Runde 1 entfällt.
- Code 4: behoben, eine Antwort für beide Vergleiche; Zustimmungen werden vor der Frage gelesen.

Hinweise für Reviewer:
- Restfenster: Der Supervisor hält seine Antwort bis zu 10 Sekunden vor. So lange kann nach einem Austausch von Hand noch der alte Anbieter gelten. Steht in `docs/import.md`.
- Der Import wartet bis zu 15 Sekunden auf den Supervisor (`ModulesSlow`), `GET /modules` wie bisher 3. Auf einem sehr langsamen Server kann die Modulseite deshalb kurz `missing` zeigen, während `GET /lists` `given` zeigt.
- Bei ausgefallenem Supervisor lautet die Antwort ebenfalls `consent_missing`; einen eigenen Code gibt es nicht. Job 3 sollte das im Text berücksichtigen, weil erneutes Zustimmen dann `503` ergibt.
- Die Fristen der Anfrage beginnen nach der Antwort des Supervisors neu, damit ein langsamer Server nicht die Zeit zum Hochladen aufbraucht.
- Abweichung 7 aus Runde 1 stimmt jetzt für den Anbieter; zurückgenommene Zustimmungen kommen mit einer Wiederherstellung zurück (dokumentiert).

## Runde 3
Status: FERTIG
Commits:
- 0242aa9fe Bind import consents to the origin, end locks on time
- 7c4d87708 Keep random values out of what the import tests search for

Geändert:
- `core/internal/importgate/importgate.go`: Zustimmung mit Herkunft; `Consent.LostTo` ist die eine Regel, ob sie noch zählt
- `core/internal/importgate/locks.go` (neu): Sperren im Speicher mit monotoner Uhr, Datenbankzeile nur für den Neustart
- `core/internal/modules/{importconsents,origin,handler}.go`: `PUT` verlangt `origin`, gleicher Zustand in `GET /modules`, Abgleich mit Grund `origin_changed`, Warnung
- `core/internal/clubimport/{lists,lists_http,modulecall,wizard}.go`, `core/internal/erasure/erasure.go`, `core/cmd/vos-core/*`: gemeinsame Sperren und Herkunft verdrahtet
- `core/internal/store/migrations/0059_module_imports.sql`: Spalte `origin`
- Verarbeitungsverzeichnis, `docs/import.md`, `docs/supervisor-schnittstelle.md`, `docs/datenschutz/{import,loeschung,pruefprotokoll}.md`, Tests

Prüfungen (nacheinander, beide auf 7c4d87708):
- `./scripts/check` – grün
- `./scripts/browsercheck --core` – grün (Exit 0)
- Kein „disk I/O error“ in den Ausgaben.
- Ein früherer `check` auf 0242aa9fe war rot: `TestListSaveResults` suchte die Chipnummer „111“ im Log und traf die Millisekunden eines Zeitstempels. Beim Nachprüfen fiel `TestListRequest` ähnlich auf („a-1“ in einer zufälligen Kennung). Beides sind Fehler der Tests aus Runde 1, kein Datenleck; behoben, danach 150 Wiederholungen von `TestList*` ohne Fehler.
- Nicht gelaufen: `go test -race` (wie Runde 1)

Review-Punkte:
- Security 1 (mittel): behoben. Nachgestellter Fall in `TestImportNeedsConfirmedPublisher` („installed by hand“, vor dem Abgleich) und `TestImportConsentAfterInstallByHand` (vor und nach dem Abgleich), Regeln in `TestConsentOrigin`.
- Security 2: behoben. `TestErasureAtTheEndOfTheLock` (unklarer Ausgang; Uhr 1 Sekunde und 1 Stunde zurück, 1 Stunde vor; Minutenlauf im Test auf 1 Stunde gestellt), `TestLocks`, `TestLocksAfterRestart`.
- Security 3: behoben.
- Code 2: behoben, `TestReconcileWarnsOnce`.
- Code 1: entfällt mit Security 2, die 80 Sekunden gibt es nicht mehr.

Abweichungen, bitte ansehen:
1. Strenger als `module_capability_grants`: Dort geht nur eine Erlaubnis für `project` verloren. Hier zählt eine Zustimmung nur für dieselbe Herkunft oder wenn das Modul jetzt geprüft aus einem Katalog kommt. Auch `unknown` → `manual` braucht also ein neues Ja, ebenso ein ungeprüftes Modul eines anderen Anbieters.
2. Nennt der Supervisor keine Herkunft und ist das Image nicht als veröffentlicht bekannt, zählt eine Zustimmung für `project` nicht; der Abgleich löscht sie aber nicht.

Grenzen der 40 Sekunden (in der Doku):
- Neustart und Uhr zurück im selben Speichern: 40 Sekunden ab dem Start des Kerns.
- Neustart und Uhr um mehr als den Rest vor: Die Sperre gilt als abgelaufen.
- Eine Löschung, die vor einem Zurückstellen der Uhr eingereiht wurde, wartet unabhängig von der Sperre auf ihren Zeitpunkt. Das war schon vor diesem Job so.

Hinweise für Reviewer:
- `Locks`: Die Sperre gilt im Speicher schon vor dem Commit; scheitert er, gibt `callModule` sie frei.
- Jeder Kern braucht genau ein `Locks` (`core.importLocks`), gemeinsam für Import und Löschung.

### Nachtrag zu Runde 3 (nur Doku)
Status: FERTIG
Commits: d02047d38 Document limits of import consent origin and erasure wait
Geändert: `docs/import.md` (Ja gilt auch für ein anderes von Hand installiertes Modul), `docs/datenschutz/loeschung.md` (Löschung kann später als nach 40 Sekunden laufen)
Prüfungen: ./scripts/check – grün, kein „disk I/O error“; Browsercheck nicht gelaufen (nur Doku)
Review-Punkte: review-security-3, Befunde 1 und 2: behoben. Der Hinweis im Zustimmungstext bei `manual` und `unknown` gehört zu Job 3 und ist hier nicht umgesetzt.
Hinweise für Reviewer: am Code geprüft: `Consent.LostTo` (importgate), `RunOnce` (erasure), `pseudonyms` (clubimport)
