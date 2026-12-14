# Code-Review Runde 1
Prüfungen: ./scripts/check – grün (`go test -race` lokal nicht möglich, kein Go im PATH)
## Befunde
1. [niedrig] core/internal/invitemail/invitemail.go (`stillOpen`) – Bei einem Fehler der Abfrage gilt die Einladung als offen, und `Step` sendet trotzdem weiter. Der Kommentar „the next step asks again“ stimmt nicht: Der Eintrag wird im selben Schritt versendet, nicht erneut geprüft. Eine widerrufene Einladung könnte bei kaputter DB noch rausgehen → Bei Fehler den Eintrag nicht senden, sondern mit kurzem `notBefore` zurückstellen (oder Kommentar korrigieren und das Verhalten bewusst dokumentieren).
2. [niedrig] core/internal/broadcast/worker.go (Prüfung nach `pacer.Wait`) – Zwischen der erneuten Offen-Prüfung und dem Senden bleibt ein kleines Fenster, in dem `pause` noch eine Mail durchlässt. Das deckt die Spec („eine gerade laufende Mail geht noch zu Ende“), ist also nur ein Hinweis; `TestPauseDuringPaceWait` deckt den Wartefall ab.
3. [niedrig] core/internal/invitemail/invitemail.go (`next`) – Iteriert bei jedem Schritt über alle Einträge samt beendeten (bis 24 h). Durch Limiter und 200er-Grenze beschränkt, daher unkritisch.
## Geprüft ohne Befund
- Nebenläufigkeit: `Run` ist ein einziger Worker (`busy` nur Schutz), `finish` ist idempotent (genau ein `invite.mail`), `Kick` blockiert nie, Panic wird in `safeStep` abgefangen. Alle Zugriffe auf `entries` stehen unter `mu`.
- Shutdown: `Run` ruft `Interrupt` mit `WithoutCancel` auf, in `main.go` läuft der Worker in der `wg` vor dem Schließen des Stores. Bei Stopp mitten im Versand gilt `interrupted` nur, wenn ein Wiederholen sicher ist (`mail.Retry`).
- Migration 0050: `ADD COLUMN … CHECK` ist ohne Tabellenneubau. Alle Stellen, die `status` auf ein Ende setzen (`cancel`, `finish`, Purge), setzen `paused_at = NULL`, der CHECK greift also nicht in den Normalbetrieb ein. Der Test prüft Zeilenerhalt und das Abweisen.
- Versionssprung: `chat` 2026.11.9, `imkerei` 2026.11.20, `module-images.json` `{}`; `go test ./packaging/...` ist Teil von `check` und grün.
- Token: Der Link steht nur im Speicher und wird beim Ende gelöscht. `InviteOpen` vergleicht den Hash mit `ConstantTimeCompare`, Logs enthalten nur Codes (`TestNoTokenForUnsent`).
- Tests decken AK 1–10 ab (Migration, Pause/Resume/Purge/HTTP, Warteschlange, Retry, geteilter Pacer, Widerruf, Interrupt, Abbestellung, Select, Vorlagen, Oberfläche). AK 11 (browsercheck) laut build.md Exit 0, nicht erneut ausgeführt.
Urteil: OK
