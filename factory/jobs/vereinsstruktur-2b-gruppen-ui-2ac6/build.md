# Build: Vereinsstruktur Teil 2b – Gruppen-Oberfläche

## Runde 1
Status: FERTIG
Commits: 4958ce4 groups: UI for groups, rule preview and member filter
Geändert:
- `core/internal/groups/groups.go`: `Service.Preview` (Prüfung wie `Create` über `checkRuleShape` + `checkRule`, Auswertung mit `membersOf` wie `MembersOf`, schreibt und protokolliert nichts); `Service.MemberIDs` für den Filter; `checkRule` nimmt jetzt `departments.Querier` statt `*sql.Tx`, damit die Vorschau ohne Schreib-Transaktion prüft.
- `core/internal/groups/http.go`: Route `POST /api/v1/groups/preview` → `{count}`; das Recht `groups.write` prüft `ServeHTTP` schon vor dem Lesen des Body.
- `core/internal/groups/*_test.go`: Vorschau = `len(MembersOf)` für alle Fälle aus 2a-AK 3 (in `TestRuleMembers`), Validierungstabelle Vorschau vs. `Create` mit Nachweis „keine Zeile in groups/group_rules/audit_log“, API-Test mit Body-Stolperdraht (403 ohne Lesen).
- `core/internal/members/{members,http}.go`: `GroupFilter`, `ErrUnknownGroup`, `SetGroupFilter`, `ListOptions.Group`; `?group=` braucht zusätzlich `groups.read` (403 mit `rights`), `invalid`/`unknown`/`conflict` (mit `department`), nie 500.
- `core/internal/members/groups_test.go`, `departments_test.go`, `http_test.go`: Filter- und API-Tabellen; der Import-Test prüft jetzt auch, dass `members` nicht von `groups` abhängt (AK 5).
- `core/cmd/vos-core/groups_wiring.go`, `main.go`: `newGroups` setzt den Gruppenfilter (wie `newDepartments`); Wiring-Test über den echten Kern (Filter, Fehler, Vorschau).
- `web/app/src/lib/groups.ts` (+Test): API-Client, Pfade, Rechte, `suggestKey`/`uniqueKey` wie im Kern, Hinweis-Zustand in `localStorage` (`vos.groupsWizard`, nur `later`/`dismissed`), `useGroupErrorText`.
- `components/destinations.ts`, `navigation.tsx`, `structure-tabs.tsx`, `pages/admin-home.tsx`: Ziel „Struktur“ mit `sections` (Abteilungen, Gruppen), Reiter auf beiden Seiten, je eine Kachel auf der Startseite.
- `pages/admin-groups.tsx`, `pages/admin-group.tsx`, `components/group-dialogs.tsx`, `group-rule-editor.tsx`, `member-picker.tsx`: Liste, Detailseite, Dialoge, Regel-Editor mit entprellter Vorschau, Mitgliedersuche.
- `components/member-groups.tsx`, `pages/member-edit.tsx`: Abschnitt „Gruppen“ auf der Mitgliederseite.
- `pages/members.tsx`: Filter „Gruppe“ (`?group=`), schließt den Abteilungsfilter aus und umgekehrt.
- `pages/groups-wizard.tsx`, `app.tsx`: Assistent und Routen.
- `pages/admin-departments.tsx` (+Test): Reiter; `departments.inUse.group_rules` als Text (de/en).
- `locales/de.json`, `en.json`: alle neuen Texte (`groups.*`, `groupsWizard.*`, `nav.structure|groups|structureTabs`, `admin.home.groups`).
- Tests: `lib/groups.test.ts`, `pages/admin-groups.test.tsx`, `pages/admin-group.test.tsx`, `pages/groups-wizard.test.tsx`, `components/member-groups.test.tsx`, `test/groups.ts` (In-Memory-API), angepasst `admin-area.test.tsx`, `navigation.test.tsx`.
- `web/e2e/flows/core/gruppen.spec.ts`, `setup.ts`, `src/core.ts`: neuer Ablauf, Einrichtung legt „Übungsleiter“ (Anna, Bernd) und „Jugend Fußball“ (Regel) an.
- Doku: `docs/hilfe/{de,en}/gruppen.md` (+ `HELP_PAGES`, `hilfe_test.go`), Pfad in `hilfe/*/abteilungen.md`, `docs/mitglieder.md` (Filter), `docs/rollen.md` (Preview-Pfad, Navigation), `docs/datenschutz/gruppen.md` (Vorschau nur Zahl, Filter-Recht, localStorage), `docs/browserpruefung.md` (Einrichtung, Ablauf `core/gruppen`).

Prüfungen:
- `./scripts/check` – grün (`✓ all checks passed`, `# skipped 0`; app 2028 Tests, i18ncheck grün).
- `./scripts/browsercheck --core` – erster Gesamtlauf: 26 von 27 Abläufen grün in allen 4 Projekten (u. a. `core/abteilungen`, `core/mitglieder`, `core/einrichtung` mit der Navigation), `core/gruppen` rot wegen eines Locators im Test (`getByLabel('Abteilung')` traf auch „Mit Unterabteilungen“). Nach `exact: true` im Test: `./scripts/browsercheck --core --flow core/gruppen` grün in allen 4 Projekten (20 Tests, 360 px/Desktop, hell/dunkel, CSP, Konsole, axe). Danach ist nur die Spec-Datei geändert worden.

Review-Punkte: – (Runde 1)

Entscheidung Navigation (Vorgabe Orchestrator, Abweichung von der Spec „Eintrag Gruppen direkt nach Abteilungen“):
- Mit einem eigenen Eintrag „Gruppen“ hätte die Rail acht Ziele (M3 erlaubt höchstens sieben; `admin-inbox.test.tsx` prüft `≤ 7`). Ich habe deshalb Abteilungen und Gruppen unter ein Ziel **„Struktur“** gelegt (`Destination.sections`), statt „Mehr“ in die Rail zu bauen: Ein „Mehr“ in der Rail hätte auf dem Desktop z. B. „Rollen“ hinter ein Menü versteckt; „Struktur“ fasst zusammen, was fachlich zusammengehört (Teil 2 der Vereinsstruktur), und die Rail bleibt unverändert bei sieben Zielen.
- „Struktur“ führt zur ersten erlaubten Seite (meist Abteilungen; mit nur `groups.read` direkt zu den Gruppen) und ist auf beiden Seiten samt Unterseiten aktiv. Beide Seiten haben M3-Sekundärreiter (Links, `aria-current`), nur wenn beide erlaubt sind. Die Verwaltungs-Startseite zeigt weiter je eine Kachel „Abteilungen“ und „Gruppen“ (Hinweis-Kachel laut Spec).
- Folge für AK 1: Unter 600 px liegt „Gruppen“ nicht hinter „Mehr“, sondern ist über „Struktur“ (in der Leiste sichtbar) und den Reiter erreichbar. Ohne `groups.read` fehlen Reiter und Kachel, `/verwaltung/gruppen` zeigt `Forbidden` (vitest).
- Die Hilfe sagt jetzt „Verwaltung → Struktur → Abteilungen/Gruppen“.

Hinweise für Reviewer:
- Es gibt kein `GET /api/v1/groups/{id}`; die Detailseite liest die Liste und sucht die Gruppe darin.
- „Neue Gruppe“ mit „Nach Regel“ legt nichts an (eine Regelgruppe braucht ihre Regel), sondern übergibt Name/Schlüssel per Router-State an den Assistenten ab Schritt 3; Namen kommen nie in die URL.
- „Mitglied hinzufügen“ sucht in `GET /api/v1/members` (lädt alle, filtert im Browser, höchstens 20 Treffer), der Members-API fehlt eine Namenssuche.
- `PageHeading` der Detailseite setzt als Dokumenttitel „Gruppe“, nicht den Gruppennamen (Browser-Verlauf, Art. 9).
- Assistent: „Später“ speichert `later` (Hinweis kommt beim nächsten Aufruf wieder), „Jetzt nicht“ `dismissed`; ein Abschluss setzt den Zustand zurück. Scheitert das Hinzufügen teilweise, nennt er Gruppe und schon hinzugefügte Mitglieder und versucht beim nächsten „Anlegen“ nur den Rest.
- Der e2e-Ablauf ändert nur eine eigene Gruppe „Test <projekt>“ (anlegen, umbenennen, Clara hinzufügen/entfernen, löschen); die Gruppen der Einrichtung bleiben unverändert.
