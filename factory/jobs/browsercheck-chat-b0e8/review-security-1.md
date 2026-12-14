# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Testkern bleibt Testwerkzeug: Der Diff berührt weder `packaging/` noch `scripts/release`. Der bestehende Test `packaging/packaging_test.go:304-327` schlägt fehl, sobald eine Paket- oder Release-Datei `vos-testcore` nennt.
- Lockerung leerer Rechte (`core/cmd/vos-testcore/testcore.go` in `New`): Sie greift nur bei `len(m.Provides.Rights) == 0`. Hat ein Manifest Rechte, bleibt mindestens eins Pflicht, und jedes angegebene Recht muss weiter in `provides.rights` stehen. Fremde Rechte beim Chat werden abgelehnt (`TestNewChecksRights`), das Imkerei-Manifest scheitert mit leeren Rechten (`TestRunEmptyRights`).
- Attrappen `POST /api/v1/module/notifications` und `/counters` (`discard`): Basic-Auth über das bestehende `clientOK` (Client-ID und Secret, beide mit `subtle.ConstantTimeCompare`), sonst `401` mit `WWW-Authenticate`. Es werden höchstens 64 KiB gelesen und verworfen. Die Antwort `202` hat keinen Body, nichts wird gespeichert oder geloggt. Andere Methoden bekommen vom Mux `405`. Dazu kommen die Zeitlimits des Servers (ReadHeader/Read/Write/Idle in `main.go:110-113`). Getestet sind richtiges, falsches und fehlendes Secret, ein fremder Client und ein großer Body.
- `probe -members-optional`: Gesetzt wird es nur im Zweig `chat)` von `scripts/browsercheck`, `probe_args` ist sonst leer, die Imkerei bleibt unverändert. Ein abgelehnter Abruf des Verzeichnisses (`membersRefused`) ergibt weiter Exit 3, auch mit dem Flag. Ein unbekanntes Argument ergibt Exit 3 (`TestProbeCmdArgs`). Das ungequotete `$probe_args` nimmt nur feste Werte an, eine Injection ist nicht möglich.
- `--module` kommt nur über die Whitelist im `case`, Unbekanntes führt zu `wrong`. `--module chat --break-secret` wird vor jedem Docker-Aufruf abgelehnt und ist dokumentiert.
- Härtung des Modul-Containers unverändert: `--user 65532:65532`, `--read-only`, `--cap-drop ALL`, `no-new-privileges`, pids-, Speicher- und CPU-Limits. Das Modul läuft weiter im Netz des Testkerns, und der Testkern lauscht nur auf 127.0.0.1.
- Modulgrenzen: Der Chat bleibt unverändert und spricht nur über `VOS_CORE_URL`. Es gibt keinen Docker- oder Host-Zugriff für das Modul.
- Geheimnisse: Das Secret kommt weiter aus der Datei. In den neuen e2e-Dateien stehen keine Schlüssel, Passwörter oder Tokens.
- DSGVO: nur erfundene Testpersonen. Der Nachrichtentext nennt nur Ablauf und Projekt. Die Attrappen loggen keine Subjects.
- Lieferkette: keine neuen Abhängigkeiten (Go nur `io` aus der Standardbibliothek, im Runner nur zusätzliche Locale-Dateien über Dockerfile und dockerignore).
- `go test ./core/cmd/vos-testcore/` grün.

Urteil: OK
