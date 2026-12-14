## Runde 1
Status: FERTIG
Commits: cdcf914 Fake timers for terminal confirm test, install line, SDK answers
Geändert:
- `docs/architektur.md` – nur Zeile 139: Ist-Stand der Installation (`.deb` + `install.sh` aus dem Codeberg-Release, Signatur von `SHA256SUMS` und Prüfsummen prüfen, Assistent im Browser), Links auf `installation.md` und `installation.md#update`, „Ein eigenes apt-Repository gibt es noch nicht.“ `git diff --stat`: 1 insertion, 1 deletion. Abweichung vom Spec-Wortlaut „signiertes `.deb`“: signiert ist `SHA256SUMS` (`SHA256SUMS.sig`), nicht das `.deb` selbst; die Zeile sagt das so.
- `web/app/src/pages/admin-terminal.test.tsx` – Block „a request of the shell“ mit `vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })` in `beforeEach`, `vi.useRealTimers()` in `afterEach`; `passHold(ms = CONFIRM_HOLD_MS)` ist `act(() => vi.advanceTimersByTimeAsync(ms))`. Test „holds Bestätigen…“ geschärft (siehe unten); alle bisherigen `expect`s bleiben.
- `web/app/src/test/render.tsx` – `flush()`: bei `vi.isFakeTimers()` `vi.advanceTimersByTimeAsync(0)`, sonst wie bisher echtes `setTimeout(0)`.
- `sdk/calendar.md`, `sdk/inbox.md` – `## Fehler` → `## Antworten`, Tabelle `Status | Body | Bedeutung`, Status in Backticks, Body als vollständiges JSON, Erfolgszeilen vorne (Kalender `200` `{}` und `204`, Postfach `202` `{"id":"<uuid>"}`). Alle bisherigen Zeilen inhaltlich erhalten; 50-ms-Absatz und „Gründe in `fields`“ unverändert. Den Unterabschnitt „Codes in `fields` und was zu tun ist“ habe ich weggelassen: Die Handlungsempfehlungen je Code stünden so nicht im Code und wären neue Aussagen.

Prüfungen: `./scripts/check` – grün (`.cache/sammeljob3-check.log`). `pnpm typecheck` grün, `pnpm test` (1332 Tests) grün.

### Teil 2 im Einzelnen
**Reproduktion vorher** (`.cache/sammeljob3-before.log`, `.cache/sammeljob3-before-full.log`): 48× `yes > /dev/null` auf 24 Kernen. 10× nur `admin-terminal.test.tsx` und 3× ganze Suite: alle grün, ein Fehlschlag ließ sich auf dieser Maschine **nicht** auslösen. Gemessen wurde aber die Ursache: Ohne Last brauchen die Hold-Tests 1,06–1,09 s, „holds Bestätigen…“ 2,1 s; unter Last in der ganzen Suite 1,3–1,6 s bzw. 2,5–2,6 s, fast alles echtes Warten (2× 1020 ms). Bis zum vitest-Zeitlimit von 5 s bleibt damit wenig Luft auf schwächeren oder stärker ausgelasteten Maschinen (z. B. parallel zu Go-Tests in `./scripts/check`). Die Ursache steht im Commit.

**Nachher, Dauer des Blocks** (Summe der 18 Tests aus `--reporter=verbose`): ohne Last 0,72–0,74 s (< 1 s, Kriterium 2); „holds Bestätigen…“ 44 ms statt 2,1 s. `grep -n "CONFIRM_HOLD_MS + 20"` leer.

**Unter Last (Kriterium 3):** jeweils 48× `yes > /dev/null` auf 24 Kernen parallel.
- 20× `pnpm test -- admin-terminal` in `web/app`: 20/20 grün (`.cache/sammeljob3-after-load.log`). Hinweis: Wegen des `--` filtert vitest dort nicht, jeder Lauf war die ganze Suite (1332 Tests) – also eine strengere Probe.
- 20× `pnpm exec vitest run src/pages/admin-terminal.test.tsx`: 20/20 grün, Block 2,5–4,4 s CPU-gebunden, längster Einzeltest unter 200 ms (`.cache/sammeljob3-after-load-filtered.log`). Kein Test wartet mehr echte Zeit.

**Schärfung (Kriterium 4):** Nach dem Öffnen `flush()` (lässt fällige 0-ms-Timer laufen), dann `aria-disabled="true"`, Klick sendet nichts; nach `CONFIRM_HOLD_MS - 1` ms weiter `aria-disabled="true"` und ein Klick sendet nichts; nach 1 ms mehr frei. Zusätzlich: nach dem Tausch der Anfrage ist der Knopf nach `CONFIRM_HOLD_MS - 1` ms noch gehalten (der Timer startet beim Tausch neu).

**Gegenprobe (Kriterium 5, nicht committet, `.cache/sammeljob3-gegenprobe.log`):**
- `CONFIRM_HOLD_MS = 0` → „holds Bestätigen…“ schlägt fehl (`expected null to be 'true'`).
- Haltetimer entfernt (Timer setzt `released` nie) → 6 Tests schlagen fehl, u. a. „holds…“ (`expected true to be false`).
- Timer 1 ms kürzer (`CONFIRM_HOLD_MS - 1`) → „holds…“ schlägt fehl.
Danach `git checkout` der Komponente; `terminal-confirm-dialog.tsx` ist unverändert.

### Teil 3: Stichprobe gegen den Kern
Kalender (`core/internal/calendar/module.go`, `http.go`, `calendar.go`): `200 {}` = `writeJSON(w, http.StatusOK, struct{}{})`; `204` = `WriteHeader(StatusNoContent)` bei DELETE; `400 invalid` mit `fields` (`end: before_start`, `start: too_late`, `endDate: too_long`, `key: invalid`, `to: invalid`); `400 invalid_body` / `413 too_large` (`maxBody = 16 << 10`) / `415 unsupported_media_type` aus `decodeJSON`; `401 invalid_client` mit `WWW-Authenticate: Basic`; `403` über `access.WriteForbidden(access.Right(manifest.CalendarWrite))` → `{"error":"forbidden","rights":["core.calendar.write"]}`; `405 method_not_allowed` mit `Allow: PUT, DELETE`; `409 too_many` aus `ErrTooMany` (`MaxPerSource = 5000`, auch in `Withdraw`).
Postfach (`core/internal/inbox/module.go`, `inbox.go`): `202 {"id":…}`; `400 invalid`, `invalid_body` (fehlt `meta` → zusätzlich `fields: {"meta":"required"}`, das habe ich in der Bedeutung ergänzt, weil der Code es so liefert), `not_pdf` (`ErrNotPDF`); `401 invalid_client`; `403` mit `core.inbox.deliver`; `405` (nur `POST`); `409 key_conflict`; `413 too_large` (`MaxFileSize = 10 << 20`, `maxMeta = 8 << 10`); `415`; `507 quota_exceeded` (`StatusInsufficientStorage`).
`grep -rn "calendar.md#fehler\|inbox.md#fehler"` leer.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- `flush()` ist global; ohne Fake-Timer bleibt es Wort für Wort beim alten Zweig. Fake-Timer gibt es nur im Block „a request of the shell“, `requestAnimationFrame`, `queueMicrotask` und `Date` bleiben echt.
- `passHold` behält seinen Namen und nimmt jetzt optional `ms`; dadurch bleiben die Aufrufe in den übrigen Tests unverändert.
- Kriterium 2 „unter 1 s“ gilt für die unbelastete Maschine (0,72 s); unter 48-facher CPU-Last ist der Block CPU-gebunden (2,5–4,4 s für 18 Tests), wartet aber nicht mehr.
