## Runde 1
Status: FERTIG (nur Teil 1 der Spec; Teil 2 und 3 sind nicht angefasst)
Commits: 60f018d8a tests: copy a migrated database instead of migrating for each test
Geändert:
- `core/internal/store/storetest/`: `New` öffnet eine Kopie der Vorlage, neu ist `Migrated(t, path)` für einen vorgegebenen Pfad; dazu Tests
- `modules/{beitraege,chat,finanzen,imkerei,spenden}/internal/store/storetest/`: je eine eigene Testhilfe `Migrated(t, path)` mit Tests; importiert weder `store` noch Kern noch neues aus `sdk/`, daher kein Importkreis
- `modules/*/internal/store/template_test.go`: Vergleich Vorlage/Migration, Trennung der Kopien, `epoch` (beitraege, spenden), `settings.created_at` (finanzen)
- 35 weitere `*_test.go`: direkte `Open`-Aufrufe auf `Open(…, storetest.Migrated(t, path), …)` umgestellt
Prüfungen: `./scripts/check` – grün. Der Web-Teil wurde darin übersprungen (im Worktree kein `web/node_modules`); der Job ändert nichts unter `web/`.
Review-Punkte: entfällt (Runde 1)

### Laufzeit (Kriterium 5)
Gleicher Aufbau: Go-Image aus `scripts/go-run`, `--cpus=4`, `GOMAXPROCS=4`, `go test -count=1 -json ./...`, Pakete vorher übersetzt. Vorher = `git archive` von 69386db7f, nachher = Commit oben. Rechner mit 24 Kernen; Läufe direkt nacheinander, abwechselnd. „Last“ = 1-Minuten-Wert am Anfang/Ende; andere Agenten liefen mit.

| Lauf | gesamt | finanzen/store | core/auth | vos-core | Last |
|---|---|---|---|---|---|
| vorher 1 | 2:53 | 55,5 s | 25,6 s | 36,1 s | 7,3 / 3,9 |
| nachher 1 | 1:35 | 15,4 s | 4,8 s | 15,9 s | 3,6 / 2,5 |
| vorher 2 | 2:54 | 55,6 s | 25,6 s | 36,5 s | 2,4 / 3,0 |
| nachher 2 | 1:43 | 25,5 s | 4,5 s | 16,1 s | 2,9 / 15,7 |

Ziel (höchstens 2:00) erreicht. Der Ausgangswert ist hier 2:53 statt der 3:49 aus der Spec; warum, ist nicht untersucht. Gegenüber dem Ausgangswert von heute sind es rund 41–45 % weniger, nicht die gut 50 %, die 3:49 → 1:47 nahelegt. Die Wirkung auf GitHub ist nicht gemessen.

### Vergleich der Testnamen (Kriterium 2)
Beide Paare mit demselben Ergebnis: vorher 16.417 (16.336 bestanden, 81 übersprungen), nachher 16.444 (16.363 bestanden, 81 übersprungen), 0 rot. Kein Name fehlt, kein Ergebnis hat gewechselt, 27 neue Namen.
Einige Untertests tragen zufällige UUIDs oder Temp-Pfade im Namen (`TestRights/PATCH_/api/accounts/<uuid>`, `TestCatalogCommandUsage/…`, `TestOpenRejectsPath/…`); roh verglichen „fehlen“ davon 16 im ersten Paar. UUIDs und Temp-Nummern sind für den Vergleich durch Platzhalter ersetzt, die Anzahl je Name wird mitverglichen.
Neu: `TestReadClosed` und `TestMigrated` in allen sechs `storetest`; `TestTemplate` und `TestTemplateCopies` im Kern und in fünf Modulen; `TestTemplateEpoch` (beitraege, spenden); `TestTemplateCreatedAt` (finanzen).

### Gegenprobe
Vorlage absichtlich verfälscht: zusätzliche `settings`-Zeile in finanzen → `TestTemplate` und `TestTemplateCreatedAt` rot; geänderter Vereinsname im Kern → `TestTemplate` rot. Beides zurückgenommen.

### Bewusst nicht umgestellt
| Stelle | Grund |
|---|---|
| `core/internal/store/*_test.go` (alle) | Die Tests liegen im Paket `store`, `storetest` importiert `store`: Importkreis. Nur `openTest` und zwei Aufrufe in `admin_test.go` kämen infrage, der Rest prüft Migration, Rechte, erneutes Öffnen. Eine zweite Hilfe lohnt dafür nicht |
| `core/cmd/vos-core/backup_test.go`, `core/internal/backuprestore/backuprestore_test.go` | Backup und Wiederherstellung |
| `core/cmd/vos-core/handler_test.go` | öffnet die Datenbank, die der gestartete Kern angelegt hat |
| `TestSchema`, `TestSchemaTooNew` (beitraege, finanzen, spenden), `TestMigrations` (chat, imkerei) | Migration, erneutes Öffnen, `ErrSchemaTooNew`, Dateirechte; in finanzen, spenden, imkerei über das neue `openPlain` |
| imkerei `store`: `batches`, `containers`, `deletions`, `harvests`, `honey` | alte Datenbank wird migriert |
| beitraege `store`: `charges` (Migration ab 0001), `ledger` (Abbruch beim Start) ; spenden `store/ledger` (dito) | alte Datenbank |
| beitraege `store`: `mandates`, `collections` (zweites `Open` ohne Schlüssel); finanzen `inbox/fetch_test.go`, `newEnvRestored` | erneutes Öffnen |
| chat `store`: `roles`, `search`, `store_test.go` (Aufrufe nach `open` mit altem Stand) | alte Datenbank |
| chat `store/search_test.go`, `indexedPath` | vergleicht Dateigrößen mit und ohne Index; soll eine wirklich migrierte Datei messen |

Hinweise für Reviewer:
- Die Module führen die SQL-Dateien in der Testhilfe selbst aus (rund 20 Zeilen), statt `store.Open` zu nehmen und dessen Zusätze wieder zu löschen. Grund: `Open` schreibt auch einen Trigger, und die Tests im Paket `store` könnten eine Hilfe, die `store` importiert, nicht nutzen. Preis: Ändert sich `migrate`, muss die Hilfe mitziehen; `TestTemplate` wird dann rot.
- `Migrated` lässt eine vorhandene Datei unverändert. Darauf beruht, dass Helfer wie `open(t, path)` auch für Neustarts und alte Datenbanken stimmen.
- `TestTemplate` vergleicht `sqlite_schema` samt `rootpage`, `user_version` und jede Zeile jeder Tabelle. Ausgenommen sind im Kern `applied_at`, `created_at`, `updated_at`, in chat `applied_at`, sonst nichts.
- Im Kern stammen Zeitstempel, die Migrationen setzen (z. B. `club.updated_at`), jetzt vom Bau der Vorlage, also etwas vor dem einzelnen Test.
- Die Vorlage liegt je Testprogramm im Speicher, das temporäre Verzeichnis wird sofort gelöscht.
