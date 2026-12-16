## Runde 1
Status: FERTIG
Commits:
- 9712c51c2 Keep printout poll working after test teardown
- 0f8ffcf0d Fix random TestLoginNext failure on secrets spelling evil

Geändert:
- `web/ui/src/lib/printout.ts` – `openPrintout` hält `window` einmal je Aufruf (`const host = window`) und nutzt es für `open`, `setInterval`, `clearInterval`; das Intervall schlug den globalen `window` bei jedem Tick neu nach und warf nach dem Abbau der Testumgebung `ReferenceError` in Zeile 53. Im Browser ist `host` dasselbe Objekt, das Verhalten bleibt gleich.
- `web/ui/src/lib/printout.test.ts` – neuer Test „the poll ends cleanly when the global window is gone meanwhile“: entfernt `window` während der Poll läuft und prüft, dass die URL widerrufen und der Timer beendet ist. Vor der Änderung rot (`Cannot read properties of undefined (reading 'clearInterval')` in printout.ts:53), danach grün – deterministisch über Fake-Timer.
- `modules/spenden/internal/session/oidc_test.go` – die Prüfung in `login()` suchte „next“/„evil“ im rohen Query der Anmeldeanfrage und traf ab und zu die zufälligen state/nonce/code_challenge. Neu `onlySignInParams`: feste Parameter nach Wert, zufällige nach Form eines Geheimnisses (43 Zeichen base64url), sonst nichts, jeder Parameter genau einmal. Eigener Tabellentest `TestOnlySignInParams` (Geheimnis mit „evil“/„next“ ok; `next`-Parameter, Ziel in state, Ziel in redirect_uri, doppelter Parameter abgelehnt).

Alle Nutzer des Helfers geprüft: spenden (issue/proof/print-dialog, run, mine, numbers), beitraege (report, mandate, collection-new, collect), finanzen (overview, count, audit) importieren alle `openPrintout` aus `@vereinos/ui/lib/printout`; eigene Kopien gibt es nicht. `beitraege`/`finanzen` `lib/files.ts` nutzen `window.setTimeout(…, 0)`, deren Callback greift nicht auf `window` zu – unkritisch.

Prüfungen: `./scripts/check` – grün. `pnpm test` in web/ dreimal hintereinander grün. `go test -count=20 ./modules/spenden/internal/session/` grün.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer: Die Fehlerursache wurde im Helfer behoben statt in den einzelnen Modultests (dort laufen Polls von Fake-Fenstern weiter bis zu 30 s, enden jetzt aber sauber). Der Kommentar in `openPrintout` erklärt, warum `window` gehalten wird. Im Go-Test bleibt die Log-Prüfung auf „next“/„evil“ in `TestLoginNext` unverändert: auf dem Erfolgsweg wird nichts geloggt, sie kann also nicht zufällig anschlagen.
