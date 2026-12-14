## Runde 1
Status: FERTIG
Commits: aee068e Derive per-module data keys and mark restored data
Geändert:
- `core/internal/oidc/keys.go` (+ `keys_test.go`): `ModuleDataKey` über `deriveKey`, Info `"vereinos module data v1" ‖ 0x00 ‖ id`, ungültige ID → Fehler; Golden-Wert unabhängig per Python-HKDF berechnet.
- `core/internal/manifest/manifest.go`, `sdk/module.schema.json`: Feld `data_key` (bool, `omitempty`, damit bestehende Manifeste/Ausgaben byte-gleich bleiben); Tests für true/Nicht-Boolean.
- `core/internal/modules/{handler,jobs,manage}.go`: `Options.DataKey`, `JobRequest.DataKey`; `startJob` leitet bei install/update eines `data_key`-Moduls ab (vor `reserveUpdate`/`Prepare`, damit ein Fehler nichts reserviert), `StartJob` sendet base64url nur bei install/update; neuer Code `data_key_changed` in `jobCodes`.
- `core/cmd/vos-core/{main,modules_wiring}.go`: `core.moduleDataKey` (Closure über `key`), gesetzt neben dem Provisioner – nur mit `supervisor_socket`.
- `core/internal/supervisor/datakey.go` (neu): Dateinamen, Muster, `writeDataKey` (anderer Inhalt → `data_key_changed`, gleicher → nicht neu schreiben), `checkKeptDataKey`, `ensureRestoredAt`, `markRestored` (in place, `O_TRUNC`, gleiche Inode, fsync).
- `supervisor/compose.go`: `Compose(…, keys *DataKeyFiles)`, `addDataKey` nach Postgres/Relay; Pflicht genau bei `data_key` (wie Ingress). Alle Aufrufer/Tests mit `nil` ergänzt.
- `supervisor/update.go`: `composeInputs` liest die Schlüsseldateien zurück; `updatedCompose/refreshedCompose/derivedCompose` bekommen `keys`; `updateDataKey` vor Docker und Backup; `rollbackWithData` schreibt `StartedAt` vor dem Start.
- `supervisor/supervisor.go`: install schreibt Schlüssel + leeres `restored_at` vor dem ersten Docker-Aufruf; CLI ohne Schlüssel → Exit 2 „install it through the core“; remove löscht `data_key` immer.
- `supervisor/state.go`: `removeSecretsDir` kennt `data_key`, `restored_at` (nicht in `secretFiles`, sonst meldete remove fälschlich „database kept“).
- `supervisor/jobs.go`, `codes.go`: `jobRequest.DataKey`, Prüfung Muster + nur install/update (400), 400 auch für ein Modul ohne `data_key` im Katalog; `CodeDataKeyChanged`.
- `supervisor/backup.go`, `backup_sqlite.go`: `markRestored(Manifest.CreatedAt)` nach dem Zurückspielen, vor `startModule`; scheitert es, bleibt das Modul gestoppt.
- Tests: `supervisor/datakey_test.go` (AK 4–12), `modules/datakey_test.go` (AK 3, 12).
- Oberfläche: `web/app/src/lib/modules.ts` + `locales/{de,en}.json` + Test: Text für `data_key_changed`.
- Doku: neu `sdk/datenschluessel.md`; Verweise in `sdk/pflicht-endpunkte.md`, `docs/supervisor.md` (Install-Schritt, Remove/Purge, Dateiliste, Umgebung, `0644`-Begründung), `docs/supervisor-schnittstelle.md` (Feld `data_key`, Code).
Prüfungen: ./scripts/check – grün (inkl. Oberfläche nach `pnpm install` im Worktree; node:test „skipped 0“).
Review-Punkte: – (Runde 1)

Abweichungen / Entscheidungen:
- **Dateirechte `data_key` 0644 im 0700-Ordner** (wie Spec, wie `db_password`/`oidc_client_secret`): Unter rootless Docker gehört eine Datei des Supervisor-Benutzers im Container `root` (uid 0 der User-Namespace); das Modul läuft als `65532:65532`, also „other“. Mit `0600`/`0640` könnte es die Datei nicht lesen, und `chown` auf eine Sub-UID kann der unprivilegierte Supervisor nicht. Den Schutz am Host übernimmt `secrets/` und `secrets/<id>` mit `0700` (geprüft durch `ensurePrivateDir`): kein anderer Host-Benutzer kommt bis zur Datei. Den Bind-Mount richtet dockerd (läuft als Supervisor-Benutzer) ein, der den Ordner durchqueren darf. Im Container sieht nur dieses Modul die Datei (Compose-Secret nur am Moduldienst, nicht an `db`/Relay – getestet). Strenger ginge nur mit Gruppen-Mapping/`chown` über einen Hilfscontainer – mehr Komplexität ohne Gewinn gegenüber den vorhandenen Geheimnissen.
- `data_key` wird bei install schon **vor** dem ersten Docker-Aufruf geschrieben (nach Versions-/Herausgeberprüfung), damit `data_key_changed` vor jeder Änderung greift. Bei einer neuen Installation bleibt die Datei auch nach einem späteren Fehlschlag stehen – harmlos, sie ist deterministisch und wird bei remove gelöscht.
- `markRestored` schreibt nur, wenn `secrets/<id>/restored_at` existiert (wird nur für `data_key`-Module angelegt, mit `--purge` gelöscht). Nach einem Rollback auf eine Version ohne `data_key` wird die Markierung trotzdem fortgeschrieben, wenn die Datei da ist – so stimmt sie bei einem späteren Update wieder.
- Ein `data_key` für ein Modul, dessen Katalog-Manifest keinen verlangt, lehnt `serve` mit `400 invalid_request` ab (Spec nennt nur Muster/Aktion; zusätzliche Schranke, Kern sendet ihn nie so).
- `"data_key": null` gilt wie die übrigen Zeigerfelder als „nicht gesetzt“.
- Keine Migration 0049 (nichts im Kern gespeichert).

Nur auf der VM prüfbar:
- Dass der echte Container (rootless Docker, uid 65532) `/run/secrets/data_key` und `/run/secrets/restored_at` lesen kann (0644 im 0700-Ordner) und dass ein In-place-Schreiben von `restored_at` in einem schon angelegten Container sichtbar ist (Bind-Mount derselben Inode). Die Fake-Docker-Tests prüfen nur Inode, Inhalt und Reihenfolge (vor `compose up`).
- Ende-zu-Ende über die Oberfläche: Install/Update eines `data_key`-Moduls durch den Kern (es gibt noch kein solches Modul im Katalog; Beiträge folgt in B-Jobs).

Hinweise für Reviewer:
- `refreshedCompose(raw, nm, image, keys)`: `keys == nil` nimmt die Dateien aus `compose.json` (Refresh, CLI-Update), ein Modul ohne `data_key` bekommt nie welche.
- Kein Log/Fehler enthält den Schlüssel: Fehler nennen nur Pfade; Tests prüfen base64/std-base64/hex/roh im Log bei install, Wiederholung, `data_key_changed`, update, Ablehnungen.
- `TestNeverOpensCoreKey` prüft per AST, dass kein String im Supervisor `core.key` als Pfad nennt; `TestNoCoreImports` verbietet `auth`/`oidc` ohnehin.
