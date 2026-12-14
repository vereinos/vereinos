## Runde 1
Status: FERTIG
Commits: 05c8ce3 Show and give roles for one department in the UI
Geändert:
- `core/internal/roles/me.go` – `/me/rights` bekommt `scoped` (nur scopable Rechte, die nicht in `rights` stehen; Fehler bei `Scope` → Feld fehlt, geloggt ohne IDs).
- `core/internal/roles/http.go` – Rollen-JSON mit `scopable` (nie admin/eingebaut), `?principal=` mit `scoped: [{role, department}]` (immer da, `[]` ohne), Fehler-JSON mit optionalem `message` für `not_scopable`.
- `core/internal/roles/scoped.go` – `NotScopableError` (Is `ErrNotScopable`) mit Rollenname und laienverständlicher `Message()`.
- `core/cmd/vos/roles.go`, `main_test.go` – CLI-Text nennt die Rolle.
- `core/internal/roles/scoped_http_test.go` – Go-Tests AC 1, 2, 9 (inkl. Austritt, Sperre, Gast, Admin, Scope-Fehler fail-closed, 403 ohne roles.read).
- `web/app/src/lib/roles.ts` (+Test) – `Grants.scoped`, `hasRightSomewhere`, `scopeOf`, `assignScoped`, `unassignScoped`, `scopedOf`, `scopedOfRole`, `Role.scopable`.
- `web/app/src/lib/admin.ts` – `SCOPED_ADMIN_RIGHTS`, `hasAnyRightSomewhere`, `mayAdminister` (Verwaltung öffnet auch mit Mitglieder-Lesen im Bereich).
- `components/destinations.ts`, `navigation.tsx`, `require-right.tsx`, `export-access.tsx`, `settings-menu.tsx`, `app.tsx` – Ziel/Route „Mitglieder“ mit `somewhere`; Übersicht und Menüpunkt „Verwaltung“ über `mayAdminister`; `/mitglieder/neu` bleibt vereinsweit.
- `components/account-roles.tsx` (+`account-roles-scoped.test.tsx`) – Wahl „Für den ganzen Verein“ / „Nur für eine Abteilung (mit Unterabteilungen)“ mit Abteilungsauswahl, Hinweis, HelpLink; Einträge „<Rolle> · <Abteilung>“ getrennt, Entziehen mit Rückfrage; Fehlertexte; ohne lesbare Abteilungen keine Wahl, „Abteilung (nicht sichtbar)“. X-Knopf `shrink-0` (Ziel < 48 px bei langen Namen).
- `components/role-scoped.tsx`, `pages/role-edit.tsx`, `components/role-editor.tsx` (+`role-edit-scoped.test.tsx`) – Abschnitt „Für Abteilungen vergeben“ (nur lesend, Link zu den Konten), Erklärsatz bei nicht scopable Rolle, Text für `fields.rights=not_scopable`.
- `pages/members.tsx`, `pages/member-edit.tsx`, `lib/members.ts`, `lib/departments.ts` (+`members-scoped.test.tsx`) – Liste mit Hinweis „Du siehst die Mitglieder von: …“, ohne Status-/Gruppenfilter und „Neues Mitglied“, Anfragen mit `status=active`; Mitgliedsseite nur lesend (Angaben als Text, Zugehörigkeiten ohne Schreibknöpfe), Gruppen/Austritt/Zugang/Zustellung/Auskunft/Löschung werden nicht geladen.
- `lib/club-wizard-context.tsx` – fragt `GET /club/wizard` nur noch mit `core.club.write` (oder unbekannten Rechten); bisher bekam jedes Konto ohne das Recht dort ein 403 in der Konsole, das fiel im neuen Browserablauf auf.
- `locales/de.json`, `en.json` – alle neuen Texte.
- `docs/rollen.md` – `scoped`, `scopable`, `message`, Beispiel „Abteilungsleitung Fußball in drei Schritten“, Erklärung `403 forbidden` beim Vergeben mit Bereich, Oberfläche 4-ii; „Schreiben … kommt mit 4-iii“.
- `docs/hilfe/de|en/rollen.md` – Abschnitt `#abteilung` „Rolle nur für eine Abteilung“.
- `web/e2e/flows/core/abteilungsleitung.spec.ts`, `flows/core/setup.ts`, `src/core.ts`, `docs/browserpruefung.md` – neuer Ablauf; die Einrichtung legt je Projekt eine Rolle `leitung-<projekt>` an und gibt Clara Probe ein Konto (Sitzung in `/tmp/vos-e2e-core/lead-session.json`).
Prüfungen: ./scripts/check – grün (vitest app 2283, `# skipped 0`). `./scripts/browsercheck --core --flow core/abteilungsleitung` Exit 0, `core/mitglieder` Exit 0, `core/rollen` Exit 0 (alle vier Projekte).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- `rights` in `/me/rights` bleibt vereinsweit; nur `hasRightSomewhere`/`hasAnyRightSomewhere` lesen `scoped`, und zwar nur an: Ziel/Route Mitglieder (Liste und Seite), Übersicht der Verwaltung, Menüpunkt „Verwaltung“. Abteilungsseite, Export, Postfach-Zustellung, Import bleiben bei `hasRight`.
- Die Kachel „Verwaltung“ im App-Raster der oberen Leiste kommt vom Kern (`topbar.admin` prüft `HasRight` je `access.AdminRights`) und erscheint für eine reine Abteilungsleitung weiterhin nicht; erreichbar ist die Verwaltung über das Profilmenü. Bewusst nicht angefasst (Kern-Rechteprüfung, fail-closed); Kandidat für eine Folge.
- Konten-Seite lädt `GET /roles/{id}/scoped` nur für scopable Rollen und `GET /departments` nur, wenn es eine gibt (403 → null); die Zahl der Anfragen ohne scopable Rolle bleibt wie bisher.
- Die Einrichtung des Browserchecks gibt jetzt Clara Probe ein Konto und legt vier Rollen `leitung-<projekt>` an; kein bestehender Ablauf zählt Konten oder Rollen (mitglieder und rollen grün).
- Keine Migration, keine neue Abhängigkeit. Bereiche von K5-ii (`access/scope.go`, Rundmail) und V1 (`departments/http.go`) nicht berührt; `lib/departments.ts` bekommt nur einen optionalen Parameter `status` an `memberIdsIn`.

## Runde 2
Status: FERTIG
Commits: d22fcb8 Merge branch 'main' into factory/vereinsstruktur-4ii-oberflaeche-ead7 (konfliktfrei); b09f997 Show the Verwaltung tile to department leads, rework hints
Geändert:
- `core/internal/access/access.go` (+Test) – `ScopedAdminRights()` = `core.members.read`; Test: Teilmenge von `AdminRights` und scopable, gleich `SCOPED_ADMIN_RIGHTS` in `web/app/src/lib/admin.ts` (bestehender Abgleichtest tabellengetrieben erweitert).
- `core/internal/topbar/topbar.go` (+`admin_test.go`) – optionales Interface `Scoper`; `admin()` zeigt die Kachel „Verwaltung“ auch, wenn `Scope` für ein Recht aus `ScopedAdminRights` Abteilungen liefert. Fehler bei `Scope` → keine Kachel, Antwort trotzdem 200, Log ohne IDs (fail-closed, nur Anzeige). Go-Test `TestAdminEntryScoped`: Bereich → Kachel; nur `core.members.write` im Bereich, kein Bereich, `Scope`-Fehler, Rights ohne `Scoper` → keine; keine Rechte/Abteilungs-IDs in der Antwort; Vertrag topbar.v1.
- `core/cmd/vos-core/main.go` – Compile-Zusicherung `var _ topbar.Scoper = c.roles`, damit die Typprüfung im Handler nicht still ins Leere läuft.
- `sdk/contracts/topbar.v1.json`, `sdk/topbar.md` – Beschreibung von `admin` nennt den Fall Abteilungsleitung (additiv, kein neues Feld).
- `web/e2e/flows/core/abteilungsleitung.spec.ts` – die Leitung startet auf `/` und klickt App-Raster → „Verwaltung“ → Navigation „Mitglieder“ statt `goto`.
- `web/app/src/pages/home.tsx` (+Test) – Schreibtisch fragt `GET /accounts/notices` nur mit `core.accounts.read` (oder unbekannten Rechten), wie in Runde 1 beim Vereins-Assistenten. Grund: der echte Weg beginnt auf dem Schreibtisch, dort bekam jedes Konto ohne das Recht ein 403 in der Konsole (fiel im Browserablauf auf).
- `web/app/src/lib/roles.ts` – `scopeRuleText(t)`: die eine Erklärung `roles.scopeRule` mit den Rechtenamen aus `roles.rightShort` (wie im Rollen-Editor).
- `components/account-roles.tsx`, `components/role-scoped.tsx`, `components/role-editor.tsx`, `pages/role-edit.tsx` – `notScopable` (Konten), `clubOnly` (Editor) und `editor.error.notScopable` sagen nur noch ihren Anlass und hängen `roles.scopeRule` an; Dialog zeigt bei Rollen mit `core.members.write` und „Nur für eine Abteilung“ den Hinweis `roles.assign.writeLater`; `departmentHint` nennt den Weg „Apps → Verwaltung → Mitglieder“.
- `pages/members.tsx` – Hinweis „Du siehst die Mitglieder von …“ nennt höchstens drei Abteilungen + „N weitere“ (bei genau vier alle vier, nie „1 weitere“).
- `locales/de.json`, `en.json` – `roles.scopeRule`, `roles.assign.writeLater`, `members.scope.more_*`, gekürzte Texte.
- `docs/hilfe/de|en/rollen.md`, `docs/rollen.md` – Weg „Apps → Verwaltung → Mitglieder“ in je einem Satz; `docs/rollen.md` beschreibt die Kachel-Regel (`ScopedAdminRights`, fail-closed) und den Schreib-Hinweis im Dialog.
- Tests: `account-roles-scoped.test.tsx` (Weg im Hinweis, Schreib-Hinweis nur bei Rolle mit Schreibrecht, `notScopable` + Regel), `role-edit-scoped.test.tsx` (gleiche Regel im Editor und beim Speicherfehler), `members-scoped.test.tsx` (4 bzw. 5 Abteilungen), `home.test.tsx`.
Prüfungen: ./scripts/check – grün (vitest app 2292, `# skipped 0`). `./scripts/browsercheck --core --flow core/abteilungsleitung` Exit 0 (4/4), `core/mitglieder` Exit 0 (4/4), `core/rollen` Exit 0 (4/4).
Review-Punkte:
- UX 1 (mittel, Weg zur Mitgliederliste) – behoben: Kachel im Kern, e2e klickt den echten Weg, Hilfe de/en + docs + Dialoghinweis nennen den Weg.
- UX 2 (dreifache Erklärung, Rechtenamen) – behoben: ein Schlüssel `roles.scopeRule`, Rechtenamen aus `roles.rightShort` (dieselben wie im Editor).
- UX 3 (lange Abteilungsliste) – behoben (3 + „N weitere“; vollständig steht sie im Abteilungsfilter daneben).
- UX 4 (Schreib-Hinweis im Dialog) – behoben.
- Code 1, 3, 4 – kein Handlungsbedarf laut Review. Code 2 (`message` nur Englisch) – steht bereits in `docs/rollen.md` (Fehlertabelle: „Englisch, für `vos` und Skripte“).
- UI 1, 3 – kein Handlungsbedarf. UI 2 (axe ungeprüft) – geprüft: `color-contrast` „incomplete“ auf `.gap-4 > .text-body-medium` (axe kann den Hintergrund nicht bestimmen), nur Hinweis, kein Befund.
- Security: keine Befunde; die dort als Folge genannte Kachellücke ist jetzt geschlossen, weiterhin nur Anzeige.
Hinweise für Reviewer:
- Die Kachel ist nur Wegweiser: `admin` in `/api/v1/topbar` sagt einem Modul jetzt auch bei einer Abteilungsleitung „hat Verwaltungszugang“ – dieselbe Ein-Bit-Information wie bisher, keine Rechte, keine Abteilungen. Jede Seite/API der Verwaltung prüft weiter selbst.
- `Scoper` ist optional (Typprüfung), damit Test-Fakes und `vos-testcore` unverändert bleiben; im echten Kern sichert die Compile-Zusicherung die Verdrahtung.
- `home.tsx` ändert Verhalten für alle Konten ohne `core.accounts.read`: keine Anfrage mehr statt 403 (Hinweise sieht ohnehin nur, wer Konten lesen darf).
