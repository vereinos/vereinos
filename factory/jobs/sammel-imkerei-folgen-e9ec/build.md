## Runde 1
Status: FERTIG
Commits: 50e6138 imkerei: follow-ups from split, actions, navigation and shares
Geändert:
- `modules/imkerei/internal/store/split.go`: `UndoSplit` zählt auch eine selbst geänderte Tochter (`updated_at > created_at`) und Einträge in `batch_inspection_hives` mit `status <> 'PENDING' OR skipped_count > 0`; Doku-Kommentar angepasst (Zargen zählen nicht).
- `modules/imkerei/internal/store/inspections.go`: `UPDATE actions …` und `syncConsumption` der behaltenen Behandlungen nur bei neuem Volk oder Datum (Vergleich über `FormatTime`); Doku-Kommentar geglättet.
- `modules/imkerei/internal/api/server.go`: `emptyBody` erkennt bei `noBody`-Routen ohne Content-Type und mit `ContentLength == -1` per `io.ReadFull` von 1 Byte einen leeren chunked Body (`r.Body = http.NoBody`); `MaxBytesReader` liegt jetzt vor der Prüfung, gilt also auch für das gelesene Byte.
- `modules/imkerei/internal/api/json.go`: `opt[T]` hat jetzt `IsZero` und `MarshalJSON` (fehlt/null/Wert) und wird auch für Antworten benutzt.
- `modules/imkerei/internal/api/hives.go`: `parentHiveId`/`parentHive` als `opt[…]` mit `omitzero`, statt `**T`; `listHives` nimmt `includeArchived=true|false` (Standard true, nur mit `includeInactive=true` und ohne `status` wirksam, sonst 400).
- `modules/imkerei/internal/store/hives.go`: `HiveFilter.ExcludeArchived` (`h.status <> 'ARCHIVED'`).
- `modules/imkerei/README.md`: Undo-Bedingung, chunked leerer Body, `includeArchived`, `/hives` mit `['hives','current']` und „Weitere Völker“.
- `web/imkerei/src/lib/api.ts`, `api/hooks.ts`: `api.currentHives()` und `useCurrentHives` (Schlüssel `['hives','current']`, direkt hinter `useAllHives`).
- `web/imkerei/src/pages/hive-list.tsx`: nutzt `useCurrentHives`; `groupHives` legt Völker unbekannter Stände in eine Gruppe `hive.otherApiaries` am Ende (id `apiary-other`); der Filter auf ARCHIVED im Client entfällt, das macht jetzt der Server.
- `web/imkerei/src/components/app-nav.tsx`: Kommentar, warum `loaded` Abhängigkeit ist.
- `web/imkerei/src/lib/queue.ts`: `clearAll` ohne `refreshQueue()`; Doku sagt, wer danach auffrischt. Weitere Aufrufer gibt es nicht (nur `bindAccount`, `discardForeign`).
- `web/imkerei/src/lib/offline.ts`: `discardForeign` ruft `refreshQueue()` in `finally`, damit der Zustand auch nach einem fehlgeschlagenen `putMeta` stimmt (die Einträge sind dann schon weg).
- `web/imkerei/src/locales/de.json`, `en.json`: `hive.otherApiaries` neu, `split.undo.conflictText` erweitert („… Sammel-Durchsichten oder Änderungen am Volk“ / „… batch inspections or changes to the hive“).
- `web/imkerei/src/test/fake-server.ts`: kann `includeArchived=false`.
- Tests: `api/split_test.go` (`TestUndoSplitDaughterChanged`: unberührt 200, umbenannt 409, PENDING in Sammel-Durchsicht 200, übersprungen 409, ausgelassen 409; prüft `updated_at = created_at` der neuen Tochter; in `TestSplit` die Bytes `"parentHiveId":null,"parentHive":null` und die Werte der Tochter), `store/inventory_test.go` (`TestUpdateInspectionKeepsActions`: Trigger zählt UPDATEs auf `actions` und DELETEs auf `stock_movements`; gleiche Aktionen → 0, neues Datum → Verbrauch folgt), `api/feeding_roundtrip_test.go` (Fütterungen 750 ml, 1500 ml → „1.5 L“, 2,5 kg; GET-Details wörtlich per PATCH zurück: IDs, Ersteller, `amountG`/`sugarG` gleich), `api/batches_test.go` (`TestBatchChunkedNoBody`), `api/api_test.go` (`TestHivesIncludeArchived`, 400 für `includeArchived=x`), `hive-list.test.tsx`, `foreign-entries.test.tsx`, `split.test.tsx`.

Prüfungen: ./scripts/check – grün (erster Lauf rot an einem Typfehler im neuen Test, behoben). ./scripts/browsercheck (alle Abläufe, ohne parallelen check) – Exit 0, keine Befunde; Hinweise: axe ungeprüft 63, Ziele < 48 px (mobil) 46; Bericht `.cache/browsercheck/20261103T180033Z` im Worktree.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Umfang 3: Der Round-Trip-Test bestand ohne Änderung, `sameFeeding` bleibt daher wie es ist (laut Spec genügt der Test als Beleg).
- Umfang 4: Abweichung von der Spec mit Begründung. Den gelesenen Body setze ich nicht per `io.MultiReader` wieder zusammen. Ein Body ohne Content-Type, der ein Byte hat, wird immer mit 415 abgelehnt, und der Handler liest ihn nie. Das Zusammensetzen wäre toter Code. Kommt dagegen ein Content-Type mit, liest `emptyBody` gar nichts.
- Akzeptanzkriterium 4 nennt 200 für `…/start`. Für einen DRAFT liefert der Server wie bisher 201, für eine schon gestartete Sammel-Durchsicht 200. Der Test prüft beides, chunked und ohne Content-Type.
- Umfang 1, Seiteneffekt: Ein geändertes Datum der SPLIT-Aktion setzt `installation_date` und `updated_at` der Tochter (`updateSplitAction`). Danach braucht die Rücknahme `force`. Das folgt der Regel „`updated_at > created_at`“ der Spec und steht so in der README. Soll eine Korrektur des Datums nicht zählen, müsste das jemand entscheiden. `recomputeStatus` ändert `updated_at` nur mit einem Status, und der braucht eine STATUS_CHANGE-Aktion, die ohnehin zählt. Das Umbenennen im Test setzt die Uhr eine Minute weiter, weil die Testuhr steht.
- Umfang 5: „Kein `**`“ gilt für die JSON-Felder in `api/hives.go`. Die übrigen `**` im Paket (Zeiger auf Ziel-Felder in `apiaries.go`, `actions.go`, `quickchecks.go`, `inspections.go`) sind keine Doppelzeiger-Felder einer Ausgabe und liegen außerhalb des Umfangs. Die Golden-Dateien `hive-get*.json` sind unverändert grün.
- Umfang 6: `includeArchived` wirkt nicht neben `status` (der Status geht vor, z. B. `status=ARCHIVED` liefert weiter die archivierten Völker). `overview.tsx` und `hive-detail.tsx` sind nicht angefasst.
- Umfang 2: Behaltene Behandlungen buchen bei gleichem Volk und Datum nicht neu. Wurde in der Zwischenzeit ein passender Lagerposten angelegt, bucht erst eine Änderung von Datum oder Behandlung. So verlangt es die Spec.

## Runde 2
Status: FERTIG
Commits: 859ab8a imkerei: name the reasons when a split cannot be undone
Geändert:
- `modules/imkerei/internal/store/split.go`: Die Zählung steht jetzt in `undoConflict`. Sie liefert einen `*SplitError` mit `Reasons` (Konstanten `Reason*`, feste Reihenfolge) und `ChangedAt` (nur bei `daughterChanged`). Der Schutz ist unverändert: dieselben sechs Bedingungen, `force` nur für `OWNER`.
- `modules/imkerei/internal/api/split.go`, `apiaries.go`: Der 409 einer Rücknahme hat jetzt `writeSplitConflict` als Form, also NestJS-Fehler plus `reasons` (immer eine Liste) und `daughterChangedAt` (ISO, nur bei `daughterChanged`).
- `modules/imkerei/internal/api/split_test.go`: In `TestUndoSplit` werden die Gründe geprüft (Durchsicht → `inspections`,`actions`; Schnellkontrolle → `quickChecks`; Ableger der Tochter → `actions`,`offspring`). `TestUndoSplitDaughterChanged` prüft Gründe und Zeitpunkt. Neuer Fall „date corrected“: eine reine Datumskorrektur bleibt 409 `daughterChanged`. Die Schleife nimmt die Rähmchen jetzt nur aus der untersten Brutzarge, sonst gehen der Mutter beim sechsten Fall die Rähmchen aus.
- `web/imkerei/src/lib/api.ts`: `ApiError` trägt jetzt auch den JSON-Body einer Fehlerantwort (`body`). Gezeigt wird weiter kein Servertext, die Oberfläche liest nur feste Felder.
- `web/imkerei/src/types/actions.ts`: `SPLIT_CONFLICT_REASONS`, `SplitConflict`, `splitConflictOf`. Unbekannte Kennungen fallen weg, die Reihenfolge ist die des Moduls, ein Zeitstempel zählt nur mit `daughterChanged` und muss gültig sein.
- `web/imkerei/src/components/split-action.tsx`: `ConflictReasons` zeigt je Grund einen kurzen Satz in einer Liste, `daughterChanged` mit Datum und Uhrzeit. Ohne Gründe kommt ein allgemeiner Satz. Die Liste steht vor dem Satz zu den Folgen und gehört zur Beschreibung des Dialogs. Das gilt für den Dialog der Halterin (`ConfirmDialog`) und für den Hinweisdialog der Helfer (`NoticeDialog`).
- `web/imkerei/src/components/confirm-dialog.tsx`: Neue optionale Eigenschaft `lead` zwischen Titel und Text, mit `aria-describedby` auf `lead` und Text. Ohne `lead` bleibt alles wie bisher.
- `web/imkerei/src/locales/de.json`, `en.json`: `conflictTitle` heißt jetzt „Der Ableger wurde schon bearbeitet“, `conflictText` ist nur noch der kurze Satz zu den Folgen, `ownerOnly` lautet „Trotzdem zurücknehmen kann nur die Halterin oder der Halter des Stands.“, neu ist `split.undo.reason.*` mit 8 Sätzen.
- `web/imkerei/src/test/fake-server.ts`: Der 409 nennt jetzt Gründe wie das Modul. Ein neues Datum des Ablegers setzt `changedAt`, das als `daughterChangedAt` zurückkommt.
- Tests: `split.test.tsx` mit den Fällen Halterin (Liste mit nur dem zutreffenden Grund, `aria-describedby`), Datumskorrektur mit Zeitpunkt, 409 ohne Gründe (en, allgemeiner Satz), Helfer (zwei Gründe, neuer Hinweis) und `splitConflictOf` tabellengetrieben. `i18n.test.tsx` prüft alle Gründe in de/en. `lib/save.test.ts` erwartet `ApiError(409, {})`, weil der Body jetzt mitkommt.
- `modules/imkerei/README.md`: Neu sind `reasons`/`daughterChangedAt` mit Beispiel und die Begründung, warum eine Datumskorrektur zählt. Der Ablauf des Konflikt-Dialogs ist neu beschrieben.

Prüfungen: `./scripts/check` grün, im ersten Lauf rot an `lib/save.test.ts` (`toEqual(new ApiError(409))` ohne Body), behoben. `./scripts/browsercheck --flow grundablauf` mit Exit 0 und 0 Befunden in allen 4 Projekten (Bericht `.cache/browsercheck/20261103T181823Z` im Worktree). Einen eigenen Ableger-Ablauf gibt es nicht. Ich habe grundablauf gewählt, weil er den Löschdialog (`ConfirmDialog`) mit Fokus und Escape prüft.

Review-Punkte:
- UX 1 (mittel, Datumskorrektur): Umgesetzt wie vom Orchestrator entschieden. Der Schutz bleibt, die 409-Antwort nennt die Gründe als Kennungen, und der Dialog nennt nur die zutreffenden, bei einer Änderung mit Zeitpunkt („Er wurde am … geändert, etwa der Name oder das Datum des Ablegers.“). Helfer bekommen den Hinweis, dass die Halterin oder der Halter trotzdem zurücknehmen kann.
- UX 2 (niedrig, `conflictText` zu lang): Behoben. Die lange Aufzählung ist durch einzelne kurze Sätze ersetzt, `conflictText` sagt nur noch die Folge.
- UX 3 (niedrig, Browserhinweise): Kein Handlungsbedarf laut Review, nicht angefasst.

Hinweise für Reviewer:
- Die Kennung für Sammel-Durchsichten heißt `batches` (Plural wie die übrigen), nicht `batch` wie im Beispiel des Auftrags.
- `daughterChangedAt` ist `updated_at` der Tochter, also der Zeitpunkt der letzten Änderung, nicht der ersten.
- `ApiError.body` ist neu und allgemein. Bisher liest nur der Ableger-Dialog daraus, und nur die festen Kennungen. Servertexte (`message`) zeigt die Oberfläche weiter nie an (Test: „server text“ erscheint nicht).
