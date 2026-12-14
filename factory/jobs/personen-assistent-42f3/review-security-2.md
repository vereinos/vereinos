# Security-Review Runde 2
## Befunde
Keine.

## Ohne Befund geprüft
- GET `/api/v1/accounts/invites/mail` ohne `member_id` (`http_accounts.go` inviteMail):
  - `rightFor` verlangt für den Pfad weiterhin `core.accounts.invite`. Die Prüfung läuft auf dem Server vor dem Mux.
  - Eine leere `member_id` ist erlaubt, jeder andere Wert muss eine UUID sein (sonst 400).
  - Ohne `member_id` wird `AddressFromScope` nicht aufgerufen (`address_from_scope` bleibt `false`), und `invitemail.Mailer.InviteMailStatus` kehrt nach `mailboxReady` zurück, ohne `EmailOf` aufzurufen. Es wird also keine Adresse gelesen.
  - Die Antwort enthält nur, ob das Vereinspostfach bereit ist. Das konnte dieselbe Rolle schon vorher mit einer beliebigen `member_id` erfahren. Über Personen oder Adressen verrät die Antwort nichts.
  - Tests in `auth/invitemail_test.go` und `invitemail/invitemail_test.go` belegen, dass weder `AddressFromScope` noch der Mailer mit einem Mitglied abgefragt wird.
- `ListInvites` mit `openInviteRoles`:
  - Eine einzige Abfrage mit Platzhalter liefert die Rollen.
  - Sie filtert wie die Einladungsliste auf `expires_at > now`, Rollen abgelaufener Einladungen kommen also nicht hinzu.
- E-Mail-Adresse der neuen Person (`pages/person-wizard.tsx`):
  - Sie liegt nur im React-State `email`. `PersonDraft` hat kein Feld dafür, und `writeDraft` schreibt ausdrücklich nur die Felder von `PersonDraft`. Damit landet die Adresse weder in `sessionStorage` noch in der URL.
  - Das Eingabefeld hat `autoComplete="off"` und `maxLength=254`.
  - Im Wizard, in `lib/members.ts` und `lib/api.ts` gibt es keine `console`-Ausgabe.
  - Die Adresse geht nur bei `access === 'mail'` über `memberDetails` an `createMember`. Der Kern prüft sie dort mit dem Feldrecht und dem Bereich der anfragenden Person, die Regex im Client fängt nur offensichtliche Tippfehler ab. Wählt jemand danach doch „Link“ oder „kein Zugang“, wird die Adresse nicht gespeichert.
  - Fehlerpfade:
    - Ein Feldfehler `email` vom Kern führt zurück zu Schritt 4. Der Fehlertext enthält nur den Code, nicht die Adresse.
    - Nach „Später“ oder einem Neuladen ist die Adresse weg. Die Prüfung fordert sie dann erneut an (`checkEmail` in `submit`), statt die Einladung ohne Adresse zu versenden.
    - Ist das Mitglied schon angelegt (`memberId` im Entwurf) und wird erneut versucht, legt der Wizard kein zweites Mitglied an. Die Postfach-Prüfung läuft dann wieder mit `member_id`.
  - Mail-Missbrauch: Eine Einladung an eine frei gewählte Adresse war auch vorher möglich, über „Mitglied anlegen“ und danach „Einladen“ mit denselben Rechten. Es gelten weiter die Sendegrenzen des Kerns (`InviteRetryAfter`).
- Entwurf bei neuer Anmeldung (`lib/auth-context.tsx`):
  - `clearPersonDraft()` läuft jetzt in `refresh()` beim Wechsel auf „angemeldet“, im selben Zweig wie `clearLater`/`forgetTransport`. Das gilt auch, wenn die Sitzung abgelaufen ist oder anderswo widerrufen wurde.
  - Ein Neuladen mit gültiger Sitzung läuft über `load()` im Effekt, nicht über `refresh`. Der Entwurf der eigenen Sitzung bleibt also erhalten.
  - Damit ist Befund 1 aus Runde 1 erledigt.
- `TestExternalInviteWithRoles` (`auth/external_test.go`):
  - Fall „granted“: Das Einlösen über einen externen Anbieter vergibt die Rolle in derselben Transaktion. Einladung und `invite_roles` sind danach verbraucht.
  - Fall „rights changed“: Die Weiterleitung geht auf `codeInviteRightsChanged`. Es entstehen keine Sitzung, kein Konto, keine `external_identities`- oder `role_assignments`-Zeile, und Einladung und Rollen bleiben bestehen.
  - Damit ist Befund 2 aus Runde 1 erledigt.
  - Lauf: `go test ./core/internal/auth/ ./core/internal/invitemail/` grün, `vitest src/pages/person-wizard.test.tsx` mit 30 Tests grün.
- Keine neuen Abhängigkeiten, keine Änderungen an Headern, Containern oder Modulgrenzen.

Urteil: OK
