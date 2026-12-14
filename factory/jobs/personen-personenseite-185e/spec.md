# Personenseite: Zugehörigkeit, Funktion und Zugang, „Was darf <Name>?“

## Ziel
Wer im Verein Funktionen und Zugänge vergibt, springt heute zwischen Mitgliedsseite, Konten und Rollen hin und her und kann nirgends lesen, was eine Person tatsächlich darf (Inventar 3.1, 3.4, 3.6). Danach ist die Mitgliedsseite die **Personenseite**: alles zu einer Person an einem Ort, mit Funktionen samt Herkunft, Vergabe und Entzug direkt dort und einer Antwort in Alltagssätzen auf „Was darf <Name>?“.

## Umfang
Voraussetzung: **W1b ist gemergt**. Von dort kommt `web/app/src/lib/right-sentences.ts` mit `rightSentence(rightId)` (Alltagssatz zu einem Recht) und `groupedSentences(rightIds)` (Sätze nach Modul gruppiert, Kern zuerst, mit Modul-ID und Modulname). Dieser Job nutzt beides nur, baut es nicht nach und kopiert es nicht. Weicht die Signatur ab, wird der Aufruf angepasst. Route bleibt `/verwaltung/mitglieder/:id` (Umleitungen macht W1d). Kein neuer Endpunkt, keine Migration: `GET /api/v1/roles?principal=` liefert schon die wirksamen Funktionen mit Rechten, `origins` (`direct`, `group:<id>`) und `scoped` (Funktion + Abteilung). Der Katalog `GET /api/v1/roles/rights` liefert alle Rechte nach Modul.
1. **`pages/member-edit.tsx` → Personenseite** (gilt nur für den Zweig mit voller Sicht; die Bereichssicht `scoped` bleibt unverändert). Überschrift ist der Name der Person, darunter wie bisher „Mitglied seit …“ und Status. Reihenfolge der Bereiche:
   a. **Zugehörigkeit**: `MemberDepartmentsSection` und `MemberGroupsSection` zusammen unter einer Überschrift. Abteilungsnamen verlinken auf `/verwaltung/abteilungen` (mit Anker oder Filter, falls vorhanden), Gruppen wie bisher auf `GROUPS_PATH/:id`.
   b. **Funktion und Zugang** (neue Komponente `components/person-access.tsx`, ersetzt `AccessSection`). Zugangszustand als Chip: „Zugang: Ja / Eingeladen bis … / Kein Zugang / Gesperrt seit …“. Mit Zugang folgen die Funktionen als Chips, je Chip die Herkunft: „direkt“, „über Gruppe X“ (Link) oder „nur für Abteilung Y“. Der Funktionsname verlinkt auf `roleEditPath(id)`. Mit `core.roles.write` gibt es „Funktion vergeben“ und Entziehen am Chip, dafür werden `AssignDialog`/`UnassignDialog` aus `account-roles.tsx` wiederverwendet: `useRoleAssignments` und `AccountRoles` werden so herausgelöst, dass sie für **ein** Konto laufen, und die Konten-Seite nutzt denselben Code weiter. Unter dem Aufklapper **„Weitere Aktionen“** liegen Einladen, Link neu erzeugen, Einladung widerrufen, Sperren, Entsperren und Zugang löschen; dafür werden `useAccountActions`/`AccountActionButtons` mit `[account]` und `InviteDialog` wiederverwendet. Ohne Zugang steht dort der Hinweis „Funktionen wirken erst mit Zugang“ und der Knopf „Einladen“.
   c. **„Was darf <Name>?“** (neu `components/person-rights.tsx`, nur mit `core.roles.read` und nur bei vorhandenem Zugang). Die wirksamen Rechte werden im Client berechnet: Vereinigung der Rechte aller Funktionen. `admin` heißt: alle Katalogrechte außer `EXPLICIT_RIGHTS`, wie `hasRight` im Kern. Funktionen mit Geltungsbereich kommen als eigene Gründe dazu. Die Rechte werden über `groupedSentences` nach Modul gezeigt, die Modulüberschrift verlinkt auf `/verwaltung/module/:id`. Je Satz gibt es ein Häkchen und Grund-Chips („Funktion Kassenwart“, „Gruppe Vorstandsrunde“, „Abteilungsleitung · nur Fußball“). Danach steht eine Zeile „Nicht: …“ mit höchstens 5 Einträgen aus einer festen Prioritätsliste wichtiger Kernrechte, die fehlen (Mitglieder ändern, Funktionen vergeben, Zugänge verwalten, Verein einstellen, Module verwalten, Sicherung). Dazu kommt je installiertem Modul ohne jedes Recht „<Modul> nicht nutzen“. Ist die Liste leer, entfällt die Zeile. Ganz unten zwei Absprünge. „Technische Rechte ansehen“ ist ein Aufklapper mit den Kennungen je Satz. „Wer hat noch diese Funktion?“ öffnet je Funktion einen Dialog: `principalsOf(roleId)` wird mit `listAccounts` zu Namen gemappt, jede Zeile verlinkt auf deren Personenseite, ohne `core.accounts.read` steht dort nur die Zahl.
   d. **Angaben** (Formular), Austritt, Zustellung, Auskunft und Löschen auf Antrag wie bisher.
2. **Vergabe-Dialog zeigt „Kann: …“**: Zur gewählten Funktion stehen bis zu 5 Sätze aus `groupedSentences(role.rights)` und „und N weitere“ (bei `admin` der vorhandene Admin-Hinweis). Das gilt auch auf der Konten-Seite, weil der Dialog geteilt ist.
3. **Gruppenwirkung vorher sichtbar**: Wer in `member-groups.tsx` eine Gruppe wählt, bekommt die `roleIds` der Gruppe über `GET /api/v1/groups/{id}` geladen. Bringt die Gruppe Funktionen mit, erscheint vor „Hinzufügen“ der Satz „<Name> bekommt damit die Funktion(en) X, Y.“. Ohne `core.roles.read` heißt es „bringt N Funktion(en) mit“.
4. **`pages/member-new.tsx`**: Nach „Anlegen“ geht es per `navigate` direkt zur neuen Personenseite (Hinweis „Mitglied angelegt.“ bleibt), nicht mehr zur Liste.
5. **`pages/accounts.tsx`**: Je Konto mit Mitglied kommt ein Link „Zur Person“ dazu. Vergabe und Entzug bleiben dort, bis W1d sie entfernt.
6. **i18n**: Neue Schlüssel unter `people.*` (de + en) mit den Wörtern „Funktion“ und „Zugang“. Bestehende Schlüssel werden nicht umbenannt (W1a ändert parallel nur Werte). Technische Kennungen erscheinen nur im Aufklapper aus 1c.
7. **Hilfe**: `docs/hilfe/de/personenseite.md` und `docs/hilfe/en/personenseite.md` erklären die Bereiche, Herkunft, „Was darf …?“ und warum Funktionen erst mit Zugang wirken. Die Seite verlinkt per `HelpLink` aus den Bereichen b und c.
8. **Tests**: vitest für die Rechteberechnung (admin, Gruppe, Geltungsbereich, „Nicht“-Auswahl) und für `person-access`. Dazu kommt E2E `web/e2e/flows/core/personenseite.spec.ts`.

## Nicht im Umfang
Personen-Liste, Abbau der Konten-Seite, Umleitungen (W1d). Funktionsvorlagen und `right-sentences.ts` (W1b). Assistenten „Person einrichten“ und „Funktion und Zugang ändern“ (W2). „Wer darf was?“-Übersicht und „Wie bei anderer Person“ (W3). Neue Endpunkte, Rechte am Einzelmenschen, Änderungen an der Handy-Sperre.

## Akzeptanzkriterien
1. Ein Admin öffnet ein Mitglied mit Zugang und sieht die Bereiche in der Reihenfolge Zugehörigkeit, Funktion und Zugang, „Was darf <Name>?“, Angaben (E2E prüft die Reihenfolge der Überschriften).
2. Eine Funktion direkt, eine über Gruppe G und eine nur für Abteilung A erscheinen mit „direkt“, „über Gruppe G“ (Link auf die Gruppe) und „nur für A“ (vitest + E2E).
3. „Funktion vergeben“ öffnet den Dialog mit „Kann: …“-Sätzen. Nach dem Vergeben samt Passkey-Bestätigung (R) aktualisieren sich Chip und „Was darf …?“ ohne Neuladen. Entziehen funktioniert ebenso, auch für eine Funktion mit Geltungsbereich (E2E).
4. Die Regeln wirken unverändert. Eine Funktion mit fehlenden eigenen Rechten ist ausgegraut mit Grund. Die letzte Administration lässt sich nicht entziehen (Fehlertext). Ohne frische Bestätigung kommt der Passkey-Dialog (E2E nutzt den bestehenden virtuellen Authenticator).
5. Auf Handy-Breite (360 px, `pointer: coarse`) gibt es keine Knöpfe zum Vergeben, Entziehen, Sperren oder Löschen, dafür den bekannten Hinweis „Bitte am Computer erledigen“. Lesen geht (E2E nach Muster `am-computer.spec.ts`).
6. Unter „Weitere Aktionen“ funktionieren Einladen, Link neu erzeugen, Sperren, Entsperren und Löschen mit denselben API-Aufrufen wie auf der Konten-Seite (vitest prüft die Aufrufe).
7. „Was darf …?“: Für eine Person mit Kassenwart (Finanzen installiert) stehen Sätze unter der Überschrift „Finanzen“ mit dem Chip „Funktion Kassenwart“, und „Nicht:“ enthält „Funktionen vergeben“. Für `admin` erscheint kein „Nicht“ außer explizit ausgenommenen Rechten. Kein sichtbarer Haupttext enthält eine Kennung wie `core.`, das prüft ein vitest auf das gerenderte DOM außerhalb von „Technische Rechte ansehen“.
8. „Wer hat noch diese Funktion?“ listet die anderen Inhaber mit Links zu ihren Personenseiten.
9. Beim Hinzufügen zu einer Gruppe mit gebundener Funktion steht der Wirkungssatz vor dem Bestätigen (vitest).
10. Nach „Mitglied anlegen“ zeigt die URL `/verwaltung/mitglieder/<neue id>` (E2E).
11. Die Konten-Seite zeigt je Konto mit Mitglied den Link „Zur Person“ und vergibt weiter Funktionen.
12. Ohne `core.roles.read` fehlt „Was darf …?“ ganz. Ohne `core.accounts.read` fehlt „Funktion und Zugang“. Die Bereichssicht (Abteilungsleitung) ist unverändert (bestehende E2E `abteilungsleitung.spec.ts` bleibt grün).
13. `./scripts/check` ist grün (inkl. `translations_test`, `TestUILinks`, `TestWording`), `./scripts/browsercheck --core` läuft für die Personenseite ohne axe- oder CSP-Fehler, hell und dunkel.

## Sicherheit & Datenschutz
- Es gibt keine neuen Rechte und Endpunkte. Alle Prüfungen bleiben im Kern: `RolesRead` für GET, `RolesWrite` plus frische Sitzung für Änderungen, „niemand vergibt mehr, als er hat“, letzte Administration, Desktop-Sperre (`useDesktopOnly('accounts')`, wie Konten). Die Oberfläche blendet nur aus, sie erlaubt nichts zusätzlich.
- „Wer hat noch …?“ zeigt Namen nur mit `core.accounts.read`, Gruppennamen nur mit `core.groups.read` (wie `RoleOrigins`).
- Berechnete Rechte und Inhaberlisten liegen nur im Seitenzustand: kein `localStorage`, keine Logs mit Namen. Es entsteht keine neue Datenart, deshalb gibt es keine neue Löschfrist.

## Bedienung
Kein Assistent (kommt mit W2). Alle Texte laufen über i18n (de + en), Material-3-Tokens, Ziele mindestens 48 px. „Weitere Aktionen“ ist standardmäßig zu. Gefährliche Aktionen (Sperren, Löschen) laufen über die bestehenden Bestätigungsdialoge. Fehlen Daten, zeigen die Bereiche Ladezustand, Fehler und „Erneut versuchen“ wie bisher.

## Vorbild
DLRG („Beinhaltet“ in Aufgabensprache) und Planning Center (von der Stufe zu den Personen). Die Lücke „Was sieht Max?“ schließen wir mit Alltagssätzen (recherche-vereinssoftware.md, Muster 4, 8, 11).

## Später
Zielbild für „Wer hat noch diese Funktion?“ ist die Personen-Liste mit Funktionsfilter (W1d). Die eigene Sicht „Was darf ich?“ unter Mein Konto kommt später, ebenso die Abschnitte an Abteilung und Modul, die auf die Personenseite zurückverlinken (W3).
