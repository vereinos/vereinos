## Runde 1
Status: FERTIG
Commits: fb263c1 imkerei: actions at inspections and on their own, box log
Geändert:
- `modules/imkerei/internal/store/migrations/0005_actions.sql` – neu: `actions` (CHECK mit allen 10 `ActionType`-Werten, FKs mit Kaskade, 4 Indizes) und die Detailtabellen `feeding_actions`, `frame_actions`, `box_configuration_actions`, `maintenance_actions` (PK = FK `action_id`, Kaskade, CHECKs).
- `internal/store/actions.go` – neu: Typen, Laden in einer Abfrage (LEFT JOIN auf alle Detailtabellen), `Actions`/`CreateAction`/`UpdateAction`/`DeleteAction`, `applyFrameDelta` (von der obersten Brutzarge abwärts, Überschuss auf die oberste bis 1000), `inspectionFrames`, `authoredActions`.
- `internal/store/inspections.go` – `Inspection.Actions`; Anlegen/PATCH/DELETE mit Aktionen und Rähmchen-Differenz in derselben Transaktion; Aktionen ziehen bei `hiveId`/`date` mit; `DeleteInspection(…, revertFrames)`.
- `internal/store/boxes.go` – `ReplaceBoxes` legt bei geänderter Zargen- oder Rähmchenzahl eine `BOX_CONFIGURATION`-Aktion ohne Verfasser an (`boxChange`, Notiz wie `signedCount`).
- `internal/store/members.go` – `otherAuthors`/`unlinkMissingAuthors` über Durchsichten und Aktionen, `Erase` und `Export` (Hive-`Actions`, `AuthoredActions`).
- `internal/api/feeding.go` – neu: 10 eingebaute Futtersorten, `builtinFeedTypeID`, `deriveFeeding`, Prüfung, Ausgabe mit `convertVolumeForUser` (metrisch).
- `internal/api/actions.go` – neu: Eingaben (`actionInput`, standalone, update), Details-Prüfung je Art, Ausgabe, Handler für `/api/actions`.
- `internal/api/inspections.go`, `server.go`, `vos.go` – Aktionen an Durchsichten, `revertFrames`, Routen, Store-Interface, Export und `/vos/records` (5 neue Einträge, `missing_authors`-Texte erweitert).
- Tests: `store/actions_test.go` (TestMigration0005, TestApplyFrameDelta, TestBoxChange, TestActionStore), `api/feeding_test.go` (Ableitung tabellengetrieben), `api/actions_test.go` (Goldens, Filter, Fütterung, Rähmchen, Zargen-Protokoll, Validierung, IDOR, Kaskade, Verfasser, Export/Erase); erweitert: TestRoleMatrix, TestNoNamesInDatabase, Log-Test, Golden-Abläufe, TestMigrations (5), failingStore.
- Goldens neu: `action-create-{feeding,frame,box-configuration,maintenance,note,other}`, `action-list`, `action-update`, `boxes-put-action`; aktualisiert: `inspection-get/-create/-list` (mit `actions`, IDs verschoben durch die Protokoll-Aktion), `hive-get-boxes` (Rähmchen +1 durch FRAME-Aktion), `vos-export` (mit `actions`), `vos-export-helper` (mit `authoredActions`), `vos-export-inspections`.
- `modules/imkerei/README.md` – Stand 1c-ii-a, API-Tabelle, Abschnitt „Aktionen“, Zargen-Protokoll, Durchsichten (PATCH/DELETE), Rollen, Pflicht-Endpunkte, Datenarten. `module.json` unverändert.
Prüfungen: ./scripts/check – grün. Zusätzlich `go test -race -count=1 ./modules/imkerei/...` in `golang:1` mit `CGO_ENABLED=1` (`docker run --rm`) – grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- **amountG/sugarG:** Der Server verwirft Client-Werte immer, auch wenn er selbst nichts rechnen kann (Volumen ohne Dichte, freie Sorte); dann fehlen beide. Stockkarte behält in diesem Fall die Client-Werte. Gewählt wegen „Der Server rechnet amountG und sugarG immer selbst“ in der Spec. `amountG`/`sugarG` werden trotzdem nach Schema geprüft (>0 bzw. ≥0).
- **Notiz des Zargen-Protokolls:** Teile werden mit genau einem Leerzeichen verbunden. Stockkarte erzeugt bei nur Rähmchen-Änderungen einen doppelten Leerraum („…updated:  -4 frames“); hier „Box configuration updated: -4 frames“. Mit Zargen und Rähmchen identisch.
- **PUT /api/actions:** Eine neue Art braucht ihre `details`; `details` ohne `type` müssen die bisherige Art haben (Stockkarte würde Art und Details auseinanderlaufen lassen). `notes:null`/`""` leert die Notiz (wie bei Durchsichten im Modul); eine NOTE ohne Inhalt ergibt `400`.
- **Ganze Zahlen** (`quantity`, Zahlen von `BOX_CONFIGURATION`, `boxes[].frameCount`) werden als float64 gelesen und selbst geprüft, weil `encoding/json` bei Brüchen in int-Feldern den Wert in die Fehlermeldung schreibt. `BOX_CONFIGURATION`-Zahlen sind auf 0–20 000 begrenzt (20 Zargen × 1000), Stockkarte hat keine Obergrenze.
- **Verfasser bei PATCH:** Ersetzte Aktionen einer Durchsicht bekommen den Aufrufer als Verfasser (wie `updateActions`); ein PATCH ohne `actions` (oder mit unveränderter Liste – Vergleich per `reflect.DeepEqual` wie bei Beobachtungen) lässt sie stehen und verschiebt nur `hive_id`/`date`.
- **revertFrames** gibt die gespeicherte Summe zurück; wurde beim Anlegen begrenzt (unter 0 oder über 1000), stellt es den Ausgangsstand nicht exakt her (wie Stockkarte). Der Test nutzt deshalb einen Fall ohne Begrenzung.
- `Reconciled.Unlinked` zählt jetzt Durchsichten und Aktionen zusammen (Log `unlinked=…`).
- `GET /api/actions/{id}` gibt es wie in Stockkarte nicht; der IDOR-Test prüft trotzdem `404`.
- Der Chat-Job (`modules/chat`, `web/chat`) und Kern-Code sind nicht berührt.

Status: OK

## Runde 2
Status: FERTIG
Commits: 06d85a5 imkerei: keep boxes and authors in step when actions change
Geändert:
- `modules/imkerei/internal/store/actions.go` – `UpdateAction` wendet für Aktionen an Durchsichten `frameDelta(neu) − frameDelta(alt)` auf die Brutzargen an, `DeleteAction` nimmt `−frameDelta(alt)` zurück, beides in derselben Transaktion; neu `sameAction` (Vergleich nach Art, Notiz und Details).
- `modules/imkerei/internal/store/inspections.go` – `UpdateInspection` ordnet die gesendeten Aktionen inhaltlich den gespeicherten zu: gleiche bleiben mit ID und `created_by_sub`, übrige werden gelöscht, neue angelegt; Zargen bekommen `Summe(neu) − Summe(gelöscht)`; `reflect.DeepEqual` über die ganze Liste entfällt.
- `modules/imkerei/internal/api/actions.go` – Kommentar von `updateAction` berichtigt.
- `modules/imkerei/internal/api/actions_test.go` – `TestFrameActionsAtInspectionEdited` (tabellengetrieben, 11 Fälle) und `TestActionAuthor/PATCH with the same actions keeps them`.
- `modules/imkerei/internal/api/env_test.go`, `log_test.go` – Ursache des sporadischen Fehlschlags behoben (siehe unten).
- `modules/imkerei/README.md` – Rähmchen bei `PUT`/`DELETE /api/actions/{id}`, Zuordnung der Aktionen beim `PATCH`.
Prüfungen: ./scripts/check – grün. `go test -race -count=1 ./modules/imkerei/...` in `golang:1` mit `CGO_ENABLED=1` (`docker run --rm`) – grün. `internal/api` mit `-count=5 -cpu=1,4` und `-count=20 -cpu=1,2,4` – grün; `TestLogsHoldNoPersonalData` mit `-count=1000` – grün (vorher 3 von 300 rot).
Review-Punkte:
- Code [hoch] Rähmchen bei PUT/DELETE: behoben, und zwar durch Nachziehen statt Ablehnen. Stockkarte (`actions.service.ts` `updateAction`/`deleteAction`) fasst die Zargen dabei gar nicht an und hat damit denselben Fehler; Pfade und JSON-Formen bleiben gleich, nur die Zargen stimmen jetzt. Regel wie beim PATCH: neu − alt, Löschen = −alt, auf das Volk der Aktion (= Volk der Durchsicht). Wechselt die Art (FRAME ↔ andere), zählt die Art ohne Rähmchen als 0. Aktionen ohne Durchsicht ändern weiter keine Zargen. Der Test prüft nach PUT (Menge, Art, nur Datum, nur Notiz), DELETE und gemischten Folgen mit PATCH, dass die Zargen genau die Summe der FRAME-Aktionen der Durchsicht bekommen haben, und dass `revertFrames` danach die Gesamtzahl der Rähmchen wiederherstellt.
- Security [niedrig] Verfasser bei PATCH: behoben. Vergleich nur nach Art, Notiz und Details; Mehrfachvorkommen werden einzeln zugeordnet, die Reihenfolge zählt nicht. Test: Anna legt 5 Aktionen (Fütterung, Rähmchen, Pflege, Notiz, Sonstiges) an, Bernd (EDITOR) schickt dieselbe Liste, dieselbe umgedreht und einen PATCH ohne `actions` – IDs und `created_by_sub` bleiben Annas; bei einer geänderten und einer neuen Aktion werden nur diese beiden Bernds, die weggelassene verschwindet. Der Hinweis aus Runde 1 ist damit überholt, README berichtigt.
- Sporadischer Fehlschlag in `internal/api`: gefunden. `TestLogsHoldNoPersonalData` sucht u. a. die Zahl `913` (Stärke einer Beobachtung) im Log; der Test-Logger schrieb die echte Uhrzeit mit Millisekunden (`time=…:05.913…`), also traf es etwa jede 100. Ausführung. Behoben: Test-Logger lassen die Uhrzeit weg (`logOptions` mit `ReplaceAttr`), und der Log-Test blendet `duration_ms=<n>` aus, weil eine langsame Anfrage unter Last ebenso eine Markerzahl treffen könnte. Produktivcode unverändert.
Hinweise für Reviewer:
- `revertFrames` stellt die Gesamtzahl der Rähmchen her, nicht unbedingt ihre Verteilung auf die Brutzargen: `applyFrameDelta` füllt und leert von oben, das Ergebnis hängt von der Reihenfolge der Schritte ab (wie in Stockkarte). Der neue Test prüft deshalb die Summe; Begrenzungen bei 0 oder 1000 vermeidet er wie in Runde 1.
- Inhaltlich gleich heißt gleich wie gespeichert. Schickt ein Client die Ausgabe von `GET` zurück, kann eine Fütterung abweichen (Ausgabe in `ml`/`L` umgerechnet, abgeleitete `amountG`/`sugarG`), dann wird sie neu angelegt, wie in Runde 1. Gleiche Eingabe wie beim Anlegen wird erkannt (im Test mit `SYRUP_2_1`, 0,5 `L`).
- Behaltene Aktionen bekommen beim PATCH Volk und Datum der Durchsicht, auch wenn ihr Datum vorher per `PUT /api/actions/{id}` abwich.
- `modules/chat`, `web/chat`, Kern-Code, `module.json` und Migrationen sind nicht berührt; keine neue Abhängigkeit.

Status: OK
