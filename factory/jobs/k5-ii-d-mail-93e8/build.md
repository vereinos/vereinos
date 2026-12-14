## Runde 1
Status: FERTIG
Commits: 7ecda177 Scoped mandatory notices and K5-ii-c follow-ups (K5-ii-d)
Geändert:
- `core/internal/invitemail/invitemail.go` – `stillOpen` fail-closed (`checkRetry` = 30 s, Status bleibt, Takt-Slot verfällt); `next()` sammelt abgelaufene, nicht belegte Einträge, `Step` beendet sie außerhalb von `mu` als `revoked`; `capExpiry` begrenzt Backoff und `checkRetry` auf `ExpiresAt`.
- `core/internal/invitemail/invitemail_test.go` – AK 1 (`TestInviteOpenFailsClosed`, Fehler vor/nach dem Takt, aus `queued` und `retrying`), AK 2 (`TestExpiredDuringBackoff`, injizierte Uhr, `notBefore` nie nach `ExpiresAt`, genau ein `invite.mail`, Link leer).
- `core/internal/access/{access,scope}.go` (+Test) – Recht `core.mail.mandatory`, in `CoreRights`, `AdminRights`, `scopable`; nicht in `ScopedAdminRights`, kein `requires`.
- `core/internal/store/migrations/0051_mail_mandatory_scope.sql` – die drei Trigger aus 0047 neu mit `core.mail.mandatory`, gleiche Meldungen, keine Daten.
- `core/internal/store/scopedroles_test.go` – AK 4: `TestMigration0051ScopableMailMandatory` (vorher/nachher, Daten unverändert, `core.roles.read` weiter abgelehnt mit gleicher Meldung); `TestScopedRoleTriggerMessages` prüft die Liste in 0051 gegen `access.ScopableRights` und dass keine spätere Migration die Trigger anfasst.
- `core/internal/broadcast/broadcast.go` – `MandatoryAllowed(sc, msc, t)`, `Preview`/`Create`/`Targets` bekommen den Bereich von `core.mail.mandatory`; `NewRun.Basis` (1–120 Zeichen, eine Zeile, `fields.basis`), Pflicht im Fall (2); `basis` nur im Prüfeintrag; `Option.Mandatory`; `HasAccount`.
- `core/internal/broadcast/http.go` – `mandatoryScope` (AuthorizeScope wie in `memberInScope`, Fehler → leer), `targets` mit `mandatory` je Abteilung und oben; `create` nimmt `basis`; 403 nennt `core.mail.mandatory`; `GET …/objections/{id}` liefert `{objection, can_set, can_withdraw, has_account}`.
- `core/internal/broadcast/mandatory_test.go` – AK 5 (Tabellentest Regel inkl. Gruppe/club/außerhalb/nur ein Recht/ohne zweites Recht/ohne basis, Worker ohne Widerspruchsfilter, Prüfeintrag), AK 6 (Targets), ScopeAuthorizer-Fehler → 403, AK 3 (`can_set`/`can_withdraw`/`has_account`, auch Mitglied mit Konto im Bereich, Fehler der Schreibprüfung → false).
- übrige Go-Tests (`broadcast`, `modmail`, `roles`, `vos-core/broadcast_wiring_test.go`) – neue Signaturen und Antwortform; Verdrahtungstest mit echtem Autorisierer: Rolle mit `core.mail.mandatory` im Bereich → `departments`, Vorschau an die Abteilung 200, an `club` 403.
- `core/internal/records/records.go` – AK 11: Verarbeitungsverzeichnis nennt die Pflichtmitteilung im Bereich und die Grundlage.
- `web/app/src/lib/broadcast.ts` – `Targets.mandatory`, `TargetOption.mandatory`, `MAX_BASIS`, `basis` beim Senden, `getMemberObjection` mit `MemberObjection`.
- `web/app/src/pages/admin-broadcast.tsx` – Schalter nach `targets.mandatory`; bei `departments` nur markierte Abteilungen, keine Gruppen, kein „Alle Mitglieder“; Feld „Grundlage“ (Pflicht im Bereich, Platzhalter, Hilfe); Bestätigung mit Zahl der Abbestellten; eigener `forbidden`-Text; Assistent-Satz; Lauf-Knöpfe mit `wrapButtonClass`.
- `web/app/src/components/mail-objection.tsx`, `pages/member-edit.tsx` – richten sich nur nach `can_set`/`can_withdraw`; Bestätigung mit Satz zur vereinsweiten Wirkung und bei Konto zum Selbst-Aufheben; nach dem Abbestellen liest die Komponente die Felder neu.
- `web/app/src/components/module-dialogs.tsx`, `pages/admin-modules.tsx` – Hinweis `modules.remove.mail` (Info-Icon, `text-on-surface-variant`), Rechte aus dem installierten Manifest im Katalog (`previous.permissions`).
- `web/app/src/components/invite-dialog.tsx` – „in Kürze“ ohne oder mit vergangenem `retry_at`.
- `web/ui/src/components/select.tsx` (+Test) – `peer` am `<select>`, `peer-disabled:opacity-38` am Pfeil.
- `web/app/src/locales/{de,en}.json` – Rechtetexte, neue Rundmail-Texte, die fünf geänderten Texte, `confirmAccount`, `modules.remove.mail`.
- vitest: `admin-broadcast` (AK 7), `mail-objection` (AK 3, `editable: false` + `can_set`), `admin-modules-manage` (AK 8), `i18n.test` (AK 9), `role-edit` (AK 11), `member-access`/`admin-mail` (neue Texte).
- `web/e2e/flows/core/{rundmail,mitglieder,module-aktionen}.spec.ts` – neue Schritte (Pflichtmitteilung im Bereich, Grundlage, Bestätigung; neue Antwortform der Abbestellung mit Konto; Entfernen-Dialog mit Hinweis).
- Doku: `docs/e-mail.md`, `docs/rollen.md`, `docs/konzept-vereinsstruktur.md`, `docs/datenschutz/rundmail.md`, `docs/browserpruefung.md`, Hilfe `docs/hilfe/{de,en}/{rundmail,e-mail,rollen,module}.md`; „Später“ auf K5-ii-e.
Prüfungen: ./scripts/check – grün (nach `cd web && pnpm install --frozen-lockfile`). `./scripts/browsercheck --core --flow core/<x>` für rundmail, mitglieder, einladung, e-mail, module-aktionen – je Exit 0, `result: ok` (360 px/Desktop, hell/dunkel); nur die bekannten axe-Hinweise „color-contrast (ungeprüft)“ in Dialogen, keine Befunde.
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- Antwortform von `GET /api/v1/mail/objections/{id}` geändert: vorher `null | {since, source}`, jetzt immer ein Objekt `{objection, can_set, can_withdraw, has_account}`. Einziger Nutzer ist die Kern-Oberfläche (Modul-API nicht betroffen). `has_account` ist nicht in der Spec genannt, wird aber für den Bestätigungstext „Mitglied mit Konto“ gebraucht; es kommt nur mit `can_set` (wer im Bereich schreibt, erfuhr das bisher schon über `editable`).
- `Preview` verlangt keine `basis`, nur `Create` (die Grundlage wird erst in Schritt 2 eingegeben; die Vorschau zeigt nur Zahlen). Regel und 403 gelten für beide.
- Abteilung außerhalb des Bereichs bei `mandatory: true` gibt `403` (nicht `404`); die Prüfung läuft vor jedem Datenbankzugriff, verrät also nicht, ob die ID existiert.
- `mandatoryScope` wird nur gefragt, wenn `core.mail.broadcast` nicht vereinsweit gilt; `Targets` setzt `mandatory` bei Gruppen nicht (Gruppen nur vereinsweit, dort gilt `club`).
- Ablauf in `invitemail`: abgelaufene Einträge werden ohne `InviteOpen` beendet; `finish` mit `context.WithoutCancel`, damit der `invite.mail` auch beim Stopp geschrieben wird.
- Der Entfernen-Hinweis braucht den Modulkatalog (nur mit `core.modules.manage` geladen, was „Entfernen“ ohnehin verlangt); ohne Katalog fehlt der Hinweis still.
- Nicht geändert (außerhalb der Spec): Der Fuß der Pflichtmitteilung (`mail.broadcast.mandatoryFooter`) sagt weiter „nach der Satzung“, auch wenn die Grundlage eine Abteilungsordnung ist; Kandidat für K5-ii-e.
- Keine neue Abhängigkeit, kein Image-Sprung; `web/ui` nur zwei Klassen.

## Runde 2
Status: FERTIG
Commits: 082d5cd2 Name department rules in mandatory notices to a department
Geändert:
- `core/internal/broadcast/worker.go` – `ComposeMandatory` bekommt die Zielart; an eine Abteilung Fuß `mail.broadcast.mandatoryFooterDepartment(NoClub)`.
- `core/internal/i18n/locales/{de,en}.json` – die zwei neuen Fuß-Texte („nach Satzung oder Abteilungsordnung“ / „under the statutes or the department rules“).
- `core/internal/broadcast/delivery_test.go` – Tabellentest `TestMandatoryFooterByTarget` (club/group/department, mit und ohne Vereinsname, de/en); Golden-Test unverändert (Ziel `club`).
- `core/internal/broadcast/mandatory_test.go` – Worker-Test prüft den Abteilungs-Fuß in der echten Mail.
- `core/internal/invitemail/invitemail.go` – Kommentar an `next()`: abgelaufene Einträge nicht `busy`, weil `finish` idempotent ist.
- `web/app/src/pages/admin-broadcast.tsx` – Vorschau-Fuß je Zielart; Bestätigung bei Pflichtmitteilung an eine Abteilung mit `confirm.textMandatory` (nennt die Abteilung); Hinweis `mandatory.unavailable`, wenn die Person `core.mail.mandatory` hat, der Kern aber `mandatory: "none"` meldet.
- `web/app/src/lib/broadcast.ts` – Konstante `RIGHT_MAIL_MANDATORY`.
- `web/app/src/locales/{de,en}.json` – Schalter „Pflichtmitteilung“/„Mandatory notice“; `footer.mandatoryDepartment(NoClub)`, `confirm.textMandatory_*`, `mandatory.unavailable`; Assistent und `textHintMandatory` ohne „nach Satzung“ als Schaltername; `objection.hint` „nach Satzung oder Abteilungsordnung“; `confirmText` „auch für die Rundmails anderer Abteilungen“ (en: „including the club mail of other departments“).
- Tests: `admin-broadcast.test.tsx` (Schaltername, Abteilungs-Fuß in der Vorschau, Bestätigung mit Abteilung und vereinsweit, neuer Test für den Hinweis ohne passende Abteilung, englischer Schaltername), `mail-objection.test.tsx` (neuer Satz), `web/e2e/flows/core/rundmail.spec.ts` (Fuß und Abteilungsname in der Bestätigung).
- Doku: `docs/e-mail.md` (Fuß je Ziel mit Begründung, Bestätigung, Hinweis), `docs/datenschutz/rundmail.md`, `docs/browserpruefung.md`, `docs/rollen.md`, Hilfe `docs/hilfe/{de,en}/{rundmail,rollen}.md` (Schaltername, Überschrift „Pflichtmitteilung“, Fuß, Hinweis, „Rundmails anderer Abteilungen“).
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow core/rundmail` – Exit 0, 4/4 grün (360 px/Desktop, hell/dunkel), nur die bekannten axe-Hinweise „ungeprüft“ (2).
Review-Punkte:
- UX 1 [mittel] Fuß/Schalter: behoben. Die Wahl hängt an der **Zielart**, nicht am Weg des Rechts: an eine Abteilung immer „nach Satzung oder Abteilungsordnung“ (auch wenn jemand mit vereinsweitem Recht an eine Abteilung schreibt, denn auch dann kann die Pflicht aus der Abteilungsordnung kommen). An „Alle Mitglieder“ und an Gruppen bleibt „nach der Satzung“: Eine Abteilungsordnung gilt dort nicht, der Zusatz würde Empfänger verwirren. Die Grundlage steht wie vorgeschlagen nicht im Fuß. Schalter neutral „Pflichtmitteilung“.
- UX 2 [niedrig] Bestätigung nennt Zielabteilung: behoben (`confirm.textMandatory_*` mit `{{target}}`).
- UX 3 [niedrig] Leerzustand: behoben, mit einer Abweichung: Der Kern meldet `targets.mandatory = "none"`, wenn keine Abteilung beide Rechte hat; dann gibt es keinen Schalter und also keine leere Liste nach dem Einschalten. Stattdessen steht in Schritt 1 ein Satz (`broadcast.mandatory.unavailable`), wenn die eigenen Rechte `core.mail.mandatory` irgendwo enthalten (`grantsHaveSomewhere`). Keine API-Änderung nötig.
- UX 4 [niedrig] „auch für die Rundmails anderer Abteilungen“: behoben in Oberfläche, Hilfe und Doku (de; en entsprechend).
- Code 1 [niedrig] Kommentar an `invitemail.next()`: behoben.
- Code 4 [niedrig] Fuß „nach der Satzung“: mit UX 1 behoben.
- UI 1 [niedrig, optional] Hinweistext zur freiwilligen Grundlage: nicht geändert; die Beschriftung sagt schon „(freiwillig)“, ein zweites Mal im Hinweis wäre doppelt.
- Code 2, 3; UI 2–4: kein Handlungsbedarf laut Review.
Hinweise für Reviewer:
- `ComposeMandatory` hat jetzt die Signatur `(lang, club, kind, subject, text)`; einziger Aufrufer ist der Worker.
- Der Golden-Test (`testdata/mandatory-*.golden.eml`) bleibt unverändert, weil er das Ziel `club` nimmt.
- Der Hinweis ohne passende Abteilung stützt sich auf `GET /api/v1/me/rights`; er ist nur Text, der Kern entscheidet weiter allein über `targets.mandatory`.
