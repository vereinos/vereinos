# Code-Review Runde 1
Prüfungen: ./scripts/check – grün; `go test -count=1 ./core/internal/invitemail/ ./core/internal/auth/ ./core/cmd/vos-core/` – grün
## Befunde
1. [niedrig] core/internal/invitemail/invitemail.go (InviteMailStatus) – Vorab-Abfrage meldet bei unlesbarem Postfachpasswort `not_configured`, Versand `password_missing`; in build.md begründet, vertretbar → keine Änderung nötig.
2. [niedrig] core/internal/auth/http_accounts.go (createInvite) – Der Versand läuft synchron in der Anfrage (bis zum Zeitlimit von mail.Send; UI wartet 45 s). Akzeptabel, da Warteschlange ausdrücklich nicht im Umfang → ggf. in K5-ii asynchron.
3. [niedrig] Browser-Volllauf: `core/backup` flackert (axe/Timeout), vom Diff nicht berührt (laut build.md `git diff main` leer) → separat beobachten.

Geprüft: Versand strikt nach Commit; Adresse nur aus `members.EmailOf`, nie aus der Anfrage; Rechte (`rightFor` für GET invites/mail = AccountsInvite); Antwort ohne Adresse; Prüfprotokoll `invite.mail` nur mit Einladungs-ID und `result`; Logs nur mit Code; Kopfzeilen-Schutz (`oneLine`); Ratenbegrenzung 30/Konto, 100 gesamt, speicherbegrenzt (fail closed); keine Migration, keine neue Abhängigkeit, keine Paketabhängigkeit von auth auf members. Alle Akzeptanzkriterien 1–12 durch Tests bzw. Browserablauf abgedeckt; Abweichungen sind begründet.
Urteil: OK
