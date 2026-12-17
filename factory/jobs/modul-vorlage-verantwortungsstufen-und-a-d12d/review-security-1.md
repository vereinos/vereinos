# Security-Review Runde 1
## Befunde
1. [niedrig] templates/module/Dockerfile:1 – Die Vorlage hat keine `.dockerignore` (anders als `modules/*/Dockerfile.dockerignore`). `COPY` holt zwar nur `go.mod`, `go.sum` und `cmd/`, das endgültige Image (`scratch`) enthält also nichts davon, aber in einer Kopie gehen `.git`, lokale `.env` oder ein Test-Datenordner mit `first-seen.json` als Build-Kontext an den Docker-Daemon bzw. an entfernte Builder. Wer die Vorlage kopiert und `COPY . .` daraus macht, hätte sie im Bau-Stage. → Eine Allowlist `templates/module/.dockerignore` (`*`, `!go.mod`, `!go.sum`, `!cmd`, `**/*_test.go`) beilegen und im README unter „Warum die Vorlage so ist“ einen Satz dazu.

## Ohne Befund geprüft
- Zugriff: Jeder Pfad unter `/vos` und `/vos/` geht zuerst durch `vosauth.VerifyCall` (iss, aud, htm, roher `vos_path`, Zeit), sonst `vosauth.Reject`; Methoden- und Pfadprüfung erst danach, unbekannte `/vos/*`-Pfade ergeben nach der Prüfung 404. Schlüssel nur aus dem JWKS über `VOS_CORE_URL`, nicht aus dem Token. `conformtest.Run` mit `Raw` (ohne und mit gefälschtem Token) läuft grün (`go -C templates/module test ./...`, `vet` sauber).
- IDOR: Export liefert nur die Daten des einen Subjects, keine fremden Kennungen; `subject` genau einmal, nicht leer, höchstens 256 Zeichen.
- Löschung: synchron, idempotent, byteweise gleiche Antwort für bekannte, unbekannte und wiederholte Subjects, `retained: []`; Fehler `500 internal` ohne Interna.
- Logs: abgelehnte Aufrufe nur mit `r.URL.Path` (ohne Query, Token, Grund); Fehlerlogs bei Erase/Health enthalten nur Dateipfade, keine Subjects; `/vos/records` mit Zweck, Rechtsgrundlage, ereignisabhängiger Löschfrist (`retention_days: null` plus Text), v2-Felder vollständig.
- Datei-Store: atomar (CreateTemp 0600 + Sync + Rename) im Datenordner, fester Dateiname, keine Pfadbildung aus Eingaben; `Remember` ist im Programm nicht erreichbar, also kein unbegrenztes Wachstum über Anfragen.
- HTTP: Read-/Header-/Write-/Idle-Zeitlimits, `MaxHeaderBytes` 16 KiB, kein Body gelesen; Antworten mit `nosniff`, `no-store`, Fehler nur als Code (vos-error.v1); Graceful Shutdown unter 10 s.
- Modulgrenze: eigenes `go.mod`, nur SDK; `packaging/template_test.go` erzwingt Standardbibliothek + `vereinos.org/vereinos/sdk/...` und schließt `templates/`/`beispiel` aus Katalog, Pins, `unreleased-modules` und `scripts/release` aus (Tests grün). Kein Docker-/Host-Zugriff.
- Manifest: `permissions: []`, `egress: false`, kleine `resources`. Abweichung `ingress` (Port 8080, Pfad `/`) vertretbar: nötig für Kern-Aufrufe und den Rückweg zum JWKS; `/vos` sperrt der Kern-Proxy von außen, alles andere beantwortet die Vorlage mit 404. Abweichung `"database": "sqlite"` vertretbar: nur so bekommt das Modul ein gesichertes Volume im schreibgeschützten Container; im README begründet. Fester Port `:8080` ohne Bedenken.
- Dockerfile: Bau-Image per Digest gepinnt (durch `TestImagesPinned` mit neuem Muster `templates/*/Dockerfile*` erzwungen), statisches Binary (`CGO_ENABLED=0`, `-trimpath`), Laufzeit `scratch` als 65532:65532, `/data` 65532 gehörig; Testcode (`vosauthtest`) wird nicht gelinkt.
- Geheimnisse: keine Schlüssel im Code; Testschlüssel nur zur Laufzeit in Tests erzeugt.
- Lieferkette: keine neue Abhängigkeit; README-Empfehlung `go get …/sdk@main` entspricht `sdk/pflicht-endpunkte.md`, `go.sum` fixiert danach die Version.
- Doku/Changelog: Sicherheitseinträge ohne Ausnutzungsdetails und ohne Personen; `SECURITY.md` nur Zyklus-Text. Abweichung „Nachträglich prüfen“ beim Merge statt im Worktree in Ordnung, sofern `merge-job` `SECURITY.md` als Maintainer-Datei erfasst.
- `scripts/check`/`scripts/ci`: nur zusätzliche Aufrufe ohne Eingaben von außen.

Urteil: OK
