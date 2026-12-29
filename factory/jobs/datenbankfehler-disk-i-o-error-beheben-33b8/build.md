## Runde 1
Status: FERTIG
Commits: 746d01ef7 core/store: keep SQLite's temporary files next to the database

Geändert:
- `core/internal/store/tempdir.go` (neu) – setzt `SQLITE_TMPDIR` einmal je Prozess vor dem ersten Öffnen, mit Begründung „Datei statt Speicher“
- `core/internal/store/store.go`, `existing.go` – Aufruf vor `sql.Open` (`Open`, `OpenMigrations`, `OpenExisting` über `openDB`; `OpenReadOnly`)
- `core/internal/store/doc.go` – Absatz zu Zwischendateien
- `core/internal/store/readonly_test.go` (neu) – Regressionstest, läuft nur mit `VOS_TEST_READONLY_DATA`
- `core/internal/store/tempdir_test.go` (neu) – Unit-Tests zu AK 3 und 4
- `scripts/readonlycheck` (neu), `scripts/check` – Test im Container ohne `/tmp`, dazu shellcheck-Liste
- `docs/backup.md`, `docs/browserpruefung.md`, `CONTRIBUTING.md` – kurze Absätze, Tabelle der CI-Teile

### Regressionstest vor dem Fix (AK 1): 3 von 3 rot, beide Fälle
`./scripts/readonlycheck`, dreimal nacheinander, Ausgabe bis auf die Zeiten gleich:
```
=== RUN   TestReadOnlyRoot/large_update
    readonly_test.go:69: store: transaction: disk I/O error (6410) (rollback: SQL logic error: cannot rollback - no transaction is active (1))
=== RUN   TestReadOnlyRoot/audit_entries
    readonly_test.go:100: 5 of 3000 entries failed, the first with: store: transaction: audit: append: disk I/O error (6410) (rollback: SQL logic error: cannot rollback - no transaction is active (1))
--- FAIL: TestReadOnlyRoot (0.32s)
    --- FAIL: TestReadOnlyRoot/large_update (0.08s)
    --- FAIL: TestReadOnlyRoot/audit_entries (0.25s)
FAIL
exit 1
```

### Derselbe Test mit dem Fix (AK 2): 3 von 3 grün
SHA-256 vor und nach dem Fix gleich: `readonly_test.go` a0bb6578…, `scripts/readonlycheck` e7b40a9b….
```
--- PASS: TestReadOnlyRoot (0.32s)
    --- PASS: TestReadOnlyRoot/large_update (0.08s)
    --- PASS: TestReadOnlyRoot/audit_entries (0.24s)
PASS
exit 0
```

### Speicher mit dem fertigen Code (AK 5, 6)
Datenbank 494 MB (Migrationsstand plus eine Tabelle mit 480 000 Zeilen), Container `--read-only` ohne `/tmp`, `--memory 256m --memory-swap 256m`, Daten auf der Platte:

| Vorgang | Ergebnis | Höchster Speicherbedarf |
|---|---|---|
| `vos-core backup create` | Exit 0, 1,3 s | 36 920 kB |
| Tabellen-Neuaufbau als Migration über `store.OpenMigrations` (sortiert kopieren, alte Tabelle löschen, Index über alle Spalten, `UPDATE` aller Zeilen) | Exit 0 | 21 496 kB |

Backup: `ru_maxrss` des Kindprozesses (vom Kernel derselbe Höchststand wie VmHWM). Neuaufbau: `VmHWM` aus `/proc/self/status`. Danach keine `etilqs_*` im Datenordner. Das Messprogramm ist gelöscht und nicht committet.

Prüfungen:
- `./scripts/check` – grün (2 min 38 s; Web-Teil „übersprungen“, weil im Worktree kein `web/node_modules` liegt; es ist nichts in `web/` geändert)
- `GOOS=windows go vet ./core/internal/store/` – grün
- `./scripts/browsercheck --core` – fünf Läufe nacheinander auf 746d01ef7: grün, **rot (Exit 2)**, grün, grün, grün. Die drei letzten (3 bis 5) erfüllen AK 7. In allen fünf `core.log` steht „6410“ nullmal; der Kern startet unverändert mit `--read-only` ohne `/tmp`.
  - Lauf 2 (`.cache/browsercheck/20261228T181609Z`): `core/abkuerzungen` in desktop-hell scheiterte, 4 Tests wurden danach nicht beendet. Kein Datenbankfehler, sondern ein Wettlauf zweier Abläufe (laut Trace): `core/gruppen` („Gruppe von Hand“) legt „Test desktop-hell“ an, nimmt Clara kurz auf und löscht die Gruppe. `core/abkuerzungen` übernahm um 18:24:42 Claras Gruppen, wartete 24 s auf die Passkey-Bestätigung und bekam dann bei `POST /api/v1/groups/9446c19d…/members` 404. Hier nicht behoben (außerhalb der Spec, keine Änderung an `web/`), kann aber weitere Prüfläufe stören. Vorschlag für einen Folgejob: in `core/gruppen` ein anderes Mitglied als Clara verwenden.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Die Umgebung gilt für den ganzen Prozess. `vos-core` startet keine Kindprozesse, geerbt wird die Variable also nirgends.
- Maßgeblich ist die zuerst geöffnete Datenbank. Im laufenden Kern ist das immer `<data_dir>/core.db`. `vos-core backup restore` auf der Kommandozeile öffnet zuerst die entpackte Kopie in einem privaten Ordner, der später wegfällt; danach sucht SQLite selbst weiter (`/var/tmp`, `/tmp`), wie in der Spec festgelegt.
- Der Fall „audit entries“ hängt nur vom Startwert und vom Schema ab. Eine spätere Migration an `audit_log` kann den Startwert harmlos machen; der Fall „large update“ bleibt davon unabhängig.

## Runde 2
Status: FERTIG
Commits: ecb80e749 readonlycheck: work under umask 077, fail when the test did not run

Geändert:
- `scripts/readonlycheck` – `chmod 755` nach dem Bauen; Ausgabe nach `.cache/store-readonly.log`, Exit-Code des Containers bleibt erhalten, ohne `--- PASS: TestReadOnlyRoot` Exit 1
- `web/e2e/flows/core/gruppen.spec.ts` – „Gruppe von Hand“ nimmt Bernd statt Clara (nur Testcode, im Auftrag dieser Runde ergänzt)

Prüfungen (nacheinander, auf ecb80e749):
- `./scripts/check` – grün, diesmal mit Web-Teil (vorher `pnpm install` in `web/`)
- `./scripts/browsercheck --core` – ein Lauf, grün (Exit 0), 232/232 Abläufe, `core/gruppen` und `core/abkuerzungen` in allen vier Projekten grün; „6410“ in `core.log` nullmal. Bericht: `.cache/browsercheck/20261228T192317Z`

Review-Punkte (review-code-1):
1. behoben. Hier gibt es kein lokales Go; nachgestellt mit einem Ersatz-`go` im PATH, das im Go-Image mit `umask 077` baut, Testprogramm vorher gelöscht:
   - altes Skript: Datei 0700, `exec: "/store.test": permission denied`, Exit 126
   - neues Skript: Datei 0755, `--- PASS: TestReadOnlyRoot`, Exit 0
2. behoben, beide Fälle mit einem vorübergehend geänderten Skript geprüft:
   - `VOS_TEST_READONLY_DATA` kommt nicht an: `--- SKIP`, danach „TestReadOnlyRoot did not run“, Exit 1
   - `-run` passt auf nichts: „no tests to run“, danach dieselbe Meldung, Exit 1

review-security-1: keine Befunde.

Hinweise für Reviewer:
- Der Wettlauf zwischen `core/gruppen` und `core/abkuerzungen` trat in Runde 1 in einem von fünf Läufen auf. Ein grüner Lauf belegt die Korrektur daher nicht allein; sie folgt daraus, dass `core/abkuerzungen` nur Claras Gruppen übernimmt.
- Bernd ist schon in „Übungsleiter“. Laut Suche in `web/e2e/flows/core` prüft kein anderer Ablauf Bernds Gruppen.
