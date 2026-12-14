## Runde 1
Status: FERTIG
Commits:
- c143a935e Core: role holders and member departments for the people list
- 6cddbfca8 Merge members and accounts into one people list

Geändert:
- `core/internal/roles/groups.go`, `http.go`, `http_test.go`: `GET /api/v1/roles?holders=1` liefert neben den Rollen alle Halter (direkt, über Gruppe als `origins`) und die Bereichszuweisungen in drei Lesevorgängen; `holders` ≠ `1` oder zusammen mit `principal` → 400; 403 ohne `core.roles.read` über die bestehende Prüfung; Test `TestAPIRoleHolders`.
- `core/internal/members/members.go`, `http.go`, `include_test.go`: `?include=departments` (einziger erlaubter Wert, sonst 400) mit einer Abfrage je Seite über `SetDepartmentsOf`; im Bereich nur Abteilungen des Bereichs.
- `core/internal/departments/memberships.go` (+Test), `core/cmd/vos-core/departments_wiring.go`: `DepartmentsOfMembers` (eine Abfrage, heute gültige Zugehörigkeiten) und Verdrahtung ohne Import members→departments.
- `web/app/src/lib/people.ts` (+`people.test.ts`): reine Funktionen für Zeilen (Zugang, Funktionen), Suche (ohne Groß/Klein, ohne Akzente, jedes Wort in Vor-/Nachname), Abteilungsmenge mit Unterabteilungen, kombinierte Filter.
- `web/app/src/pages/people.tsx` (ersetzt `pages/members.tsx`), `components/people-tabs.tsx`, `components/structure-tabs.tsx` (gemeinsames `SectionTabs`), `components/destinations.ts`: ein Ziel „Personen“ mit Reitern „Personen“/„Weitere Zugänge“; Liste mit Suche, Filtern in der URL (`abteilung`, `unter`, `gruppe`, `status`, `funktion`, `zugang`), Chips, „Filter (n)“-Knopf unter 600 px.
- `web/app/src/pages/accounts.tsx`: „Weitere Zugänge“ nur mit Gästen und Zugängen ohne Person, Link zur Liste; Einladungsliste und Mitgliedernamen entfernt.
- `web/app/src/lib/members.ts`, `lib/roles.ts`, `lib/groups.ts`, `lib/help.ts`: `MEMBERS_PATH` = `/verwaltung/personen`, `include=departments`, `listHolders`, URL-Parameter `gruppe`, Hilfeseite `personen`.
- `web/app/src/app.tsx`: Umleitung `/verwaltung/mitglieder/*` → `/verwaltung/personen/*` (replace, mit Suche und Anker).
- `pages/roles.tsx`, `components/role-scoped.tsx`, `components/module-install-finish.tsx`, `pages/club-wizard.tsx`, `pages/home.tsx`: Links auf die Personen (Startseite: `?zugang=gesperrt`).
- `locales/de.json`, `en.json`: neue Texte `people.list/search/filter`, `nav.people/otherAccess`, `accounts.list.*`; nicht mehr genutzte `members.list.*`, `nav.members/accounts` und Einladungstexte der Kontenseite entfernt.
- `docs/hilfe/{de,en}/personen.md` neu; Hilfeseiten personenseite, gaeste, rollen, am-computer, gruppen, abteilungen, finanzen-einrichten angepasst; `docs/hilfe/hilfe_test.go` erwartet `personen`.
- `docs/mitglieder.md`, `docs/rollen.md`, `docs/browserpruefung.md`: API-Zeilen, neue Pfade und Abläufe.
- Tests: `pages/people.test.tsx` (aus `members.test.tsx`), Anpassungen in navigation, admin-area, members-scoped, accounts, account-roles, role-origins, person-access, member-departments, member-groups und weiteren Dateien mit alten Pfaden/Texten.
- E2E: `mitglieder.spec.ts` → `personen.spec.ts` (alte Adresse, Chips, Suche, Abteilungs- und Zugangsfilter, Klick zur Person); `abteilungsleitung.spec.ts` vergibt/entzieht die Bereichsrolle jetzt auf der Personenseite von Clara und prüft den Chip in der Liste; `rollen-gruppen.spec.ts` prüft die Herkunft auf der Personenseite; `personenseite.spec.ts` kommt über die Liste; `einrichtung`, `gruppen`, `einladung`, `modul-rollen`, `src/core.ts`, `src/allow.test.ts` angepasst (6 Ziele, `?gruppe=`, neue Pfade/Schlüssel).

Prüfungen:
- `./scripts/check` nicht selbst ausgeführt (Auftrag: Maschine ausgelastet, macht der Orchestrator).
- Gezielt grün: `go test ./core/internal/roles/ ./core/internal/members/ ./core/internal/departments/ ./docs/hilfe/`, `gofmt -l core docs` leer, `pnpm vitest run` in `web/app` (2844 Tests), `pnpm --filter app typecheck`, `pnpm --filter e2e typecheck`, `pnpm --filter e2e unit`, `scripts/i18ncheck`.
- E2E und `./scripts/browsercheck --core` (AK 12, 13) hier nicht ausführbar; Specs sind geschrieben und typgeprüft.

Review-Punkte: – (Runde 1)

Abweichungen von der Spec:
- AK 10 (Entscheidung des Orchestrators): Auf „Weitere Zugänge“ bleibt „Funktion vergeben“/„entziehen“ für Zugänge **ohne** Person erhalten (z. B. der erste Administrationszugang aus der Einrichtung), mit denselben Dialogen und Regeln (frische Bestätigung, Eskalationsschutz, Handy-Sperre). Zugänge mit Person erscheinen dort nicht; ein Hinweis mit Link führt zur Liste der Personen. Die Löschdialog-Texte „kann neu eingeladen werden“ / „erst nach einer Neuaufnahme“ betreffen nur Zugänge mit Person und sind deshalb jetzt in `person-access.test.tsx` geprüft.
- AK 4: `?holders=1` liefert die Rollen gleich mit, deshalb gibt es keine eigene Anfrage `GET /api/v1/roles`; beim Laden gehen 6 Anfragen raus (Mitgliederseite(n), departments, groups, accounts, invites, holders). Der Gruppenfilter fragt nur, solange er gesetzt ist, `members?group=` zusätzlich.
- URL-Parameter der Gruppe heißt in der Oberfläche `gruppe` (wie `abteilung`); das alte `?group=` wird weiter gelesen. Abteilungs- und Gruppenfilter schließen sich nicht mehr aus, sondern wirken zusammen; der Abteilungsfilter läuft im Browser über `include=departments`.
- Startseiten-Hinweis „letzte Administration“ führt wie in der Spec auf `?zugang=gesperrt`.

Hinweise für Reviewer:
- `pages/accounts.tsx` behält alle Zugänge im Zustand und filtert nur die Anzeige, damit die Prüfung „einzige aktive Administration“ beim Sperren weiter alle Zugänge kennt.
- Ohne `core.accounts.read` gibt es weder Zugangs- noch Funktions-Chips (Halter sind Zugänge); ohne `core.roles.read` keine Funktions-Chips und keine Anfrage `?holders=1`. Fehler optionaler Teile zeigen nichts an, die Liste bleibt nutzbar.
- `GroupHolders` fragt einmal je an Rollen gebundener Gruppe, nicht je Person; die Zahl der Abfragen wächst nicht mit der Zahl der Personen.
- Im Bereich (Abteilungsleitung) liefert `include=departments` nur Abteilungen des Bereichs; die Liste zeigt keine Zugangs-/Funktionsdaten.
- E2E `abteilungsleitung.spec.ts` vergibt die Bereichsrolle jetzt auf der Personenseite; Bildschirmfoto-Namen „Rolle · Abteilung an der Person“ und „Person mit Herkunft“ sind neu.

## Runde 2
Status: FERTIG
Commits: 38319c2fb People list: review fixes (notice link, live region, texts)
Geändert:
- `web/app/src/pages/home.tsx` (+Test): Hinweis „letzte Administration“ führt über `noticeTarget` auf `?funktion=admin&status=all` (Liste unterstützt beide Parameter; Test in `people.test.tsx` zeigt eine ausgetretene Person mit Administration); nur bei ausschließlich gelöschten Mitgliedern (keine Person mehr) auf die ungefilterte Liste.
- `web/app/src/pages/people.tsx` (+Test): Live-Region der Trefferzahl immer vorhanden (`role="status"`, leer bis geladen, `empty:sr-only`); Häkchen im Statusfilter auch unter 600 px; `wrap-anywhere` an der zweiten Zeile; Filter unter 600 px offen, wenn die URL schon Filter setzt; `i18n.language` aus dem Lade-Effekt (rohe Abteilungen im Zustand, Baum im `useMemo`); Abteilungsnamen als Map; `MembersNotice`/`useMembersScope`/`useMembersWriteScope` → `PeopleNotice`/`usePeopleScope`/`usePeopleWriteScope` (auch in `member-new.tsx`, `member-edit.tsx`, `member-erase-section.tsx`); `toggleActive` ein Schlüssel mit `{{n}}` statt identischer Pluralformen (Zahl in Klammern, keine Pluralbeugung nötig).
- `web/app/src/pages/accounts.tsx` (+Test): „Weitere Zugänge“ nennt die Zahl offener Einladungen ohne Namen; mit `core.members.read` Link auf `?zugang=eingeladen`, sonst Hinweis, dass Ansehen/Widerrufen „Mitglieder lesen“ braucht.
- `locales/de.json`, `en.json`: Funktionsvergabe überall „auf der Seite einer Person“ / „Verwaltung → Personen“ statt „bei den Zugängen“/„→ Zugänge“/„unter Mitglieder“; `accounts.access.intro` und `accounts.list.noMember` mit „Person“; freundlicher Leertext; Gäste-Hinweis „Personen → Weitere Zugänge“; neue Texte `accounts.list.openInvites*`.
- Hilfe `personen.md` (de/en): Einleitung „alle Personen des Vereins, auf Wunsch auch die ausgetretenen“; Abschnitt „Weitere Zugänge“ korrigiert (Funktionen dort nur für Zugänge ohne Person, sonst Personenseite; Einladungen nur als Zahl, Widerruf über Filter); Filter per Link aufgeklappt. `finanzen-vier-augen`, `finanzen-einrichten`, `module`, `rollen` (de/en): Ort der Funktionsvergabe auf Personen umgestellt.
- `docs/rollen.md`: Beispiel Abteilungsleitung auf Personenseite/„Verwaltung → Personen“; neuer Absatz: Einladungen widerrufen braucht in der Oberfläche `core.members.read`.
- Tests mit geänderten Texten angepasst: `guests.test.tsx`, `admin-inbox.test.tsx`, `roles.test.tsx`, `accounts.test.tsx`.
Prüfungen: kein volles `./scripts/check` (Auftrag). Gezielt grün: `pnpm vitest run` in `web/app` (117 Dateien, 2852 Tests), `pnpm --filter app typecheck`, `pnpm --filter e2e typecheck`, `go test ./docs/...` (vocabulary, hilfe; personen.md je 39 Zeilen), `go run ./scripts/i18ncheck …` Exit 0.
Review-Punkte:
- Code 1 (mittel) / Security 1 (niedrig), Startseiten-Link: behoben, Spec-Abweichung: statt `?zugang=gesperrt` jetzt `?funktion=admin&status=all` (der betroffene Zugang ist noch aktiv, die Person meist ausgetreten), bei nur gelöschten Mitgliedern die ungefilterte Liste.
- Code 2, 3, 4: behoben.
- Security 2: behoben mit namenloser Zahl auf „Weitere Zugänge“ und Absatz in `docs/rollen.md`.
- UI 1, 2, 3, 5: behoben. UI 6: war schon so (Navigation führt auf den ersten erlaubten Abschnitt, `navigation.test.tsx` „with only core.accounts.read it leads to Weitere Zugänge“). UI 4 (optional, Chip-Gruppe benennen): nicht übernommen, Reviewer stuft es als vertretbar ein.
- UX 1–5, 7, 8, 9: behoben (9 über die Einladungszahl auf „Weitere Zugänge“). UX 6 („Kein Zugang“): belassen, Reviewer nennt es vertretbar; Option entspricht dem Chip.
Hinweise für Reviewer:
- Zwei `role="status"`-Bereiche während des Ladens (Ladetext und leere Trefferzahl); die Trefferzahl ist bewusst ab dem ersten Rendern da.
- `accounts.tsx` fragt jetzt `GET /api/v1/accounts/invites` nur für die Zahl; Fehler davon blendet die Zeile aus, die Seite bleibt.
- E2E und `./scripts/browsercheck --core` hier nicht ausgeführt.

## Runde 3
Status: FERTIG
Commits: d566290af People list: point help and hints to the new way
Geändert:
- `docs/hilfe/{de,en}/abteilungen.md`: Weg „Mitglieder → Mitglied anlegen“ / „Members → Add member“ → „Verwaltung → Personen → Person einrichten“ / „Administration → People → Set up a person“ (Knopftext `people.list.add`); Z. 15 „Bei ‚Mitglied anlegen‘“ → „Bei **Person einrichten**“.
- `docs/hilfe/{de,en}/mitglieder-angaben.md`: „Bei **Mitglied anlegen**“ → „Bei **Person einrichten**“ (beim grep gefunden).
- `docs/hilfe/{de,en}/personen.md`: Z. 5 „legt eine neue Person an, als Mitglied des Vereins“ (erklärt, warum das Recht „Mitglieder ändern“ heißt); „Zugänge ohne Mitglied“ → „ohne Person“.
- `web/app/src/locales/{de,en}.json`: `accounts.list.rolesOnPersonPage` „Funktionen vergibst du auf der Seite der Person.“; `accounts.access.intro` nennt den Ort („danach hier auf dieser Seite“).
- `web/app/src/pages/accounts.test.tsx`: erwarteter Text angepasst.
Prüfungen: kein volles `./scripts/check` (Auftrag). Gezielt grün: vitest `web/app` (117 Dateien, 2852 Tests), `typecheck` app, `go test ./docs/... ./scripts/i18ncheck/...`, `go run ./scripts/i18ncheck …` Exit 0.
Review-Punkte:
- UX 1: Satz zur Funktionsvergabe für Zugänge ohne Person bewusst belassen (Entscheidung des Orchestrators, Aussperr-Schutz); nur „ohne Mitglied“ → „ohne Person“.
- UX 2, 3, 4, 5: behoben.
Hinweise für Reviewer:
- Überschrift des Formulars (`members.new.title`) heißt weiter „Mitglied anlegen“; der Knopf dorthin heißt „Person einrichten“. Umbenennen gehört zum Assistenten in W2.
- Unverändert, weil kein Weg: `en/gruppen.md` „Add member“ (Knopf auf der Gruppenseite), `de/module.md` „Zugänge ohne Mitglied“, Entwicklerdoku `docs/mitglieder.md`/`docs/abteilungen.md`.
