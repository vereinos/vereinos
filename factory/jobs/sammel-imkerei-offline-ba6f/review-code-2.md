# Code-Review Runde 2

Prüfungen: ./scripts/check – nicht erneut ausgeführt (laut Auftrag). Gezielt geprüft:
- `./scripts/go-run go test -count=1 ./modules/imkerei/internal/store/... ./modules/imkerei/internal/api/...` – grün
- `pnpm --filter imkerei vitest run batch-offline.test.tsx batch.test.tsx queue i18n.test.tsx` – grün (119 Tests)
- `gofmt -l` auf `batches.go`/`batches_test.go` – keine Ausgabe

## Prüfung der vier Befunde aus Runde 1

1. **Security niedrig** (`batches.go`, `batchReplay` nach Verschiebung auf anderes Volk): `hive_id` wird wieder mitgelesen und bei `hive != in.HiveID` als `ErrIDTaken` behandelt, zusätzlich zur bestehenden `ours`-Prüfung. Neue Testfälle in `TestInspectBatchRollsBack` („repeat“ → `ErrReplay`, „moved to another hive“ → `ErrIDTaken`, sequenziell mit `UpdateInspection` davor) decken genau den im Befund beschriebenen Ablauf ab. Behoben.
2. **Code niedrig** (zwei Texte für doppelte `hiveIds`): Store-Meldung jetzt `"hiveIds must not repeat a hive"`, wortgleich mit der API-Meldung in `api/batches.go:225`. Behoben.
3. **UX niedrig** (Handlungshinweis doppelt in `planClosed`/`planChanged`): Satz in eigenen Schlüssel `queue.reason.planNext` ausgelagert, in `queue.tsx` über `PLAN_CONFLICTS`-Set an die beiden 409-Texte angehängt; angezeigter Text für Nutzer unverändert (geprüft: Satzfolge identisch zur Runde 1). `EDIT_REASONS`/andere Gründe bleiben unberührt. Behoben.
4. **UI niedrig** (Screenshot `/queue` mit `planClosed` bei 360 px fehlt): laut `build.md` bewusst nicht Teil dieser Runde; der ursprüngliche UI-Befund war „nicht blockierend, bei Gelegenheit“ – vertretbar, da kein neues Markup/CSS für den Konfliktzustand hinzugekommen ist (nur Textbaustein-Zusammenführung).

Zusätzlich sauber: `closedAlready` ruft jetzt `followPlan(e, undefined)` wie im Erfolgsfall, bevor der Eintrag entfernt wird; für `plan.cancel` ignoriert `followPlan` die Antwort (`open` ist für diesen `kind` immer `false`), sodass der Plan korrekt aus den `plan:`-Schnappschüssen fällt und die Apiary für `keepPlans` vorgemerkt wird. Neuer Test in `batch-offline.test.tsx` legt vorher zwei Pläne in `plan:a1` an und prüft, dass nach dem 409 nur der nicht betroffene übrig bleibt – deckt genau das ab, ohne Fix rot (laut build.md).

## Befunde

Keine.

Urteil: OK
