# Build personen-uebersichten-b-7c8c (Teil 3b, AK 13–24)

## Runde 1
Status: FERTIG

Commits: 2f6679918 Appoint department leads, bind roles at groups, set up like a person

Geändert:
- **3b-1 Abteilungsleitung:**
  - `web/app/src/components/department-lead-dialog.tsx` (neu):
    - `leadsOf` bildet die eigene und die geerbte Leitung aus den `scoped`-Einträgen.
    - `accountsByMember` ordnet aktive reguläre Zugänge den Mitgliedern zu.
    - Der Dialog zeigt die aktuelle Leitung mit „Entziehen“ und die Personenwahl. Eine Person ohne Zugang ist gesperrt, mit Grund und Link zur Personenseite.
    - Fehlt die Rolle, legt der Dialog sie vorher aus der Vorlage an. Ein `409 changed` wird toleriert, wie im Assistenten.
    - Jede Änderung fragt genau einmal per `confirm()`; die Schreibvorgänge laufen danach in `withReauth`.
    - Auf dem Handy erscheint `desk.line` statt Wahl und „Entziehen“.
  - `pages/admin-departments.tsx`:
    - Die Leitungszeile erscheint bei `roles.read` + `accounts.read`. Sie lädt einmal `GET /roles/abteilungsleitung/scoped` (404 heißt: Rolle fehlt) und `/accounts`.
    - Den Menüpunkt gibt es bei zusätzlich `roles.write` + `members.read`, auch ohne `departments.write`.
  - `components/member-picker.tsx`: neue optionale Prop `blocked`, die ein Mitglied als nicht wählbar mit Grund zeigt. Bisherige Nutzer bleiben unverändert.
- **3b-2 Funktion verbinden:** `pages/admin-group.tsx`, `GroupRolesSection` umgebaut, neu `BindRoleDialog`.
  - Die Funktionen erscheinen als Karten mit „Kann: …“, ohne Administration und ohne schon verbundene.
  - Eine Karte, die der Zugang nicht vergeben darf (`mayManage`), ist gesperrt, mit Grund.
  - Der Dialog nennt die Mitgliederzahl, bei Regel-Gruppen auch künftige Mitglieder.
  - „Lösen“ fragt per `ConfirmDialog` und nennt „N Mitglieder verlieren …“.
  - Verbinden und Lösen laufen über `withReauth(withReach(bindGroup))` bzw. `withReauth(unbindGroup)`; Fehlertexte kommen aus `useBindErrorText`.
  - Den Abschnitt gibt es jetzt auch bei Gruppen ohne Funktion, wenn `roles.write` + `groups.read` vorliegen.
- **3b-3 Wie bei einer anderen Person:**
  - `lib/person-copy.ts` (neu, rein): `copyPlan(sourceRoles, sourceScoped, sourceGroups, cards, offered)`.
  - `components/person-wizard/copy-from-person.tsx` (neu):
    - Wahl unter aktiven regulären Zugängen, mit Suche.
    - Lädt `?principal=` und `/members/{id}/groups` (nur mit `groups.read`).
    - Zeigt „Wird übernommen“ und „Nicht übernommen“ mit Grund, dazu „Übernehmen“, „Abbrechen“ und „Andere Person wählen“.
    - Liegt als Portal im body, weil der Assistent selbst ein Formular ist.
  - `components/person-wizard/step-roles.tsx`: nur die optionale Prop `onCopy?` und die Linkzeile.
  - `pages/person-wizard.tsx`: nur die Verdrahtung, also `copyAllowed`, `copying`, `onCopy` und `<CopyFromPerson>`. Das Ergebnis ersetzt `roles` und ergänzt `groupIds`.
  - `lib/person-wizard.ts` ist nicht angefasst.
- **Texte:** `de.json`/`en.json` neu `departmentLead.*`, `groups.roles.bind.*` und `personCopy.*`, sonst kein neuer Schlüssel.
- **Hilfe:** je ein Absatz bzw. Satz in `docs/hilfe/{de,en}/abteilungen.md` (43 Zeilen), `gruppen.md` (46) und `person-einrichten.md` (45).
- **Tests:**
  - `lib/person-copy.test.ts`: AK 20 und 23, mit eingeschränkten Grants und mit Vorlage `escalation`.
  - `pages/admin-departments-lead.test.tsx`: AK 13–17, darunter Reihenfolge POST-Vorlage → PUT, genau ein `confirm`, Abbruch schreibt nichts, 403 und Handy.
  - `pages/admin-group-bind.test.tsx`: AK 18 und 19, darunter Reichweite mit Abbruch und Bestätigung, 403, gesperrte Karte, Lösen und Handy.
  - `pages/person-wizard-copy.test.tsx`: AK 21 und 22, darunter `sessionStorage` ohne ID und Namen der Quelle.
  - `pages/admin-group-roles.test.tsx` ist angepasst: Die Lese-Tests laufen jetzt ohne `roles.write`, `notices` zählt nur den großen Hinweis.
- **E2E:** `web/e2e/flows/core/abkuerzungen.spec.ts` (AK 24, siehe Hinweise).

Prüfungen (Absprache: Maschine ausgelastet, kein volles `./scripts/check`):
- `pnpm typecheck` für web/app und web/e2e: grün.
- vitest gezielt, alles grün:
  - alle Root-Tests in `src/`: 12 Dateien, 582 Tests, darunter `vocabulary.test.ts` und `i18n.test.tsx`;
  - `src/components` und `src/lib`;
  - `pages/person-wizard*`, `admin-departments*`, `admin-group*`, `groups-wizard`, `people*`.
- e2e unit: grün.
- `i18ncheck` für web/app: Exit 0.
- `go test ./docs/hilfe/`: grün, alle Seiten unter 60 Zeilen.
- Die E2E-Spec ist nicht ausgeführt (kein Browserlauf), ebenso `./scripts/browsercheck --core`.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Eskalationsschutz.** Die Oberfläche erklärt nur, der Kern entscheidet.
  - `copyPlan` übernimmt nur Karten mit `reason === null`. Diese Karten kommen aus `roleCards`, also aus `mayManage` und `template.allowed`.
  - Nie übernommen werden Administration, Funktionen nur über Gruppen und alles über `MAX_INVITE_ROLES`.
  - Beim Verbinden sind Karten ohne `mayManage` gesperrt.
  - Bei der Abteilungsleitung entscheidet der Kern (`rolereach`). Ein 403 zeigt Klartext, die Anzeige bleibt unverändert.
- **Zusätzliche Gründe in `copyPlan`.** Neben den vier Gründen der Spec gibt es:
  - `scopeMismatch`: Der Assistent kann eine Funktion nur so vergeben, wie die Karte es erlaubt. Eine Abteilung gibt es nur bei Vorlagen mit `scoped`.
  - `duplicate`: Eine Funktion gibt es höchstens einmal je Entwurf.
  - `notOffered`: Die Funktion ist keine Karte des Assistenten.
  - Gruppen: `rule` und `notOffered`, letzteres ohne `groups.write`.
  - Ohne diese Gründe gingen Teile still verloren.
- **Link „Wie bei …“.** Er braucht neben `roles.write` (über `rolesAllowed`, das auch `accounts.invite` und Nicht-Handy prüft) auch `roles.read` und `accounts.read`. Ohne diese Rechte lassen sich Quellpersonen nicht wählen bzw. ihre Funktionen nicht lesen.
- **Kein Modus „ändern“ in main.** Den Modus bringt erst 2b. Deshalb hängt `onCopy` heute nur an `copyAllowed`. Beim Rebase von 2b muss `onCopy` zusätzlich an den Modus „neu“ gebunden werden; das ist eine Bedingung in `person-wizard.tsx`.
- **Handy an der Gruppe.** „Funktion verbinden“ fehlt auf dem Handy (`desktop.blocked`), auch bei Gruppen ohne Funktion: Verbinden verteilt Rechte. `locked` selbst ist unverändert.
  - Bei einer Gruppe ohne Funktion steht statt des Knopfs die kurze Zeile „nur am Computer“, damit der Weg erklärt ist.
  - Bei einer Gruppe mit Funktion bleibt es beim Hinweis oben.
  - Folge: `admin-group-roles.test.tsx` zählt mit `notices` nur noch den großen Hinweis.
- **Bestätigung bei der Abteilungsleitung.** `confirm()` fragt vor jedem Ernennen und Entziehen genau einmal (AK 14/15), auch bei frischer Sitzung. Das ist dasselbe Muster wie im Assistenten. Den Text der Bestätigung (`departmentLead.confirmAppoint`/`confirmRevoke`) übergibt die `detail`-Prop von `useReauth`.
- **E2E (AK 24).** Die vier Projekte laufen gleichzeitig auf einem Kern. Deshalb spielt die Spec die geteilten Schreibvorgänge mit `page.route`, wie `rollen-gruppen.spec.ts`:
  - die Leitung von „Fußball“;
  - die Bindung an „Übungsleiter“;
  - die Funktionen von Clara als Quelle.
  - Echt sind dagegen die Funktion `schrift-<Projekt>` und Carl in Turnen samt Einladung. Die Spec prüft danach Personenseite und `GET /accounts/invites`.
  - Abweichung von der Spec: Ernannt und kopiert wird Clara Probe, weil sie im Aufbau sicher einen Zugang hat. Anna Beispiel hat ihn nicht verlässlich.
  - „Übersicht stimmt“ (3a, `wer-darf-was`) ist in diesem Branch nicht vorhanden und deshalb nicht geprüft. Das kann nach dem Merge von 3a ergänzt werden.
  - Die Spec ist nicht gelaufen.

## Runde 2
Status: FERTIG
Commits: b9bb374de Lead, bind and copy dialogs: review fixes (plain words, focus)
Geändert:
- `components/department-lead-dialog.tsx`:
  - `leadsOf` nennt eine Person nur einmal, auch wenn sie hier und oben leitet; bei zwei Ebenen oben gilt die nächste.
  - Neu `disabledMembers`: Bei einem gesperrten Zugang steht „Der Zugang ist gesperrt …“ mit dem Link „Zugang freigeben“, statt „noch keinen Zugang“.
  - Nach Ernennen/Entziehen geht der Fokus auf die Überschrift „Leitung jetzt“ (`tabIndex=-1`).
  - „Entziehen“ ist bei `aria-disabled` sichtbar abgeschwächt (`aria-disabled:opacity-38`).
- `pages/admin-departments.tsx`: Scheitert das Neuladen nach einer Änderung, bleibt der alte Stand und damit der Dialog samt Erfolgsmeldung. Der Doc-Kommentar steht wieder an `Branch`.
- `pages/admin-group.tsx`:
  - Die gesperrte Karte nennt die fehlenden Rechte als Sätze (`RightSentenceList`). Nur ohne erkennbares fehlendes Recht bleibt der allgemeine Grund.
  - Der Reichweiten-Satz direkt über „Verbinden“ nennt die gewählte Funktion (`reachRole`).
  - Doppelte Leerzeile entfernt, Kommentar auf „Trennen“.
- `components/person-wizard/copy-from-person.tsx`:
  - `step={source ? 'plan' : 'choose'}` am Dialog.
  - `applied` wird beim Öffnen geleert.
  - `aria-disabled` an „Übernehmen“ ist sichtbar abgesetzt.
- `step-roles.tsx`: `text-start` am Link.
- `member-picker.tsx`: Einrückung des `map`-Blocks.
- Texte, nur in `departmentLead.*`, `groups.roles.bind.*` und `personCopy.*`:
  - Neu: `noAccessDisabled`, `toPersonDisabled`, `reachRole_*` und `missing`.
  - Geändert: die Texte zu Vorlage/Zugang, zu Verbinden/Trennen und die Gründe bei „Nicht übernommen“.
  - en: „connect/disconnect“ wie auf der Seite der Funktion.
- Hilfe: Die Hilfe zu den Abteilungen (de/en) spricht nicht mehr von „Vorlage“ und nennt „erst Zugang einrichten“. Die Hilfe zu den Gruppen (de/en) heißt jetzt „Trennen“/„Disconnect“. Zeilenzahlen sind unverändert (43/46/45).
- Tests:
  - Leitung: gesperrter Zugang, Fokus nach dem Entziehen, keine Doppelnennung, gescheitertes Neuladen.
  - Verbinden: fehlende Rechte genannt, gewählte Funktion im Reichweiten-Satz, „Trennen“.
  - Kopieren: Fokus beim Schrittwechsel, Statuszeile beim erneuten Öffnen geleert.
Prüfungen (Absprache, kein volles ./scripts/check):
- `tsc --noEmit` web/app: grün.
- vitest grün: 14 Dateien mit 504 Tests (vocabulary, i18n, no-fixed-colors, focus-ring, member-picker, admin-departments*, admin-group*, person-wizard*) sowie `lib/person-copy.test.ts`.
- `i18ncheck`: Exit 0.
- `go test ./docs/hilfe/`: grün (alle Seiten unter 60 Zeilen).
- E2E und browsercheck sind nicht gelaufen.
Review-Punkte:
- UX 1 (Vorlage-Jargon): behoben, in `createsRole`, `noTemplate`, `templateError` und in der Hilfe zu den Abteilungen.
- UX 2 (Regel-Gruppe/scopeMismatch): behoben. Alltagssprache mit Handlungshinweis, ebenso `viaGroup`, `notOffered` und `groupReason.notOffered`.
- UX 3 („noch keinen Zugang“): behoben. Der Text sagt jetzt „kann deshalb nicht leiten, richte zuerst den Zugang ein“, der Link heißt „Zugang einrichten“ (Ziel: Personenseite mit dem Zugangsbereich).
- UX 4 (Verbinden/Lösen): behoben.
  - Die Einleitung sagt: „bestätigst du im Dialog, danach gelten sie sofort“.
  - Der Lösen-Text lautet jetzt „… außer sie haben sie noch auf anderem Weg“.
  - Funktion mit „Kann: …“ und Zahl der Betroffenen stehen direkt über dem Button.
- UX 5 (noCandidates): behoben, mit einer Anpassung. Die Liste ist nur leer, wenn alle anderen Funktionen schon verbunden sind; gesperrte Funktionen erscheinen als Karte mit Grund. Deshalb steht „Alle anderen Funktionen sind schon verbunden …“ mit dem Grund für die Administration, ohne „du darfst sie nicht vergeben“.
- UX 6 (Lösen/trennen): behoben, an der Gruppe jetzt „Trennen“ wie auf der Seite der Funktion. „Entziehen“ bleibt bei Personen.
- UX 7 (360 px): Die Leitungszeile hat `wrap-anywhere`. Geprüft ist das nur statisch, der browsercheck ist nicht gelaufen.
- UX 8 (Rückgängig): Text-Hinweis ergänzt („wähle es in Schritt 3 oder 2 einfach wieder ab“). Einen Knopf „Zurücksetzen“ gibt es nicht. Der Review nennt das nicht blockierend, und der Knopf bräuchte einen gemerkten Vorzustand der Wahl.
- UI 1 (step): behoben, mit Test.
- UI 2 (Fokus Lead-Dialog): behoben, mit Test.
- UI 3 (aria-disabled): behoben, lokal mit `aria-disabled:opacity-38`. Der gemeinsame `Button` bleibt unverändert, weil das alle anderen Nutzer mitändern würde.
- UI 4 (fehlende Rechte): behoben.
- UI 5 (`text-start`): behoben. Der fi-Browsercheck steht noch aus.
- UI 6 (Reauth über Dialog): nicht prüfbar ohne Browserlauf, offen für den browsercheck.
- Code 1–6: behoben. 1: gescheitertes Neuladen, 2: Doppelnennung, 3: gesperrter Zugang, 4: `applied` leeren, 5: Doc-Kommentar, 6: Formatierung in `admin-group`/`member-picker`.
- Security: keine Punkte.
Hinweise für Reviewer:
- Der Link bei einem gesperrten Zugang führt auf die Personenseite. Dort kann nur freigeben, wer das Recht dazu hat; die Oberfläche erklärt nur.
- `missingOf` vergleicht die Rechte der Funktion mit den eigenen Grants. Mit Administration ist die Liste leer, die Karte ist dann aber ohnehin wählbar.
- Die Rebase-Bedingung für 2b (`onCopy` nur im Modus „neu“) gilt weiter.
