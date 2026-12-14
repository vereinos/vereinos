# Code-Review Runde 1
Prüfungen: ./scripts/check – grün. `go test -race -count=1 ./modules/imkerei/...` in `golang:1` (CGO_ENABLED=1) – grün.

## Befunde
1. [niedrig] `modules/imkerei/internal/api/server.go:apiWith` (`empty := noBody && r.ContentLength == 0 && …`) – `ContentLength` ist bei Chunked-Transfer oder unbekannter Länge `-1`, nicht `0`; ein Client, der `start`/`skip` ohne `Content-Length`-Header chunked sendet, bekäme fälschlich `415` statt als „kein Body“ erkannt zu werden. Sehr unwahrscheinlicher Fall (kein Browser/Fetch-Client sendet das so bei leerem Body), aber der Kommentar „ein Client … brauchen sie ohne Body keinen Content-Type“ deckt diesen Fall nicht ab. Keine Testabdeckung dafür nötig, nur zur Kenntnis.
2. [niedrig] `modules/imkerei/internal/store/round.go` – `h.Warn` (offene Durchsicht vor `now`) und `OpenInspectionID` (offene Durchsicht vor `tomorrow`) nutzen unterschiedliche Grenzen; das ist im `build.md` als bewusste Abweichung von Stockkarte dokumentiert und spiegelt den Spec-Wortlaut „eine offene … vor jetzt“ korrekt. Nur als Hinweis für die nächste Runde, falls das in Etappe 2 (Oberfläche) zu Verwirrung führt (`warn` ohne `openInspectionId` oder umgekehrt), ggf. in `README.md` erwähnen – aktuell nicht erwähnt, aber keine Pflicht laut Spec.

Keine Befunde mit Schweregrad „hoch“ oder „mittel“.

## Prüfung gegen die Akzeptanzkriterien (Stichproben, keine Wiederholung aller Punkte)
- AC1: `TestMigration0006` migriert eine 0005-DB mit Stand, Volk, Mitgliedschaft, Box, Durchsicht, Beobachtung, `missing_authors`, drei Aktionstypen und prüft Zeilenerhalt; `TestMigrations` erreicht `user_version` 6. ✓.
- AC2: Golden-Tests `batch-create`, `batch-get`, `batch-list`, `batch-current`, `batch-inspect`, `round`, `quick-check-create`, `quick-check-list` sowie angepasste `vos-export*` vorhanden. ✓.
- AC3: `TestBatchFlow` bildet exakt den Ablauf A/B/C aus der Spec nach, inklusive der genauen Zahlen `elapsedMinutes=30`, `averageMinutesPerHive=30`, `estimatedRemainingMinutes=60`. ✓.
- AC4: `TestBatchStates` deckt alle Zustandsübergänge außerhalb der erlaubten Status ab (`400` mit den Stockkarte-Texten) und zeigt, dass eine fehlgeschlagene `inspect` (`strength: 2000`) den Eintrag `PENDING` und die Zargen unverändert lässt; `TestInspectBatchRollsBack` prüft das zusätzlich auf Store-Ebene mit einem Fehler nach bereits eingefügter `FRAME`-Aktion (echter Rollback-Test, nicht nur früher Validierungsfehler). ✓.
- AC5: `TestBatchValidation`/`TestQuickCheckValidation` prüfen fremdes Volk, doppelte IDs, 201 Einträge/Zeichen, unbekanntes Volk in `reorder`, unbekannten Tag, 2001-Zeichen-Notiz, fehlenden Tag/Notiz, unbekannte Felder; die Tests prüfen explizit, dass der Fehlertext den Wert nicht nennt (`secretName`/`secret`-Marker). ✓.
- AC6: `TestRound` und `store.TestRoundObservations` prüfen `INACTIVE` ausgeschlossen, `last` von gestern, `doneInspectionId`, `warn`/`openInspectionId`, `lastFeeding`, sowie die Priorität `swarm_cells` vor `queen_cells`. ✓.
- AC7: `TestListQueries` mit zählendem `querier` zeigt gleiche Abfragezahl für 1 und 5 Völker/Sammel-Durchsichten, sowohl für `round` als auch für `GET /api/batch-inspections` (mit und ohne Stand-Filter). ✓.
- AC8: `TestRoleMatrix` deckt alle neuen Endpunkte ab (inkl. Fremder → `404`, Viewer liest/`403` beim Schreiben); `TestBatchIDOR` deckt IDOR für Sammel-Durchsicht und Schnellkontrolle in jeder Variante (Pfad, Query, `X-Apiary-Id`, Listen) ab. ✓.
- AC9: `TestMoveHiveLeavesBatches` prüft Umzug, Sichtbarkeit der Schnellkontrolle für einen auf den alten Stand beschränkten Viewer und das Abbrechen des `PENDING`-Eintrags inkl. Folgeabschluss der Sammel-Durchsicht; auch der Negativfall (Änderung ohne Umzug bricht nichts ab) ist abgedeckt. ✓.
- AC10: `TestBatchCascade` prüft alle vier Kaskaden mit Zeilenzählung. ✓.
- AC11: `TestQuickCheckAuthor` prüft Anzeigenamen zur Laufzeit, Erase des Verfassers, 30-Tage-Abgleich über `missing_authors`, und dass die Schnellkontrolle selbst erhalten bleibt. ✓.
- AC12: `TestNoNamesInDatabase` und `TestLogsHoldNoPersonalData` wurden um Sammel-Durchsicht/Schnellkontrolle/Round erweitert, mit Markern in Name und Notiz; das Log wird auf Abwesenheit von Freitext, Tag und `sub` geprüft. ✓.

## Weitere Beobachtungen
- Transaktionalität (`InspectBatchHive` → `createInspectionTx` → Rähmchen-Update → Eintrag `COMPLETED` → `completeIfDone`) läuft vollständig in einer `*sql.Tx`; `CreateInspection` wurde korrekt in `createInspectionTx` aufgeteilt, ohne Verhalten für den bestehenden Pfad zu ändern.
- Kaskaden/Indizes der Migration 0006 entsprechen der Spec (`STRICT`, `CHECK`, `UNIQUE`, zusätzlicher Index `batch_inspection_hives(hive_id)` sinnvoll für Kaskade/Umzug begründet).
- Abfragen bleiben konstant in der Anzahl unabhängig von der Listengröße (`loadBatchHives` mit `json_each`, `round` mit korrelierten Unterabfragen statt Schleifen) – kein N+1 gefunden.
- Keine neue Abhängigkeit, `module.json` und Migrationen 0001–0005 unverändert, keine Kern-Importe.
- Rollenprüfung (`accessCTE`, `requireRole`/`writableHive`) konsistent mit den bestehenden Mustern des Moduls; Fehlerunterscheidung über `*BatchError{Missing: bool}` ist eine einfache, naheliegende Lösung ohne unnötige Abstraktion.
- Code bleibt bei Stockkarte-Konventionen (Statuscodes, Texte) wie in der Spec gefordert, Abweichungen sind im Build-Bericht begründet und durch Tests belegt.

Urteil: OK
