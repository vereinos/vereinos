# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff: keine neue Route. `covered` hängt an `GET /api/donations` (`spenden.lesen`) und nennt nur ID und Nummer, die `GET /api/receipts` mit demselben Recht ohnehin zeigt. `replaces_id`/`replaced_by` in `GET /api/receipts` geben nur Bestätigungs-IDs aus demselben Modul preis, keine Namen, keine Anschrift und keinen Widerrufsgrund. Die Unterabfragen sind statisches SQL ohne Eingaben, also keine Injection.
- Rechte in der Oberfläche werden nur ausgeblendet oder deaktiviert (`may.confirm`, `issueLock`). Vorschau, Ausstellen, Druck, Widerruf und Restore-Ack prüft weiter der Server (`spenden.bestaetigen`). An der Rechte- und Sperrlogik des Backends ist nichts geändert.
- Druckseiten (`lib/files.ts` `openPrintout`): `window.open` läuft synchron vor dem ersten `await`, auch beim Submit des Anschriftschritts. Danach `opener = null`. Ist das Popup blockiert, gibt es `PopupBlockedError` vor `load()`, also keinen POST und kein `ADDRESS_SHOWN`/`RECEIPT_ISSUED`. Die Blob-URL wird nach dem Laden, beim Schließen oder spätestens nach 30 s widerrufen. Bei einem Fehler wird das Fenster geschlossen. `requestBlob` legt nichts im Query-Cache ab. Ausstellen und Vorschau laufen ohne `useMutation`, der Widerruf mit `forget` (gcTime 0). `useReceipts` hat gcTime 0. Im Diff gibt es weder `localStorage`/`sessionStorage` noch `console.*` oder `innerHTML`.
- Anschrift von Hand: lebt nur im Zustand von `IssueSteps` (`fields`/`recipient`). Über `key` auf dem Ziel wird sie beim Schließen oder Zielwechsel verworfen. Bei Externen wird `recipient` nie gesendet (`!external` in `input()`). `autoComplete="off"`.
- `confirm`/`liability_ack`: werden nur aus `issueReceipt` gesendet (`issueBody(..., true)`), und `issue()` bricht ohne beide Häkchen vorher ab. Die Vorschau sendet keines von beiden.
- Shell-CSP: `style-src 'self'` plus genau die zwei SHA-256-Hashes der Druckstile (`printout.StyleSources`, derselbe Wert wie in `printout.CSP`, per Test gekoppelt). Weiter ohne `unsafe-inline`/`unsafe-hashes`. Die Blob-Seite erbt die Shell-CSP. Sie wird mit `html/template` gerendert, Inline-Skripte bleiben durch `script-src 'self'` gesperrt. Das ist keine Aufweichung gegenüber vorher (`default-src 'self'`).
- Restore-Banner und -Dialog: sendet `restored_at` unverändert vom Server, die Jahre aus Europe/Berlin und Wert + 1. Die Zahlen werden geprüft (`^\d{1,6}$`, ≥ `next_numbers − 1`). Ohne `spenden.bestaetigen` erscheint nur der Text. Der Server prüft erneut (`400 invalid`, `409 restore_not_pending`).
- Widerruf: Grund 1–200 Zeichen, wird nur gesendet und nicht wieder angezeigt. Doppeltes Senden wird über `sent` verhindert.
- `vite.config.ts` `server.fs.allow`: wirkt nur auf den Dev-Server und Vitest, nicht auf `build`. Freigegeben werden der Workspace (wie die Vorgabe) und `modules/spenden`, das ohnehin quelloffen ist und keine Geheimnisse enthält (testdata: nur `import-beispiel.csv`). Vite lauscht ohne `host`-Option nur auf localhost.
- `scripts/browsercheck`: die Restore-Markierung wird wie bei beitraege nur lesend gemountet und mit dem frisch erzeugten Testschlüssel am Ende gelöscht (Test prüft zwei Pfade). Der Modulcontainer läuft weiter mit `--user 65532`, `--read-only`, `--cap-drop ALL` und `no-new-privileges`.
- Lieferkette: keine neuen Abhängigkeiten (Go oder npm).
- DSGVO: keine neue Datenart, Löschfristen unverändert, `/vos/export` und `/vos/erase` nicht berührt. Mitgliedernamen werden nur mit `spenden.verwalten` live geladen.
- Tests: `go test ./modules/spenden/... ./docs/hilfe/...` im Worktree grün.

Urteil: OK
