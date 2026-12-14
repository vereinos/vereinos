## Runde 1
Status: FERTIG
Commits:
- fcc272d4 core: tell scoped writers what they may edit, mark scoped writes
- c1bca1ad web: let department leaders add and edit members in their scope

Geändert:
- `core/internal/members/scope.go`: `mayChange` wird zu `changeable(ctx, Querier, …)` (auch lesend nutzbar), neue `Editable` (gleiche Prüfung, ohne Grund), `markScope` (`scope=department`) und `AddressFromScope` (liest über `audit.Log.List` mit Ziel `member` den jüngsten `member.create`/`member.update` mit `email` in `fields`, blättert seitenweise).
- `core/internal/members/members.go`: `CreateIn`/`UpdateIn` markieren Einträge bei Bereich ≠ All; `CreateSelf` nie.
- `core/internal/members/http.go`: `GET /members/{id}` liefert `editable` nur, wenn `core.members.write` nur im Bereich gilt (fragt dafür zusätzlich `AuthorizeScope(MembersWrite)`).
- `core/internal/auth/{auth,invitemail,http_accounts}.go`: Callback `SetAddressFromScope`, Feld `address_from_scope` in `GET …/invites/mail` (ohne Adresse/Akteur).
- `core/cmd/vos-core/main.go`: verdrahtet `membersSvc.AddressFromScope`.
- Go-Tests: `scoped_ui_wiring_test.go` (AK 1, 2 durch die Handler), `members/scope_test.go` (`TestAddressFromScope` mit voller Seite, Frist = kein Eintrag), `auth/invitemail_test.go` (Feld, Callback, Fehler → 500), `members/http_test.go` (GET eines Mitglieds fragt zusätzlich `members.write`).
- `web/app/src/app.tsx`: Route `/mitglieder/neu` mit `RequireRight anyOf=[members.write] somewhere`.
- `pages/members.tsx`: Knopf „Mitglied anlegen“ mit `hasRightSomewhere(write)`; `useMembersWriteScope`.
- `pages/member-new.tsx`: Abteilung im selben `POST`; im Bereich „Abteilung (Pflicht)“ nach dem Namen, nur Schreibbereich, bei einer vorausgewählt, ohne `next-number`; Feldfehler am Feld; HelpLink. `departmentFailed`/zweite Anfrage entfernt.
- `components/member-form.tsx`: Props `departments` (Platzierung + Fehler) und `validate`; `FieldErrors` kennt `departmentId`/`feeTypeId`.
- `pages/member-edit.tsx`: Form + Zugehörigkeiten bei `editable`, sonst Leseansicht mit Satz ohne Grund und HelpLink; 403-Texte; `editable` bleibt nach `PATCH` erhalten.
- `components/member-departments.tsx`: Schreibrecht über `grantsHaveSomewhere`, `readOnly`-Prop, Hinzufügen nur im Schreibbereich; `SelectField`/`DepartmentFields` mit Fehlern.
- `components/account-roles.tsx`, `components/invite-dialog.tsx`, `lib/accounts.ts`, `lib/members.ts`, `lib/grants-context.tsx`: neuer Text statt `writeLater`; Hinweis + Schalter aus bei `address_from_scope`; `editable`/`addressFromScope` parsen.
- Locales de/en: neue Texte, `writeLater` und `departments.member.notice.newFailed` entfernt.
- Tests vitest: neu `pages/members-scoped-write.test.tsx` (AK 3, 4, 6, 7 inkl. Anfrage-Liste), angepasst `member-departments.test.tsx` (AK 5), `account-roles-scoped.test.tsx` (AK 8, de+en), `invite-dialog.test.tsx` + `member-access.test.tsx` (AK 9).
- Doku: `docs/hilfe/{de,en}/abteilungen.md` `#abteilungsleitung`, `docs/hilfe/{de,en}/rollen.md` (veralteter Satz „Ändern kann sie noch nichts“), `docs/rollen.md` (Schritt 3, Oberfläche 4-iv), `docs/mitglieder.md`, `docs/e-mail.md`, `docs/datenschutz/pruefprotokoll.md` (Markierung), `docs/browserpruefung.md`.
- e2e: `leadRole` hat read+write; `abteilungsleitung.spec.ts` und `einladung.spec.ts` erweitert.

Prüfungen:
- `./scripts/check` – grün (app 2339 Tests, ohne `--testTimeout`-Anpassung nötig).
- `./scripts/browsercheck --core --flow core/abteilungsleitung` – grün (4/4).
- `./scripts/browsercheck --core --flow core/einladung` – grün (4/4).
- Volles `--core`: 139/140; einmal rot `core/gaeste-modul` desktop-hell (Konsole: 401 auf `/api/v1/club/wizard` beim Sitzungswechsel), einzeln wiederholt grün – unabhängig von diesem Job.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung e2e:** Anlegen und Ändern als Abteilungsleitung beantwortet `page.route` (`POST /members`, `PATCH`), und „nicht änderbar“ ist ein gespieltes `editable:false` für Anna (die echte Einrichtung hat kein Tennis). Grund: echte neue Mitglieder in „Fußball / Jugend“ ändern Zählungen anderer Abläufe (`core/mitglieder` zählt alle Mitglieder, `core/gruppen` die Regel-Vorschau „1 Mitglied“). Das echte `editable:true` für Anna kommt vom Kern. Die echte Prüfung von `editable`/Markierung liegt in den Go-Tests.
- `GET /members/{id}` fragt jetzt zwei Rechte ab (read, dann write-Scope); bei fehlendem write fehlt das Feld (`ErrForbidden` → kein Feld).
- `AddressFromScope` sieht nur `member.create`/`member.update`; Import schreibt mit `Create`/`Update` vereinsweit, also ohne Markierung.
- Club-weite Lesende mit Schreiben nur im Bereich bekommen die eingeschränkte Mitgliedsseite (ohne Gruppen usw.); bewusst einfach gehalten.
- 403-Satz im Bereich unterscheidet nur `core.members.birthdate` (aus `rights` der Antwort), sonst nie einen Grund.
