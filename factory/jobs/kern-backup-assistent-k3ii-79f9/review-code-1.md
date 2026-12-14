# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (all checks passed); go test -count=1 für offsite, backupstatus, vos-core, packaging – grün
## Befunde
1. [niedrig] core/internal/offsite/request.go:159 – Stirbt der Kern zwischen CreateTemp und Link, bleibt `.request.json.*` im Laufzeitordner (tmpfs, 0600, wird beim Neustart des Dienstes geleert; enthält dann das Passwort bis dahin) → beim nächsten WriteRequest verwaiste `.request.json.*` älter als 60 s entfernen, oder in der Doku erwähnen.
2. [niedrig] core/internal/backupstatus/offsite.go:373 – `time.AfterFunc` je Anfrage hält den Handler bis zum Ablauf am Leben; bei Tests/Shutdown harmlos, aber nicht abbrechbar → akzeptabel, nur zur Kenntnis.
3. [niedrig] build.md – Abweichungen (link(2) statt O_EXCL, `-` bei ReadWritePaths, Struct-Signatur von InstallRequest, 422/409 not_configured) sind begründet und sachgerecht; keine Beanstandung.

Spec-Abgleich: AK 1–8 durch Tests abgedeckt (SSRF-Control nach DNS, Rate-Limit, Reauth/Terminal, 409-Codes, not_taken mit gestellter Uhr, install-request Tabellentest, Passwortfreiheit, Packaging-Test). Der root-Dienst nutzt os.Root, Lstat+SameFile, Eigentümerprüfung, entfernt die Anfrage in jedem Fall, schreibt result.json mit id. Nebenläufigkeit (Mutex, Prüfung unter Sperre) in Ordnung. AK 9–11 laut build.md per vitest/browsercheck belegt; AK 12 nur auf der VM prüfbar (dokumentiert).

Urteil: OK
