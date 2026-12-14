# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (3. Lauf, exit 0, „all checks passed“). Die ersten beiden Läufe waren rot, weil der Rechner überlastet war (Lastmittel 70–99 durch parallele Jobs): Fehler in `web/spenden`, `web/app` (190 Fehlschläge, u. a. `admin-modules-manage.test.tsx`) und SIGKILL in `imkerei`/`app`. Keine dieser Stellen berührt der Diff. Einzeln ausgeführt waren alle grün: `go test ./core/internal/modules/ ./core/internal/supervisor/`, gofmt, vet, vitest `publishers.test.ts` und `admin-modules-manage.test.tsx` (160/160).

## Befunde
1. [niedrig] Akzeptanzkriterium 4 (Sicht im Assistenten unter `pnpm dev`) wurde laut build.md nicht im Browser geprüft. Indirekt ist es abgedeckt: Die Fehlermeldung hängt nur an `keyBlob`, und der Fingerabdruck wird per vitest gegen den Wert von `ssh-keygen -l` geprüft. → Vor dem Merge einmal von Hand im Assistenten ansehen, sofern die Abnahme das verlangt; sonst kein Handlungsbedarf.

Geprüft ohne Befund:
- **Kern:** `publisherKey` (`core/internal/modules/publishers.go:262`) lehnt `\r`/`\n` weiter vor `strings.Fields` ab. Die Rückgabe bleibt `f[0] + " " + f[1]`, deshalb geht kein Kommentar an den Supervisor, ins Log oder in den Speicher. Die Kommentarlänge begrenzt weiter nur `maxPublisherBody`.
- **Supervisor:** `publisherKeySigner` ist unverändert.
- **Oberfläche:** `keyBlob` folgt derselben Regel. Die Meldung `modules.publishers.wizard.problem.key` ist unverändert.
- **Tests:** Der neue tabellengetriebene `TestPublisherKey` deckt alle Fälle der Spec ab, dazu einen Blob, der kein Schlüssel ist. Der Handler-Test enthält `\n`/`\r` im Kommentar → `400 invalid_key` und einen `POST` mit mehrteiligem Kommentar → `201`. Der Stub prüft, dass der Schlüssel ohne Kommentar ankommt (`keys` wird unter dem bestehenden Mutex geschrieben). vitest verschiebt die Fälle laut Spec von der Ablehnungs- in die Annahmeliste.
- **Doku:** In `supervisor-schnittstelle.md` ist der Absatz „Rückweg und Entfernen“ ohne „Es fehlt:“ bzw. „lässt sich nicht zurücknehmen“. Er verlinkt `supervisor.md#rückbau` und `#rückbau`; beide Anker existieren (`### Rückbau`). Das Feld `rollback` (`completed`/`interrupted`), der Auftrag `rollback`, „Vorige Version“ (existiert in `de.json`) und die Aussage „nie ältere Version“ nur für `update` passen zur Spec. Die Ergänzungen in `installation.md` und `module-anbieten.md` entsprechen der Spec.
- **Konventionen:** Englische Kommentare, gofmt sauber, keine neue Abhängigkeit, kein toter Code.

Urteil: OK
