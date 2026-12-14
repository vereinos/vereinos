# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Rechte serverseitig: `modules/spenden/internal/api/server.go:220-229` – `runs/preview`, `runs`, `simple-proofs/preview`, `simple-proofs`, `simple-proofs/{id}/print` verlangen `RightConfirm`; `receipts/numbers`, `receipts/numbers/print`, `GET simple-proofs` verlangen `RightRead`. Die Oberfläche blendet nur aus (`RunPage` mit `NoAccessPage` ohne `may.confirm`, Jahreslauf-Knopf und Nachweis-/Zweitschrift-Aktionen nur mit `may.confirm`, `ProofSection reprint={may.confirm}`, Nummernliste mit `spenden.lesen`). Kein Backend geändert.
- Nachgetragene Anschriften (`web/spenden/src/pages/run.tsx`): nur in `useState` von `RunFlow` (`fields`, `manual`), nicht im Query-Cache, nicht in URL (`?year=` allein), kein `localStorage`/`sessionStorage`/Persister (grep), beim Verlassen bzw. Jahreswechsel (`key={year}`) verworfen. `runPreview` und `run` laufen über `api.*` direkt, nicht über `useQuery`; `missing[].name` bleibt im Seitenzustand. Leere Formulare werden übersprungen (`addressOf` → `null`), `manual` nur für Mitglieder aus `missing[]`, nie für `ready[]`. Eingaben mit `maxLength` und `validText`/`validCountry` geprüft, Server prüft erneut.
- Externe in `missing[]`: kein Formular, nur Link `/donor?id=<id>` (ID, kein Name in der URL).
- `useProofs`/`useNumbers` mit `gcTime: 0`; Antworttypen ohne Namen (`SimpleProof`: IDs, Tag, Prüfwert-Anfang; `NumberReceipt`: keine Spender, kein Widerrufsgrund). Spendernamen in der Nachweisliste kommen aus dem bestehenden `useNamedDonors` (gcTime 0, Mitgliedsnamen nur mit `spenden.verwalten`).
- Keine `console.*`-Ausgaben im Diff; Fehlertexte über eigene i18n-Codes, keine Servertexte.
- Druckfenster `web/ui/src/lib/printout.ts`: `window.open` vor dem `await`, blockiertes Popup wirft vor `load` (kein `RECEIPT_PRINTED`/`SIMPLE_PROOF_ISSUED` ohne Fenster), `opener = null`, Blob-URL wird widerrufen (geladen/geschlossen/30 s), Fehler schließt das Fenster. Verhalten identisch zur bisherigen spenden-Fassung; reiner Browsercode ohne Modulwissen. beitraege-Aufrufer reichen nur `{ blob }` durch; Tests in `web/ui` grün (7/7).
- `requestBlob` mit `GET`: kein Body, `credentials: 'same-origin'`, 401 startet Anmeldung; Pfadteile über `id()`/Zahlen, keine Injection. `X-Proof-Id` nur als ID gelesen.
- Restore-Dialog: Felder leer und `required`, Mindestwert weiter geprüft – verhindert unbeabsichtigte Bestätigung des vorgeschlagenen Werts.
- Lauf-Schleife: höchstens `MAX_RUN_CALLS` = 20 Aufrufe, „Anhalten“ und `stopped` beenden; `running`-Ref verhindert parallele Läufe; nach Unmount keine weiteren Aufrufe.
- Keine neuen Abhängigkeiten (keine Änderung an `package.json`/Lockfile).
- Tests: `web/spenden` vitest 366/366 grün, `web/ui` printout 7/7 grün.
- beitraege-Versionsbump/Pin wie vorgegeben nicht bewertet.

Urteil: OK
