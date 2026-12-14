## Runde 1
Status: FERTIG
Commits: 199d2cc57 Turn the member page into the person page
Geändert:
- `web/app/src/pages/member-edit.tsx`: Voll-Sicht ist jetzt die Personenseite. Überschrift ist der Name (Tab-Titel bleibt „Personenseite“, ohne Namen). Reihenfolge: Zugehörigkeit → Funktion und Zugang → Was darf … → Angaben → Austritt/Zustellung/Auskunft/Löschen. `AccessSection` ist entfernt, Hinweis „Mitglied angelegt.“ kommt über den Router-State. Die Bereichssicht ist unverändert.
- `web/app/src/components/person-access.tsx` (neu): Zugangs-Chip (Ja / eingeladen bis / Kein Zugang / gesperrt seit), Funktions-Chips mit Herkunft (direkt, über Gruppe X als Link, nur für Abteilung Y), Name verlinkt auf `roleEditPath`. „Funktion vergeben“ und Entziehen laufen über `useRoleAssignments` und dessen Dialoge. „Weitere Aktionen“ (zu) enthält `AccountActionButtons` bzw. „Neuen Link erzeugen“/„Widerrufen“. Die Einladungslogik ist aus `AccessSection` hierher umgezogen. Handy: `useDesktopOnly('accounts')`, dann nur lesen und `desktop.line`.
- `web/app/src/components/person-rights.tsx` (neu): „Was darf <Name>?“ mit Katalog, `makeRightSentences(...).groupedSentences`, Modulüberschrift verlinkt (nur mit Sicht auf Module), Grund-Chips, „Nicht: …“, „Technische Rechte ansehen“, „Wer hat noch „X“?“ je Funktion.
- `web/app/src/lib/person-rights.ts` (+Test, neu): reine Rechteberechnung (Vereinigung, admin = Katalog ohne `EXPLICIT_RIGHTS`, nur Katalogrechte) und `notAllowed` (Prioritätsliste, höchstens 5, Module ohne Recht).
- `web/app/src/components/account-roles.tsx`: `useRoleAssignments(onStale, { principal, enabled })` hat einen Ein-Konto-Modus (`loadPersonView`: Rollen, eigene Rollen, `personRoles(principal)` in einem Request, Inhaber von admin für die Regel „letzte Administration“). Nach jeder Änderung wird neu geladen, `enabled: false` fragt ohne `core.roles.read` nichts. Der Vergabe-Dialog zeigt „Kann:“ mit bis zu 5 Sätzen und „und N weitere“ (`RoleCan`), auch auf der Konten-Seite.
- `web/app/src/lib/roles.ts`: `personRoles()` liest Rollen mit Herkunft und `scoped` aus einer Antwort. Die Parser sind mit `rolesWithOrigins`/`scopedOf` geteilt.
- `web/app/src/components/role-holders.tsx`: optionale Props `exclude`, `summary`, `none`, damit „Wer hat noch …?“ die Person selbst auslässt.
- `web/app/src/components/member-groups.tsx`: `nested`/`name`. Der Dialog „Zu Gruppe hinzufügen“ lädt `GET /groups/{id}` und zeigt vor „Hinzufügen“ „<Name> bekommt damit die Funktion(en) …“, ohne `core.roles.read` nur die Zahl.
- `web/app/src/components/member-departments.tsx`: `nested` (h3/h4), Abteilungsnamen verlinken auf `/verwaltung/abteilungen` (dort gibt es keinen Anker oder Filter).
- `web/app/src/pages/member-new.tsx`: nach dem Anlegen geht es mit `navigate` zur neuen Personenseite.
- `web/app/src/pages/accounts.tsx`: Link „Zur Person“ je Konto mit Mitglied (nur wenn Mitgliedsnamen lesbar).
- `web/app/src/locales/{de,en}.json`: neue Schlüssel unter `people.*`, keine umbenannt.
- `docs/hilfe/{de,en}/personenseite.md` (neu), `lib/help.ts` (`HELP_PAGES`), `docs/hilfe/hilfe_test.go` (Seitenliste und Pflicht-Abschnitte).
- Tests: `components/person-access.test.tsx` (neu, 17 Fälle: Reihenfolge, Herkunft, Vergeben mit Passkey und Aktualisierung ohne Neuladen, „Kann“ mit 5 + „und 2 weitere“, Entziehen mit Geltungsbereich, ausgegraut mit Grund, letzte Administration, Sperren/Entsperren/Löschen mit API-Aufrufen, ohne Zugang, Handy, ohne `accounts.read`/`roles.read`, „Was darf“ mit Modul, Gründen, „Nicht“, admin ohne „Nicht“, keine Kennung außerhalb „Technische Rechte“, „Wer hat noch“), `member-groups.test.tsx` (Wirkungssatz, nur Zahl, nichts), `accounts.test.tsx` (Zur Person). Angepasst sind bestehende Tests mit neuen Texten, Überschriften und der Navigation nach dem Anlegen (member-access, member-edit, member-departments, role-origins, members, members-scoped-write).
- E2E: `web/e2e/flows/core/personenseite.spec.ts` (neu). Angepasst: `abteilungsleitung.spec.ts` (nach dem Anlegen auf die Seite des Mitglieds; die gespielte POST-Antwort nennt Annas echte ID), `einladung.spec.ts` („Neuen Link erzeugen“ liegt unter „Weitere Aktionen“) und `mitglieder.spec.ts` (Überschrift ist der Name).

Prüfungen:
- `pnpm typecheck` (alle Workspaces): grün.
- `pnpm vitest run` in web/app komplett: 116 Dateien, 2789 Tests, grün.
- `go run ./scripts/i18ncheck …`: grün.
- `go test ./docs/hilfe/` (translations, Wortschatz, Hilfelinks): grün.
- `pnpm --filter @vereinos/e2e unit`: grün. `gofmt -l docs`: leer.
- Das volle `./scripts/check` habe ich wegen der ausgelasteten Maschine nicht laufen lassen; das macht der Orchestrator.
- **Nicht gelaufen:** die Playwright-Flows (`personenseite.spec.ts`, angepasste `abteilungsleitung`/`einladung`/`mitglieder`) und `./scripts/browsercheck --core` (beide brauchen Docker und einen echten Kern). Die neue Spec ist nur typgeprüft.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abweichung „Wer hat noch diese Funktion?“:** Statt eines eigenen Dialogs mit `principalsOf` + `listAccounts` nutze ich die vorhandene `RoleHolders`-Aufklappliste aus W1b, je Funktion mit „Wer hat noch „X“?“ und ohne die Person selbst. Das ist dieselbe Datenquelle mit denselben Regeln (Namen nur mit `core.accounts.read`, sonst die Zahl; Gruppennamen nur mit `core.groups.read`) und kein doppelter Lader. Zielbild bleibt die Personen-Liste (W1d).
- **Abweichung „Einladen“:** Ohne Zugang steht „Einladen“ direkt im Bereich unter dem Hinweis „Funktionen wirken erst mit Zugang.“ und nicht im zugeklappten Aufklapper. Das ist die naheliegende Hauptaktion und entspricht der Lesart „dort steht der Hinweis und der Knopf“. Mit offener Einladung liegen „Neuen Link erzeugen“ und „Widerrufen“ unter „Weitere Aktionen“, mit Zugang Sperren, Entsperren, Löschen und Auskunft.
- **Signatur W1b:** `right-sentences.ts` bietet `makeRightSentences(groups, t, lang)` und `useRightSentences()`, nicht freie Funktionen. „Was darf“ lädt den Katalog selbst, weil es ihn ohnehin braucht (admin, Module ohne Recht), und ruft `makeRightSentences` auf. Der Vergabe-Dialog nutzt `useRightSentences`.
- **„Nicht“-Liste:** Für „Sicherung“ gibt es kein eigenes Recht. Die Seite Sicherung öffnet `core.system.read` oder `core.modules.manage`, deshalb steht `core.system.read` als „Sicherung und System ansehen“ in der Liste. Ein Recht, das die Person nur für eine Abteilung hat, gilt nicht als fehlend.
- **Ein-Konto-Modus:** `held` enthält im Personenmodus zusätzlich die Inhaber von admin (`principalsOf('admin')`). Damit sagt `useAccountActions` „letzte Administration“ richtig voraus. Nach dem Entziehen einer eigenen Funktion lädt die Seite wie bisher neu (`reloadPage`).
- **Gruppenwirkung:** `useGroupRoles` lädt `GET /groups/{id}` je Auswahl. Bei einem Fehler sagt der Dialog nichts dazu, das Hinzufügen bleibt möglich.
- **E2E:** Alle Schreibzugriffe auf Rollen und das Anlegen spiele ich mit `page.route` auf dem echten Kern, wie `rollen-gruppen` und `abteilungsleitung` es tun. Die Passkey-Bestätigung ist echt (`withLock('passkey-admin')`). Die gespielten 403/409 sind per `vos.expectAnswer` angemeldet. Beim Entziehen der eigenen Funktion lädt die Seite neu, die gespielten Routen bleiben dabei bestehen. Weil die Spec noch nie gelaufen ist, verdienen Pfadzerlegung und `expectAnswer`-Pfade einen Blick.
- Personenbezogene Daten: Der Tab-Titel ist „Personenseite“ ohne Namen (`documentTitle`). Rechte und Inhaber liegen nur im Komponentenzustand, es gibt kein Storage und keine Logs.

## Runde 2
Status: FERTIG
Commits: a0f403820 Person page: clearer words, locked and left accounts
Geändert:
- `web/app/src/locales/{de,en}.json`: Nur Schlüssel unter `people.*` geändert, W1a/W1b-Schlüssel sind unberührt. „Nicht“-Zeile: „Vereinsdaten ändern“, „Datensicherung ansehen“, „Zugänge sperren und löschen“. Zugangs-Chips: „Zugang: ja / eingeladen bis … / keiner / gesperrt seit …“. Neu: `people.access.meaning`, `people.access.leftScoped`, `people.rights.locked`, `people.groups.needsAccess_*`, `people.groups.loadError`. `holdersNone` und `rights.none` sind umformuliert.
- `components/person-access.tsx`: Satz „Zugang heißt: Die Person kann sich anmelden.“ unter der Überschrift des Bereichs. Am Chip steht `max-w-full`, an den Herkunfts-Spans `wrap-anywhere`. Links in Chips haben `-my-2 min-h-12` (48 px Trefferfläche, der Chip wächst nicht). Ist das Mitglied ausgetreten, steht am Chip „wirkt nicht mehr (ausgetreten)“. `locked`/`left` gehen an „Was darf“. Neues `onNoAccess` meldet „sicher ohne Zugang“ an die Seite.
- `components/person-rights.tsx`: Gesperrt zeigt „Mit gesperrtem Zugang darf <Name> nichts.“ statt Häkchen und lädt keinen Katalog. Ausgetreten: Funktionen mit Geltungsbereich zählen weder in den Rechten noch in „Nicht“. „Wer hat noch …?“ bleibt. Die Grund-Chips sind `ul/li`.
- `lib/person-rights.ts`: `hasLeft(leftOn, today)` folgt der Kernregel `left_on > today`.
- `components/member-groups.tsx`, `pages/member-edit.tsx`: Der Hinweis im Gruppen-Dialog steht in einem immer vorhandenen `role="status"`. Ohne Zugang kommt „Die Funktion(en) wirkt/wirken erst, wenn <Name> einen Zugang hat.“ dazu. Ein Ladefehler zeigt einen Satz und „Erneut versuchen“.
- `docs/hilfe/{de,en}/personenseite.md`: an die Oberfläche angeglichen („Wer hat noch diese Funktion?“, Chip-Texte, „Zugang heißt …“). Die Rechtenamen stimmen jetzt mit `rightShort` überein („Funktionen sehen“, „Zugänge sehen“, „Funktionen verwalten“). „Kennung“ ist durch „technischer Name …, falls du im Forum danach gefragt wirst“ ersetzt. Gesperrt und ausgetreten sind beschrieben.
- `e2e/flows/core/personenseite.spec.ts`: `toContainText` statt des ungeschützten RegExp.
- Tests: `person-access.test.tsx` (Erklärung Zugang; gesperrt mit Satz und ohne Häkchen; ausgetreten mit Markierung, ohne Geltungsbereichs-Grund), `member-groups.test.tsx` (Wirkungssatz ohne Zugang in `role="status"`; Ladefehler und „Erneut versuchen“), `person-rights.test.ts` (`hasLeft`, tabellengetrieben). Texte angepasst in `member-access.test.tsx` und `role-origins.test.tsx`.

Prüfungen: kein volles `./scripts/check` (Maschine ausgelastet, Auftrag). Gezielt gelaufen und grün: `pnpm typecheck` (alle Workspaces); vitest mit 11 Dateien und 207 Tests (person-access, member-groups, person-rights, vocabulary, member-access, role-origins, member-edit, member-departments, members, accounts, account-roles); `go run ./scripts/i18ncheck …` (Exit 0); `go test ./docs/hilfe/`; `pnpm --filter @vereinos/e2e unit`. Playwright und browsercheck sind nicht gelaufen.

Review-Punkte:
- UX 1 (Verein einstellen): behoben, jetzt „Vereinsdaten ändern“ / „Change club details“.
- UX 2 (Sicherung und System): behoben, jetzt „Datensicherung ansehen“ / „View backups“. Geändert ist nur der `people.*`-Schlüssel.
- UX 3 (Zugänge verwalten): behoben, jetzt „Zugänge sperren und löschen“. Den Vorschlag „einladen und sperren“ habe ich bewusst nicht übernommen: Einladen ist ein eigenes Recht (`core.accounts.invite`), `core.accounts.manage` ist Sperren und Löschen. So passt die Zeile auch zum Katalog-Kurznamen.
- UX 4 (Chips/Erklärung): behoben. Statt „Zugang: kein Zugang“ steht „Zugang: keiner“, damit sich das Wort nicht doppelt. Der Satz „Zugang heißt: …“ steht immer unter der Bereichsüberschrift.
- UX 5 (Hilfe): behoben.
- UX 6 (Wirkungssatz Gruppe): behoben. Er erscheint nur, wenn sicher ist, dass kein Zugang besteht, also nicht ohne `core.accounts.read`.
- UX 7 (Ladefehler Gruppen-Dialog): behoben, mit „Erneut versuchen“.
- UX 8, 9, 10: behoben.
- UX 11 („Weitere Aktionen“ ohne Untertitel): nicht umgesetzt. Der Inhalt wechselt je nach Zustand (Einladung oder Zugang), und die Spec verlangt den Namen.
- UX 12 (Abteilungs-Link ohne Anker): nicht umgesetzt. Die Abteilungsseite hat weder Anker noch Filter, das gehört wie vom Review vorgeschlagen zu W1d.
- UI 1: behoben (`max-w-full`, `wrap-anywhere` an Herkunft und Gruppen-Link).
- UI 2: behoben (48 px über `-my-2 min-h-12`, gleiche Technik wie der Entziehen-Knopf).
- UI 3: behoben (immer vorhandener Container `role="status"`).
- UI 4 (Kontrast dunkel): nicht prüfbar ohne browsercheck. Nur Tokens, unverändert.
- UI 5: behoben (`ul/li`).
- Security 1: behoben (gesperrt → Satz, ausgetreten → Geltungsbereich zählt nicht, Markierung am Chip; mit Tests).
- Code 1: behoben. Code 2 und 3 ohne Handlungsbedarf.

Hinweise für Reviewer:
- „Ausgetreten“ heißt `memberLeftOn <= today()` (Gerätezeit), wie der Kern mit `left_on > today`. Ein künftiges Austrittsdatum zeigt weiter den bisherigen Hinweis „Austritt zum …“.
- Bei Ausgetretenen zieht die Seite nur die Geltungsbereichs-Funktionen ab. Gruppenrollen filtert der Kern schon in `GET /roles?principal=`.
- `onNoAccess` ist bewusst getrennt von `onAccount`: Der Austritts-Bereich braucht weiter `false` auch bei „verborgen“.
