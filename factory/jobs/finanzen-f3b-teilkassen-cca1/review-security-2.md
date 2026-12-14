# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- Befund 1 (TOCTOU Entwürfe) geschlossen: `UpdateDraft`, `DeleteDraft`, `BookDraft` (modules/finanzen/internal/store/drafts.go) prüfen das Konto über `readDraftWithin` in derselben Transaktion, die schreibt. Die DB läuft mit `_txlock=immediate` (store.go:160), d. h. die Schreibsperre liegt ab `BEGIN`; zwischen Prüfung und `UPDATE`/`DELETE`/Buchung kann kein anderer Schreiber den Entwurf verschieben. `DeleteDraft` löscht jetzt `WHERE id = ?` ohne `retain_until`-Bedingung, die Frist prüft aber `readDraft`/`queryDrafts` vorher in derselben Transaktion – gleiches Verhalten wie zuvor.
- `within == nil` → `ErrDraftNotFound` (fail-closed); Test `TestDraftWithin` deckt `nil` ab.
- Kein Aufrufer übergibt `AnyAccount` versehentlich: `store.AnyAccount` wird außerhalb der Tests nirgends verwendet; alle drei Handler übergeben `sc.has` (`sc.all || sc.accounts[id]`). Vereinsweite Sitzungen erhalten dadurch alle Konten, eine leere Teilkasse (`partialAllow`) keines. Das Zielkonto im Body (`account_id`/`to_account_id`) prüfen die Handler weiterhin vor dem Store-Aufruf (`403`).
- `deleteDraft` und `bookEntry` ohne eigene Vorprüfung: fremder und nicht vorhandener Entwurf liefern weiter identisch `404 draft_not_found` (Test `TestSubCashDraftMoved` mit `movingStore`). `updateDraft` behält `ownDraft` nur als Vorab-404, maßgeblich ist die Prüfung im Store.
- Reihenfolge `409 restore_unconfirmed` vor `404` in `BookDraft`: `checkRestore` hängt nur am vereinsweiten Restore-Zustand, nicht am Entwurf; die Antwort ist für fremde, eigene und nicht vorhandene Entwurfs-IDs gleich, also kein Existenz-Orakel. Den Restore-Zustand selbst sieht die Teilkasse bereits über `GET /api/restore`.
- Befund 2 (`RolesOf`): Sperre wird während des Abrufs nicht mehr gehalten; Single-Flight über Kanal, Wartende enden mit `ctx.Done()` → `ErrUnavailable` (→ `503`). Nach einem Fehlschlag 3 s (`RetryAfter`) sofort `ErrUnavailable` ohne Kernaufruf. Fail-closed bleibt: bei Fehler `holders = nil`, `etag = ""`; Cache-Treffer nur bei `holders != nil` und Alter < `MaxAge`, Uhr-Rücksprung erzwingt Neuabruf; ETag wird nur bei vorhandenen Inhabern gesendet, `304` ohne Cache führt nicht zu Daten. Abbruch nur des Aufrufers startet keine Pause und gibt den Wartenden die Chance auf einen eigenen Abruf. `checked` wird mit dem Zeitpunkt vor dem Abruf gesetzt (konservativ kürzer). Tests `TestRolesOf`, `TestRolesOfHanging`.
- Befund 3 (Doku): README „Welche Rollen zuordnen“ und `docs/datenschutz/finanzen.md` nennen die Empfehlung „nur Rollen mit eigenem `finanzen.teilkasse`“, das Risiko über `core.roles.write` und das Wiederaufleben bei gleicher Rollen-`id`, mit Handlungsanweisung (`GET /api/sub-cash` prüfen). Fehlendes Kennzeichen in der API begründet (Rollenverzeichnis liefert keine Rechte), Kandidat für F3c.
- Keine neuen Abhängigkeiten, keine neuen Logausgaben mit Personendaten, keine neuen Routen.
- `go test -count=1 ./modules/finanzen/...` grün.

Urteil: OK
