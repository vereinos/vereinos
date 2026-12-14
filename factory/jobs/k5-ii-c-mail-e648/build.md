## Runde 1
Status: FERTIG
Commits: efeb0914 mail: background invite mail, pause runs, admin objections, Select
Geändert:
- `core/internal/store/migrations/0050_mail_pause.sql` (+ `store/mailpause_test.go`) – `paused_at` per `ADD COLUMN` mit `CHECK (paused_at IS NULL OR status IN ('queued','sending'))`. **Annahme geprüft:** SQLite (modernc 1.61) nimmt den CHECK beim `ADD COLUMN` an, auch mit Verweis auf `status`. Er wird gegen die vorhandenen Zeilen geprüft, und der Test zeigt, dass ein beendeter Lauf mit `paused_at` abgewiesen wird. Der Ausweg über eine Prüfung im Code war deshalb nicht nötig.
- `core/internal/broadcast/broadcast.go`, `worker.go`, `http.go` – Anhalten/Fortsetzen mit den Rechten von `cancel` (`openRunOf`). Der Worker übergeht angehaltene Läufe und prüft nach dem Warten auf den Takt erneut. `cancel`/`finish` setzen `paused_at` auf NULL. Angehaltene Läufe zählen zu „3 wartende“. `Purge` bricht Läufe nach 30 Tagen Pause als `system/mail.broadcast` ab. `paused_at` steht in der Liste. Neu sind `WithdrawAdmin` (`ErrNotAdminSource` → `409 not_admin_source`) sowie `PUT`/`DELETE /api/v1/mail/objections/{member_id}` über den gemeinsamen Helfer `memberInScope`.
- `core/internal/broadcast/pause_test.go`, `adminobjection_test.go` – AK 2, 3 und 6.
- `core/internal/auth/invitemail.go`, `http_accounts.go` (+ Tests) – Die Schnittstelle `InviteMailer` hat jetzt `QueueInvite`/`InviteMailState` statt `SendInvite`. `MailInvite` schreibt `invite.mail` nur bei einem sofortigen Ergebnis. `RecordInviteMail` und `InviteOpen` (gleicher `token_hash`, offen, nicht abgelaufen) sind für den Worker da. Neu ist `GET …/invites/{id}/mail`. `rightFor` verlangt dafür `core.accounts.invite`.
- `core/internal/invitemail/invitemail.go` (+ Tests) – Warteschlange nur im Speicher: höchstens 200 Einträge, darüber `rate_limited` mit mindestens 60 s Retry-After. Dazu der Worker `Run`/`Step` mit gemeinsamem `mail.Pacer` und `Retry`/`Backoff`/`HoldFor`. Er prüft vor jedem Versuch und nach dem Warten auf den Takt, ob die Einladung noch offen ist. Am Ende entfernt er den Link aus dem Speicher, der Status bleibt 24 h. Beim Stopp setzt `Interrupt` den Status `interrupted`.
- `core/cmd/vos-core/main.go`, `invitemail_wiring_test.go` – Der Pacer entsteht vor dem Mailer, der Worker läuft in `run` (wg, vor dem Schließen des Stores).
- `core/internal/records/records.go` – Verarbeitungsverzeichnis: Pause und 30-Tage-Frist, Einladungs-Mail nur im Speicher, Weg `admin`.
- `modules/chat/module.json` 2026.11.9, `modules/imkerei/module.json` 2026.11.20, `modules/imkerei/internal/api/mcptool_test.go`, `packaging/module-images.json` (jetzt `{}`) – `web/ui` ist Bau-Eingabe der beiden Module.
- `web/ui/src/components/select.tsx` (+ Test) und `web/app` (Umstellung admin-mail/admin-ai/admin-broadcast, `lib/mail-presets.ts`, Vorlagen-Select, Einladungsdialog mit Abfrage alle 3 s/2 min, Anhalten/Fortsetzen samt Kennzeichen und Assistentenpunkt, Abbestellen/Aufheben in `mail-objection.tsx`/`member-edit.tsx`, i18n de/en, `select-pages.test.ts`), Abläufe `web/e2e/flows/core/{einladung,rundmail,e-mail,mitglieder}.spec.ts`.
- Doku: `docs/e-mail.md` (Einladung im Hintergrund, Status-API, Abschnitte `#anhalten` und `#abbestellung-verwaltung`, Vorlagen, Prüfeinträge, „Später“ → K5-ii-d), `docs/datenschutz/rundmail.md`, `docs/datenschutz/e-mail.md`, `docs/rollen.md`, `docs/hilfe/{de,en}/{e-mail,rundmail}.md`, `docs/browserpruefung.md`.

Prüfungen:
- `./scripts/check` – grün (gofmt, vet, Tests, fuzz, Manifeste, i18n, shellcheck, web).
- `./scripts/browsercheck --core --flow core/{einladung,rundmail,e-mail,mitglieder}` – alle vier Exit 0.
- `./scripts/browsercheck --module chat` und `--module imkerei` – beide Exit 0.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Absturz:** Nach einem Absturz fehlen wartende Einladungs-Mails samt `invite.mail`-Eintrag. Das ist gewollt und dokumentiert, weil das Token nie gespeichert wird.
- **Stopp während eines Versands:**
  - Ist ein erneuter Versuch sicher, bekommt die Mail `interrupted`.
  - Kann der Server die Mail schon angenommen haben, bekommt sie wie bei der Rundmail den Fehlercode.
- **Status `retrying`:** Während der nächste Versuch schon läuft, meldet `InviteMailState` weiter `retrying` mit dem (vergangenen) `retry_at`.
- **Pacer-Takt bei Abbruch:** Ein Lauf, der während des Wartens auf den Takt angehalten wurde, verbraucht diesen Takt-Slot, ohne zu senden. Dasselbe gilt für eine Einladung, die in dieser Zeit widerrufen wurde.
- **Abbestellen durch Abteilungsleitungen (Oberfläche):** Die Oberfläche zeigt „Abbestellen“ nur bei `member.editable === true`, also bei Mitgliedern ohne Konto. Der Kern nimmt es nach `InScope` für jedes Mitglied mit Zugehörigkeit im Bereich an. Die Lücke ist dokumentiert und unter „Später“ für K5-ii-d vermerkt.
- **`DELETE` ohne Widerspruch:** `DELETE /api/v1/mail/objections/{id}` antwortet ohne Widerspruch mit `204` (idempotent, ohne Prüfeintrag).
- **Pause-Test:** AK 5 („mit Rundmail zusammen“) prüft der Test `TestSharedPacer` mit einem `Take` desselben Pacers als Rundmail-Mail. Ein gemeinsamer Test beider Services wäre nur über Paketgrenzen möglich.
- **Geänderter Test:** `admin-mail.test.tsx` prüfte früher, dass „Relay“ nirgends steht. Jetzt nimmt er das Vorlagen-Select aus, weil die Spec die Vorlage „Eigener Server/Relay“ verlangt.

## Merge mit main
Status: FERTIG
Commits: 6e21493f Merge branch 'main' into factory/k5-ii-c-mail-e648
Konflikt: `docs/browserpruefung.md`, Zeilen `core/mitglieder`, `core/einladung`, `core/rundmail`. Main (Kleinkram Kalender/4-ii/4-iv, B1b Beiträge) hat nur im Hinweis von `core/einladung` den Satz „Du findest sie in den Angaben des Mitglieds.“ ergänzt (passt zu `de.json`). Die erweiterten Beschreibungen dieses Jobs bleiben erhalten (Abfrage alle 3 s, Abbestellung der Verwaltung, angehaltener Lauf), dazu kommt der Satz aus main.
Testfehler `TestPauseAndResume` (`core/internal/broadcast/pause_test.go`): Das war ein echter Fehler im Test, keine Last-Flakiness. Beide Läufe entstanden zur selben Sekunde der stehenden Fake-Uhr. `created_at` hat Sekundengenauigkeit (RFC3339), und `Step` sortiert nach `created_at, id`. Damit hing die Reihenfolge an den zufälligen IDs. Nachgewiesen: Mit dem alten Test scheiterten 20 von 40 Läufen (`-count=40`). Die Lösung: Der Test stellt die Uhr zwischen den beiden Läufen eine Sekunde vor. Danach liefen 200 von 200 (`-count=200`) und das ganze Paket 50-mal (`-count=50`) grün. Im Produktivcode ändert sich nichts, denn bei gleicher Sekunde ist die Reihenfolge zweier Läufe fachlich egal.
Prüfungen:
- `./scripts/check` – grün.
- `./scripts/browsercheck --core --flow core/{einladung,rundmail,e-mail,mitglieder}` – alle vier mit Exit 0, Berichte in `.cache/browsercheck/merge-*`.
