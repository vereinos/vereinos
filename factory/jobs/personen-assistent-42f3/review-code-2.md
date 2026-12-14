# Code-Review Runde 2
Prüfungen: ./scripts/check – grün (Exit 0, "all checks passed"). E2E-Specs nur statisch gelesen, nicht ausgeführt.

## Befunde
1. [niedrig] web/e2e/flows/core/*.spec.ts – Die drei Specs bleiben ungelaufen. Alle verwendeten Schlüssel und Selektoren gibt es (`personWizard.skipped.noInvite`, `progress`, `check.submitPlain`, `done.toPerson`, `access.choose`, `access.none`, `data-step-skipped`, `data-summary-row`). Der Orchestrator sollte sie zusammen mit `./scripts/browsercheck --core` (AK 15) nachholen.

## Prüfung gegen Runde 1
- Befund 1 (hoch): behoben. `abteilungsleitung.spec.ts` geht durch den Assistenten und behält AK 14: Pflichtabteilung mit `aria-invalid`, nur Abteilungen des Bereichs, beide übersprungenen Schritte mit Grund, "Einrichten" ohne Passkey, Fertig-Ansicht, "Zur Personenseite". `personenseite.spec.ts` und `person-einrichten.spec.ts` sind auf Radio und neue Meldung angepasst. `grep members.new` findet in `web/app`, `core` und `docs` nur noch Cache-Dateien unter `node_modules/.vitest-cache`.
- Befund 2: behoben. Die Texte liegen jetzt unter `personWizard.where.*`.
- Befund 3: behoben (`docs/rollen.md` verweist auf `person-wizard.tsx`).
- Befund 4: behoben. `openInviteRoles` lädt alle Funktionen mit einer Abfrage und filtert nach `expires_at > now`, wie `ListInvites`. Einladungen ohne Funktionen bekommen `[]`.
- Befund 5: behoben, die Kommentare sind neu umbrochen.

## Kernänderung invites/mail ohne member_id
- Handler: Ohne `member_id` wird nur das Postfach geprüft, `AddressFromScope` wird nicht aufgerufen. Eine ungültige ID liefert weiter 400.
- `invitemail.InviteMailStatus`: Bei `memberID == ""` kommt die Postfach-Antwort zurück, bevor eine Adresse gelesen wird. Es entsteht keine Adressabfrage und kein Datenleck. Die Antwort enthält nie die Adresse.
- Tests: Der auth-Test prüft den Body, dass keine Scope-Abfrage läuft und dass der Mailer mit "" gefragt wird. Der invitemail-Test deckt "mailbox only" und "not configured" ab. Der alte 400-Test für das fehlende `member_id` wurde zu Recht entfernt.
- Doku: `docs/e-mail.md` und der Schnittstellenkommentar sind nachgezogen.

Die UI-Änderungen (Radio, Hinweis, Fokus, Alert, Entwurf nach neuer Anmeldung verwerfen) sind laut Build durch Tests belegt, und vitest läuft in `./scripts/check` grün.

Urteil: OK
