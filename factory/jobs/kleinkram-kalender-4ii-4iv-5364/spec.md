# Kleinkram aus den Reviews: Kalender, Vereinsstruktur 4-ii und 4-iv

## Ziel
In den Reviews zu `kalender-termine-5717`, `vereinsstruktur-4ii-oberflaeche-ead7` und `vereinsstruktur-4iv-oberflaeche-cdd4` sind niedrige Befunde liegen geblieben: ein Knopf, der dann mit 404 endet, Hinweise, die zu klein oder zu lang sind, ein Pflichtfeld ohne Erklärung und doppelte Abfragen. Dieser Job räumt sie in einem Durchgang auf. Neue Funktionen kommen nicht dazu.

## Umfang
**Kalender (Kern, `core/internal/calendar`)**
- `selectEvent`/`query` lesen zusätzlich `audience`, `account_id` und `role_id`. `Event` bekommt ein internes Feld für die Zielgruppe (z. B. `To Recipient`), das nie in `eventJSON`, iCal oder den Export geht.
- `http.go` (Liste, ca. Z. 151–160): `editable` ist für Termine mit Zielgruppe `account` nur dann `true`, wenn das Konto auch `core.accounts.read` hat. Das Recht wird höchstens einmal je Anfrage gefragt, und nur, wenn ein solcher Termin in der Liste steht.
- `manage.go` `CoreEventByID`: kommt mit **einer** Abfrage aus, die zweite `QueryRowContext` fällt weg.
- `web/app/src/components/department-dialogs.tsx` `ChoiceList`: Der Hinweis `blocked` hängt per `aria-describedby` (mit `useId`) am Radio und steht außerhalb des `<label>`-Namens. Das Aussehen bleibt gleich. Das gilt für alle Aufrufer (Kalender, Gruppen, Abteilungen).
- Hilfe `docs/hilfe/{de,en}/kalender.md`: ein Satz, dass Termine für eine einzelne Person nur mit „Konten sehen“ in der Pflege erscheinen und änderbar sind.

**Vereinsstruktur 4-ii**
- `roles.assign.departmentHint` (de/en) wird kürzer: „Gilt auch für alle Unterabteilungen.“ Den Weg „Apps → Verwaltung → Mitglieder“ zeigt `account-roles.tsx` als eigenen, kurzen Satz (neuer Schlüssel), und zwar nur, wenn die gewählte Rolle `core.members.read` enthält.
- `core/internal/topbar`: Das Ergebnis der Bereichsprüfung in `admin()` (Schleife über `ScopedAdminRights`) wird je Konto **30 s** zwischengespeichert. Die Annahmen dazu: Es gilt höchstens für 1000 Konten. Ist der Speicher voll, fliegen zuerst die abgelaufenen Einträge raus, sonst wird er geleert. Fehler werden nicht gespeichert. Die Uhr lässt sich im Test einspeisen. Die vereinsweite Prüfung (`AdminRights`/`HasRight`) bleibt ohne Zwischenspeicher.
- Die Schnittstelle `Scoper` wandert als `access.Scoper` nach `core/internal/access`. `topbar` nutzt sie. In `core/internal/roles` steht neben `Service` `var _ access.Scoper = (*Service)(nil)`, so wie schon `access.ModuleViewer` in `roles.go:450`. Die Zusicherung in `core/cmd/vos-core/main.go` (ca. Z. 1140) fällt weg.

**Vereinsstruktur 4-iv**
- `member-edit.tsx` `MemberReadOnly`: Die Sätze `members.scope.notEditable`/`readOnly` stehen als Hinweisbox (`role="note"`, `text-body-medium`, Token-Farben) **oben** im Abschnitt, vor der Liste.
- `member-new.tsx`: Im Bereich (`scoped`) zeigt die Seite nach dem Laden einen eigenen Hinweis mit dem Knopf „Erneut versuchen“, wenn die Abteilungsliste nicht geladen werden konnte oder keine Abteilung des Schreibbereichs enthält. Neue Schlüssel in de/en, z. B. „Für deinen Bereich gibt es gerade keine Abteilung zur Auswahl.“ Während des Ladens erscheint der Hinweis nicht. „Anlegen“ bleibt wie bisher gesperrt.
- Begriff: Die Oberfläche bleibt bei „Mitglied anlegen“/„Add member“. Wo die Hilfe (`docs/hilfe/{de,en}/abteilungen.md`, `mitglieder-angaben.md`) und `docs/mitglieder.md`/`docs/abteilungen.md` den Knopf „Neues Mitglied“/„New member“ nennen, steht künftig „Mitglied anlegen“/„Add member“.
- `members.addressFromScope`/Invite (de/en) nennt den Ort: „… Du findest sie in den Angaben des Mitglieds. Prüfe sie, bevor du den Link schickst.“
- `core/internal/members/scope.go`: Der Kommentar zu `changeable` wird neu umbrochen.

Keine Migration, keine neue Abhängigkeit, keine Änderung an Verträgen in `sdk/`.

## Nicht im Umfang
- `web/ui` (das Select-Bauteil baut K5-ii-c parallel). Modul-Images ändern sich nicht.
- „Rückgängig“ statt Rückfrage beim Löschen eines Termins.
- Die „später“-Punkte aus 4-iv: `next-number` im Bereich, Austritt im Bereich, Adresshinweis am Mitglied.
- Andere Review-Befunde (Monatsraster `-mx-3`, Icon-Größe, `message` lokalisieren usw.).

## Akzeptanzkriterien
1. Go-Test: Ein Konto mit `core.calendar.manage` ohne `core.accounts.read` ist selbst Ziel eines persönlichen Kern-Termins. `GET /api/v1/calendar` liefert diesen Termin mit `editable: false` und einen Kern-Termin für alle mit `editable: true`. Mit `core.accounts.read` sind beide `true`.
2. `CoreEventByID` setzt nur eine SQL-Anweisung ab (Review). Die bestehenden Tests `TestManage*`/`TestManageInvalid` bleiben grün, und Liste, iCal und Export enthalten weiter keine Konto- oder Rollen-ID.
3. Vitest (`calendar.test.tsx` oder ein Test für `ChoiceList`): Der zugängliche Name des gesperrten Radios „Eine Person“ enthält den Hinweis nicht. `toHaveAccessibleDescription` liefert „Nur mit dem Recht „Konten sehen“.“
4. `docs/hilfe/de/kalender.md` und `en/kalender.md` enthalten den Satz zu „Konten sehen“. `docs/hilfe` `translations_test` ist grün.
5. Vitest `account-roles`: Bei einer Rolle ohne `core.members.read` erscheint nur „Gilt auch für alle Unterabteilungen.“, mit dem Recht zusätzlich der Weg-Satz. Beide Texte gibt es in de und en.
6. Go-Test `topbar`: Zwei Aufrufe innerhalb von 30 s fragen `Scope` nur einmal, nach 30 s (eingespeiste Uhr) erneut. Nach einem `Scope`-Fehler fragt der nächste Aufruf neu. Mehr als 1000 Konten lassen den Speicher nicht über 1000 Einträge wachsen.
7. `access.Scoper` existiert, `roles` sichert sie beim Übersetzen zu, `main.go` enthält `topbar.Scoper` nicht mehr (grep). `go build ./...` ist grün.
8. Vitest `members-scoped-write`: In der Leseansicht steht der Hinweis als `role="note"` vor der Liste `dl` und hat die Klasse `text-body-medium`.
9. Vitest `members-scoped-write`: Im Bereich führen eine fehlgeschlagene `listDepartments` und eine Liste ohne Abteilung des Bereichs jeweils zum neuen Hinweis. „Erneut versuchen“ lädt neu, danach ist die Abteilung wählbar. Beim Laden erscheint kein Hinweis.
10. `grep -rn "Neues Mitglied\|New member" docs/hilfe docs/mitglieder.md docs/abteilungen.md` findet nichts mehr, was den Knopf meint.
11. Vitest im Einladungsdialog: Bei `addressFromScope` enthält der Hinweis „in den Angaben des Mitglieds“ (de) bzw. das englische Gegenstück.
12. `./scripts/check` ist grün. `./scripts/browsercheck --core` meldet für `core/abteilungsleitung` und den Kalender-Ablauf Exit 0. `browserpruefung.md` ist angepasst, wo sich Texte ändern.

## Sicherheit & Datenschutz
- `editable` ist nur Anzeige. Der Server prüft PUT/DELETE weiter selbst (404 ohne `core.accounts.read`). Die neuen Felder in `Event` verlassen den Kern nie, deshalb ist ein Test nötig, dass `toEventJSON` sie nicht ausgibt.
- Topbar-Zwischenspeicher: Der Schlüssel ist die Konto-ID, gespeichert wird nur ein Bit (Kachel ja/nein), im Speicher und ohne Log. Wird ein Recht entzogen, bleibt die Kachel höchstens 30 s länger sichtbar. Das ist vertretbar, weil die Kachel keinen Zugriff gibt und jede Seite selbst prüft. Fehler führen weiter dazu, dass die Kachel fehlt (fail-closed).
- `access.Scoper` ist ein Kern-Paket und für Module nicht erreichbar. Die Modulgrenzen bleiben unverändert.
- Keine neuen personenbezogenen Daten, keine neuen Endpunkte, keine Änderung der Löschfristen.

## Bedienung
Es kommt kein Assistent dazu. Alle neuen oder geänderten Texte laufen über i18n (de + en) und sprechen per du, ohne Fehlercodes. Hinweise nennen nie einen Grund für ein einzelnes Mitglied. „Erneut versuchen“ nutzt den bestehenden Schlüssel `members.list.retry`, wenn er passt.

## Später
- „Rückgängig“ in der Statusmeldung statt Rückfrage beim Löschen eines Termins.
- 4-iv: Nummernvorschlag im Bereich, Austritt im Bereich, Adresshinweis am Mitglied.
