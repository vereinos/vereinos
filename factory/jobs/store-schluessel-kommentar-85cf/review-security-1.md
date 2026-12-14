# Security-Review Runde 1
## Befunde
Keine.
## Ohne Befund geprüft
- Zugriff: `addPublisher` unverändert hinter `core.modules.manage` mit Passkey-Bestätigung; der Diff ändert nur die Schlüsselprüfung, keine Route und kein Recht.
- Eingaben, Kern (`core/internal/modules/publishers.go:262`): `\r`/`\n` werden weiter vor `strings.Fields` abgelehnt, auch mitten im Kommentar (Tests `newline in comment`, `carriage return in comment`, auch im Handler mit `400 invalid_key`). An den Supervisor geht nur `f[0] + " " + f[1]`. `f[0]` ist fest `ssh-ed25519`, `f[1]` ist gültiges Base64 aus einem geparsten ed25519-Schlüssel. Andere Unicode-Leerzeichen im Kommentar (z. B. U+0085, U+2028) landen nur im verworfenen Kommentar, eine zweite `allowed_signers`-Zeile ist damit nicht möglich. Die Kommentarlänge begrenzt weiter `maxPublisherBody` (4 KiB).
- Vertrauensgrenze Supervisor: `publisherKeySigner` (`core/internal/supervisor/publisher_store.go:68`) ist unverändert und nimmt weiter nur genau `ssh-ed25519 <base64>`.
- Oberfläche (`web/app/src/lib/publishers.ts`, `keyBlob`): gleiche Regel wie im Kern, lehnt `\r`/`\n` ab. Das ist nur Komfort, maßgeblich ist die Prüfung im Kern.
- DSGVO: `*in.Key` wird nach `publisherKey` nirgends mehr benutzt. Der Kommentar (kann Name oder Mailadresse enthalten) wird nicht gespeichert, nicht ins Prüfprotokoll oder Log geschrieben und nicht an den Supervisor geschickt. Der Test prüft, dass der Supervisor-Stub den Schlüssel ohne Kommentar erhält.
- Geheimnisse, Lieferkette, Härtung: keine neuen Abhängigkeiten, keine Schlüssel im Code (Testschlüssel werden zur Laufzeit erzeugt), Fehlermeldungen unverändert (`invalid_key`), keine Änderung an Containern oder Headern.
- Doku (`docs/supervisor-schnittstelle.md`, `docs/installation.md`, `docs/module-anbieten.md`): beschreibt den Rückbau, keine sicherheitsrelevante Aussage falsch.
- Tests: `go test ./core/internal/modules/ -run 'TestPublisherKey|TestAddPublisherAPI'` grün.
Urteil: OK
