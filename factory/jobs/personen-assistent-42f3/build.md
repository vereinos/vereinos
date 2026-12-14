# Build personen-assistent-42f3

## Runde 1
Status: FERTIG (Teil 2a, AK 1–18; Teil 2b AK 19–26 bleibt für den Folgejob)

Commits:
- c453e3d02 Invitations can give roles on redemption
- 3bf2b37f1 Add the assistant "Person einrichten" with roles in the invitation

Geändert:
- Kern:
  - `core/internal/store/migrations/0056_invite_roles.sql`: Tabelle `invite_roles` (nur Kennungen); `ON DELETE CASCADE` an der Einladung, damit Widerruf, Ersatz, Ablauf und Löschung des Mitglieds die Einträge mitnehmen.
  - `core/internal/roles/invites.go`, `scoped.go`: `MayGrantInviteTx` prüft den Eskalationsschutz (admin nur mit admin, sonst alle Rechte der Rolle; bei Abteilungsbezug die Regeln von scoped).
  - `core/internal/roles/invites.go`: `GrantInviteTx` vergibt die Rollen in der Transaktion des neuen Kontos. Gelöschte Rolle oder Abteilung, nicht mehr `scopable` und Austritt werden übersprungen und mit `invite.role_skipped` protokolliert.
  - `core/internal/auth/invite_roles.go`, `invite.go`, `external.go`, `http_accounts.go`, `auth.go`:
    - Feld `roles` an POST/GET invites, höchstens 10.
    - Mit Rollen nur mit `core.roles.write` und frischer Bestätigung.
    - Prüfung beim Erzeugen und erneut beim Einlösen, per Passkey und per externem Anbieter; dabei `409 invite_rights_changed`.
    - Prüfprotokoll `invite.create` mit `roles`.
  - `core/cmd/vos-core/invite_roles_wiring.go`, `main.go`: verdrahtet `auth.InviteRoles` mit `roles`, weil auth roles nicht importiert.
  - Go-Tests zu Erstellen, Einlösen, Eskalationsschutz, rolereach, Teilfehler/Überspringen und Transaktion: `invite_roles_test.go`, `invites_test.go`, `invite_roles_wiring_test.go`.
- Oberfläche:
  - `web/app/src/lib/person-wizard.ts` (neu) mit Test: Entwurf in sessionStorage, übersprungene Schritte, Funktionskarten, Plan und Ausführung der Schreibvorgänge (`runTasks`, nur Offenes wiederholen).
  - `web/app/src/pages/person-wizard.tsx` (neu) und `components/person-wizard/*` (neu): Assistent mit 5 Schritten (Wer, Wohin, Funktion, Zugang, Prüfen), „Später“ und „Jetzt nicht“, Teilfehler-Liste und Fertig-Ansicht mit Link bzw. QR.
  - `pages/member-new.tsx` gelöscht; `app.tsx`: Route `/neu` zeigt jetzt den Assistenten.
  - Einstiege:
    - `pages/people.tsx`: Hinweis „Fortsetzen“ für einen offenen Entwurf.
    - `pages/admin-group.tsx`: „Neue Person einrichten“, nur bei manuellen Gruppen.
    - `pages/admin-departments.tsx`: Link je Abteilung, im eigenen Bereich.
  - `components/reauth-dialog.tsx`: neues `confirm()` für eine Bestätigung vorab, statt einer Rückfrage mitten in der Folge von Schreibvorgängen.
  - `components/invite-dialog.tsx`: `IssuedInvitePanel` herausgelöst und im Assistenten wiederverwendet.
  - `components/person-rights.tsx`: `RightsBody` und `useReasonText` exportiert für „… darf dann:“ in Schritt 5. Das ist auch ein Baustein für 2b.
  - `components/person-access.tsx`: „Bekommt mit dem Zugang: …“ an einer offenen Einladung. Ein neuer Link übernimmt die Rollen nur mit `roles.write`, sonst ein Hinweis.
  - `lib/accounts.ts`: Typ `InviteRole`, `createInvite(…, roles)`.
  - `lib/auth-context.tsx`: Abmelden löscht den Entwurf.
  - `lib/help.ts`: Hilfeseite `person-einrichten` aufgenommen.
  - Locales de und en: Baum `personWizard.*`, Texte zu Einladungsrollen, `addPerson`; `members.new.*` entfernt.
  - Alte Tests an den Assistenten angepasst: `member-edit`, `member-fields`, `members-scoped-write`, `member-departments`, `desktop-only`, `invite-dialog`, `people`.
- Doku:
  - `docs/hilfe/{de,en}/person-einrichten.md` (neu, je 43 Zeilen), mit Anker je Schritt und `#teilfehler`; `hilfe_test.go` ergänzt.
  - `personen.md` und `personenseite.md` (de und en) verweisen auf die neue Seite.
  - `docs/rollen.md`: Abschnitt „Einladung mit Funktionen“ zu API, Prüfungen, Protokoll und Aufräumen; Zeile 6 der Rollenreichweite ergänzt.
  - `docs/datenschutz/anmeldung.md`: Datenart `invite_roles` mit Zweck und Frist; Protokolleinträge.
- E2E: `web/e2e/flows/core/person-einrichten.spec.ts` (neu). Die Administration richtet „Anna Neu-<Projekt>“ ein: Abteilung Turnen, eigene Kassenwart-Rolle je Projekt, Link, Bestätigung per Passkey. Anna löst den Link in einem eigenen Kontext ein; danach prüft die Spec per API und auf der Personenseite, dass das Konto die Rolle hat.

Prüfungen:
- Lokal gelaufen, alle grün:
  - `go test` für `core/internal/roles`, `core/internal/auth`, `core/cmd/vos-core` und `docs/hilfe`;
  - gofmt;
  - `pnpm typecheck` für web/app und web/e2e;
  - vitest web/app komplett: 119 Dateien, 2889 Tests;
  - e2e unit;
  - i18ncheck.
- Nicht gelaufen:
  - Das volle `./scripts/check` (Absprache: Maschine ausgelastet) macht der Orchestrator.
  - Die E2E-Spec ist nicht ausgeführt (kein Browser-Lauf möglich).

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Mail-Option bei neuen Personen gesperrt.** Der Assistent fragt laut Spec keine E-Mail ab, also kann eine neue Person keine Mail bekommen (Grund `new_person`, Hinweis auf „Link“). `inviteMailStatus` wird nur geprüft, wenn schon ein Mitglied existiert, etwa beim Fortsetzen nach einem Teilfehler.
- **Keine optionalen Angaben beim Anlegen.** E-Mail, Telefon, Anschrift usw. werden nicht mehr abgefragt; abgefragt wird nur die Mitgliedsnummer, falls das Feld eingeschaltet ist. Die übrigen Angaben kommen über „Angaben ergänzen“ (`#angaben`) in der Fertig-Ansicht. Das ist eine bewusste Folge der Spec und ändert den Weg gegenüber dem alten Formular.
- **Bestätigung vorab.** `confirm()` fragt einmal, bevor geschrieben wird, und nur wenn Vorlagen oder eine Einladung anstehen. Läuft die Bestätigung mitten in der Folge ab, fängt `withReauth` das trotzdem ab.
- **Doppeltes Anlegen ist ausgeschlossen.** Die `memberId` steht sofort im Entwurf, deshalb legt ein Neuladen oder „Erneut versuchen“ das Mitglied nie zweimal an.
- **Vorlage wird nur bei Bedarf angelegt.** Eine Vorlage für eine Funktion wird nur angelegt, wenn es die Rolle noch nicht gibt. Antwortet der Kern `409 changed`, weil jemand sie inzwischen angelegt hat, geht der Assistent weiter; der Kern prüft die Rolle beim Erzeugen der Einladung ohnehin. Dafür gibt es einen eigenen Test.
- **Rollen ohne Zugang entfallen.** Wer Funktionen wählt, aber „Kein Zugang“ nimmt, sieht in Schritt 5 einen Hinweis, dass die Funktion nicht gespeichert wird. Funktionen hängen am Konto, ohne Einladung gibt es keine.
- **Wortschatz.** Die Oberfläche sagt nur Funktion, Zugang und Administration; `vocabulary.test.ts` ist grün. `docs/rollen.md` und `docs/datenschutz` bleiben bei den technischen Begriffen Rolle und Konto, wie bisher.
- **E2E-Spec.** Sie legt pro Projekt eine eigene Rolle `kassenwart-<projekt>` mit `core.members.read` an. Die Vorlage „Kassenwart“ braucht ein Geldmodul, das der Kern-Aufbau nicht installiert. Die Mitglieder landen in Turnen, damit sie die Zählungen anderer Flows nicht stören.

## Runde 2
Status: FERTIG (weiterhin nur Teil 2a)

Commits: 89b9de912 Person wizard: review fixes (mail for new people, access, a11y)

Geändert:
- Kern:
  - `core/internal/auth/http_accounts.go`, `auth/invitemail.go`, `invitemail/invitemail.go`: `GET …/invites/mail` ohne `member_id` prüft nur das Postfach des Vereins (`reason` nur `not_configured`/`password_missing`/`null`, `address_from_scope` immer `false`, keine Adresse wird gelesen). Kleinstmögliche Änderung, damit der Assistent vor dem Anlegen weiß, ob Mail gehen kann. Bisher war die Abfrage ohne `member_id` ein 400. Dokumentiert in `docs/e-mail.md`.
  - `auth/invite.go`, `auth/invite_roles.go`: `ListInvites` liest die Rollen aller offenen Einladungen mit einer einzigen Abfrage (`openInviteRoles`, JOIN auf `invitations`, gruppiert nach `invite_id`). Die Kommentare an `InviteFinish` und `externalInvite` sind neu umbrochen.
  - Tests:
    - `auth/external_test.go` `TestExternalInviteWithRoles`: Einlösen über einen externen Anbieter vergibt die Rolle. Bei Rechteverlust gibt es `invite_rights_changed`, kein Konto, keine `external_identities`-Zeile, keine Zuordnung; Einladung und `invite_roles` bleiben.
    - `invitemail_test.go` (beide Pakete): Abfrage nur nach dem Postfach.
- Oberfläche:
  - `pages/person-wizard.tsx`, `components/person-wizard/step-access.tsx`:
    - Wird „Einladung per E-Mail“ gewählt, erscheint unter der Karte das Pflichtfeld „E-Mail-Adresse“, geprüft auf leer und auf offensichtlich falsches Format. Die Adresse liegt nur im React-State, nie im Entwurf und nie in Logs. Sie geht als `email` mit `createMember` an den Kern; die Einladung geht dann mit `send_mail` über den vorhandenen Weg, die Rückmeldung zeigt `IssuedInvitePanel`.
    - Gesperrt ist die Karte mit Grund, wenn das Postfach fehlt (`not_configured`/`password_missing`), wenn das Feld E-Mail im Verein aus ist (`no_email_field`) oder wenn die Abfrage scheitert (`unknown`); während des Ladens steht „Wird geprüft …“.
    - Nach „Später“ fragt der Assistent die Adresse erneut. Wer bei Schritt 5 fortsetzt, landet beim Einrichten wieder in Schritt 4.
    - Lehnt der Kern die Adresse ab (`fields.email`), geht es zurück zu Schritt 4, der Fehler steht am Feld.
    - Ein schon angelegtes Mitglied (Fortsetzen nach Teilfehler) fragt wie bisher den Status je Mitglied.
  - Schritt 4:
    - Die Wahl heißt „Noch keinen Zugang einrichten“; der Abbruchknopf behält „Jetzt nicht“.
    - Ist eine Funktion gewählt und kein Zugang, erscheint schon hier der Hinweis `personWizard.rolesWithoutAccess`, ehrlich formuliert: Die Funktion wird später auf der Personenseite mit „Funktion vergeben“ vergeben, sobald ein Zugang da ist. Das gibt es heute schon (`person-access.tsx`, `people.access.assign`).
    - „Weiter“ ohne Wahl: Neben dem Knopf steht der Grund als `aria-describedby`, dazu `aria-disabled:opacity-38`. Ein Druck setzt `stepError` („Bitte wähle, wie die Person Zugang bekommt.“) und fokussiert das erste wählbare Radio.
  - `step-check.tsx`: Gleicher Hinweis mit Namen der Funktionen und Knopf „Zugang wählen“, der zu Schritt 4 springt.
  - Teilfehler: Der ganze Block `data-wizard-failure` ist `role="alert"` mit `tabIndex=-1` und bekommt den Fokus.
  - Fortschritt: Die Live-Region ist entfernt, der Fokus auf der neuen h1 reicht. Selektor dafür: `data-wizard-progress`.
  - `step-roles.tsx`: „Keine besondere Funktion“ ist ein Radio (Wählen setzt die übrigen zurück). `noneText` sagt, dass die Wahl mit einer Funktion endet.
  - `step-where.tsx`:
    - Scheitert das Laden von Abteilungen oder Gruppen, erscheint „…ließen sich gerade nicht laden“ mit „Erneut versuchen“ statt „Der Verein hat noch keine …“.
    - Erklärsatz zu Gruppen von Hand und mit Regel.
    - `members.new.*` ist nach `personWizard.where.scopeIntro`/`noDepartment` gewandert; `members.new` ist aus de/en entfernt (die anderen Sprachen hatten es nicht).
  - `step-who.tsx`: „Person schon da?“ schreibt vor dem Verlassen den Entwurf wie „Später“. Die 48 px hatte der Link schon: `textLinkClass` enthält `inline-flex min-h-12 items-center`.
  - Fertig-Ansicht: Unter dem Link steht `personWizard.done.linkOnce` („Bitte kopiere den Link jetzt … erzeugst du auf der Personenseite einen neuen“).
  - `lib/auth-context.tsx`: Eine neue Anmeldung im Tab (Zweig `!signedIn.current` in `refresh`) verwirft den Entwurf. Ein Test steht in `desktop-only.test.tsx` neben dem Abmelde-Test.
  - `lib/accounts.ts`: `inviteMailStatus(null)` für die Abfrage nur nach dem Postfach.
  - Texte de/en: `where.nothing` lautet jetzt „Du kannst gleich weitermachen.“; `access.none`, `access.email*`, `access.choose*`, `mailBlocked.no_email_field|unknown|loading` sind neu, `rolesWithoutAccess`, `check.chooseAccess`, `check.mailTo`, `done.linkOnce` ebenfalls; `mailBlocked.new_person` und `check.rolesDropped` sind entfallen.
- Tests: `person-wizard.test.tsx` hat 5 neue Tests (Mail für neue Person samt „Später“, Adresse nicht ohne Mail, Postfach fehlt, Adresse abgelehnt, Ladefehler in Schritt 2) und angepasste Prüfungen (Hinweis und Fokus bei „Weiter“, Alert und Fokus beim Teilfehler, Hinweis in Schritt 4, „Zugang wählen“, `linkOnce`).
- E2E:
  - `abteilungsleitung.spec.ts` (AK 14): `addMember` geht durch den Assistenten. Er prüft Pflichtabteilung und Bereich, „Schritt 5 von 5“, beide übersprungenen Schritte mit Grund, „Einrichten“ ohne Passkey, die Fertig-Ansicht und „Zur Personenseite“.
  - `personenseite.spec.ts`: durch alle Schritte mit „Noch keinen Zugang einrichten“, dann „Zur Personenseite“.
  - `person-einrichten.spec.ts`: Radio statt Checkbox; prüft die Meldung bei „Weiter“ ohne Wahl.
  - `grep -rn "members\.new\." web` ist leer.
- Doku:
  - `docs/rollen.md`: Verweis auf `pages/person-wizard.tsx`, früher `member-new.tsx`.
  - `docs/e-mail.md`: Vorab-Abfrage ohne `member_id`.
  - `docs/hilfe/{de,en}/person-einrichten.md` (je 43 Zeilen):
    - E-Mail in Schritt 4.
    - „Noch keinen Zugang einrichten“ und „Funktion vergeben“ später.
    - Rechtenamen ersetzt durch „Wer … nicht darf, sieht den Schritt nicht“.
    - Erklärung der Gruppen.
    - Link nur jetzt.
    - Neue Anmeldung verwirft den Entwurf.

Prüfungen (Absprache: kein volles ./scripts/check):
- `go test` für `core/internal/auth`, `core/internal/invitemail`, `core/internal/roles`, `core/cmd/vos-core` und `docs/hilfe`: grün.
- `gofmt -l core docs`: leer.
- `go vet` für auth und invitemail: grün.
- `pnpm typecheck` (alle Pakete): grün.
- vitest web/app komplett: 119 Dateien, 2897 Tests, grün, darunter `vocabulary.test.ts`.
- e2e unit: grün.
- i18ncheck: Exit 0.
- Die E2E-Flows sind nicht ausgeführt (kein Browserlauf).

Review-Punkte:
- Code 1 (hoch), E2E-Specs: behoben (siehe E2E).
- Code 2, `members.new` als Rest: behoben.
- Code 3, `rollen.md:426`: behoben.
- Code 4, N+1: behoben (eine Abfrage).
- Code 5, Umbruch: behoben.
- UX 1 (mittel), Mail für neue Personen: behoben. Kernänderung: Abfrage ohne `member_id`.
- UX 2, Gleichnamigkeit „Jetzt nicht“: behoben.
- UX 3, Hinweis schon in Schritt 4 und „Zugang wählen“: behoben, Text ehrlich, Weg heute über die Personenseite.
- UX 4, Grund neben „Weiter“: behoben.
- UX 5, Erklärsätze und Rechtenamen: behoben, in Schritt 2 und in der Hilfe.
- UX 6, `where.nothing`: behoben.
- UX 7, Link nur jetzt: behoben, auf der Abschlussseite.
- UX „Lade-/Fehlerzustand Schritt 3“: nicht geändert. Vorlagen laufen über das gemeinsame Laden mit „Wird geladen …“. Scheitern sie, fehlen nur die Vorlagenkarten, die vorhandenen Funktionen bleiben. Eine eigene Meldung dafür würde ich als Folge sehen.
- UI 1 (mittel), „Weiter“ ohne Wahl: behoben.
- UI 2 (mittel), Teilfehler als Alert mit Fokus: behoben.
- UI 3, Radio: behoben.
- UI 4, gesperrte Karten: nur beobachten, unverändert.
- UI 5, doppelte Ansage: behoben.
- UI 6, Ladefehler mit Wiederholen: behoben.
- UI 7, 48 px: war schon erfüllt, über `textLinkClass`. Der Entwurf wird beim Verlassen über den Link jetzt geschrieben.
- UI 8, Passkey-Dialog: nur im Browsercheck prüfbar, unverändert.
- Security 1, Entwurf bei neuer Anmeldung: behoben (verwerfen in `refresh`).
- Security 2, Test für den externen Weg: behoben.

Hinweise für Reviewer:
- Kernänderung `GET …/invites/mail` ohne `member_id`: Sie verrät nur, ob das Postfach bereit ist, und braucht wie bisher `core.accounts.invite`. Ein leerer `member_id` war vorher 400; ein ungültiger bleibt 400.
- Die E-Mail-Adresse wird bei „Einladung per E-Mail“ als normale Mitgliedsangabe gespeichert. Für sie gelten Zweck und Frist der Mitgliedsdaten. `docs/datenschutz` ist nicht geändert, weil keine neue Datenart entsteht.
- Ein schon angelegtes Mitglied (Fortsetzen mit `memberId`) fragt keine Adresse ab, sondern den Status je Mitglied wie bisher.
- `loadFailed` ist wahr, wenn `listDepartments` scheitert oder, bei `core.groups.write`, `listGroups`. Ein Konto ganz ohne Leserecht für Abteilungen sähe dann „ließen sich nicht laden“. Nach meinem Stand lesen alle Konten mit `core.members.write` Abteilungen.
- Neue Anmeldung: Auch dieselbe Person verliert nach Ablauf und neuer Anmeldung im selben Tab ihren Entwurf. Ich habe Sicherheit vor Bequemlichkeit gestellt; die Alternative wäre die Konto-ID im Entwurf.
- AK 15: `./scripts/browsercheck --core` und die E2E-Flows muss weiterhin der Orchestrator laufen lassen.
