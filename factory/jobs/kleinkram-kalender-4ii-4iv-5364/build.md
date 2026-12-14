## Runde 1
Status: FERTIG
Commits: 8c1be4e4 Tidy review leftovers: calendar, department scope 4-ii and 4-iv; f5270033 Keep the whole choice row as target for blocked radios
Geändert:
- `core/internal/calendar/calendar.go`: `Event.To` (Zielgruppe, nur intern), `selectEvent`/`query` lesen `audience`, `account_id`, `role_id`.
- `core/internal/calendar/http.go`: Liste setzt `editable` für Termine mit Zielgruppe `account` nur mit `core.accounts.read`; das Recht wird höchstens einmal je Anfrage gefragt und nur, wenn ein solcher Kern-Termin in der Liste steht (und das Konto `core.calendar.manage` hat).
- `core/internal/calendar/manage.go`: `CoreEventByID` mit einer Abfrage und gibt `Event` zurück; der Typ `CoreEvent` entfällt (wurde nur dort genutzt, `To` steckt jetzt in `Event`).
- `core/internal/calendar/manage_test.go`: `TestManageEditablePersonal` (AK 1, zählt die Frage nach `core.accounts.read`: 1 mit persönlichem Termin, 0 ohne), `TestEventJSONHidesAudience` (Konto-/Rollen-ID nie in `toEventJSON`).
- `core/internal/access/access.go`: neue Schnittstelle `access.Scoper`; `core/internal/roles/roles.go`: `var _ access.Scoper = (*Service)(nil)`; `core/cmd/vos-core/main.go`: Zusicherung `topbar.Scoper` entfernt.
- `core/internal/topbar/topbar.go`: Bereichsprüfung in `admin()` je Konto 30 s gemerkt (`ScopeCacheTTL`, `ScopeCacheMax` = 1000; voll → erst abgelaufene raus, sonst leeren; Fehler nicht gemerkt; `Options.Now` für die Uhr). Vereinsweite Prüfung ohne Zwischenspeicher.
- `core/internal/topbar/admin_test.go`: `TestAdminEntryScopeCache` (einmal fragen, nach 30 s erneut, Fehler nicht gemerkt), `TestAdminEntryScopeCacheBounded` (1500 Konten, nie über 1000 Einträge).
- `core/internal/members/scope.go`: Kommentar zu `changeable` neu umbrochen.
- `web/app/src/components/department-dialogs.tsx` `ChoiceList`: gesperrte Option bekommt `aria-labelledby` (nur der Text) und `aria-describedby` (Hinweis, IDs aus `useId`). Aussehen unverändert.
- `web/app/src/components/account-roles.tsx` + Locales: `roles.assign.departmentHint` gekürzt, neuer Schlüssel `roles.assign.departmentWay`, nur bei Rollen mit `core.members.read` (auch in `aria-describedby` der Auswahl).
- `web/app/src/pages/member-edit.tsx`: Hinweis der Leseansicht als `role="note"`-Box (`text-body-medium`, `bg-secondary-container`) oben im Abschnitt.
- `web/app/src/pages/member-new.tsx` + Locales: im Bereich Hinweis `members.new.noDepartment` mit „Erneut versuchen“ (`members.list.retry`), wenn die Abteilungsliste scheitert oder keine Abteilung des Schreibbereichs enthält; nicht während des Ladens.
- Locales: `accounts.inviteDialog.addressFromScope` (de/en) nennt den Ort („Du findest sie in den Angaben des Mitglieds.“).
- Tests Oberfläche: `calendar.test.tsx` (AK 3), `account-roles-scoped.test.tsx` (AK 5), `members-scoped-write.test.tsx` (AK 8, 9), `invite-dialog.test.tsx`/`member-access.test.tsx` (AK 11), `admin-departments.test.tsx` an die neue Benennung angepasst.
- Doku: `docs/hilfe/{de,en}/kalender.md` (Satz zu „Konten sehen“), „Mitglied anlegen“/„Add member“ in `docs/hilfe/{de,en}/abteilungen.md`, `mitglieder-angaben.md`, `docs/mitglieder.md`, `docs/abteilungen.md`, zusätzlich `docs/rollen.md` (Seite „Mitglied anlegen“); `docs/kalender.md` (editable), `docs/rollen.md` (Zwischenspeicher, Weg-Satz), `docs/browserpruefung.md` (geänderte Texte in `core/abteilungsleitung` und `core/einladung`).
Prüfungen: ./scripts/check – grün. `./scripts/browsercheck --core --flow …`: `core/abteilungsleitung`, `core/kalender`, `core/abteilungen`, `core/gruppen`, `core/einladung` je Exit 0 (alle vier Projekte grün).
Review-Punkte: – (Runde 1)
Hinweise für Reviewer:
- AK 3 verlangt `toHaveAccessibleDescription`. `@testing-library/jest-dom` ist nicht im Projekt und eine neue Abhängigkeit ist ausgeschlossen; der Test prüft Name (über `aria-labelledby`) und Beschreibung (über `aria-describedby`) deshalb direkt am DOM, mit denselben Erwartungen.
- `ChoiceList`: Der erste Ansatz (Hinweis außerhalb des `<label>`) ließ die Zeile bei 360 px unter 48 px fallen (browsercheck `core/abteilungen`: erst das Label, dann das Radio selbst 20 px). Deshalb bleibt die ganze Zeile ein `<label>`; den Namen setzt `aria-labelledby` auf den Text, das hat im Namensalgorithmus Vorrang vor dem umgebenden Label. Der Hinweis ist so nicht Teil des Namens, aber Beschreibung, und im Lesemodus einmal sichtbar lesbar. Aussehen und Zielgröße wie vorher.
- `editable` in der Liste ist nur Anzeige; PUT/DELETE/GET prüfen weiter selbst (404 ohne `core.accounts.read`).
- AK 2 (eine SQL-Anweisung) ist strukturell erfüllt (`CoreEventByID` ruft nur noch `s.query`); einen Zähler für SQL-Anweisungen gibt es im Testaufbau nicht.
- Topbar: Uhr läuft rückwärts → Eintrag gilt weiter als frisch, höchstens bis die Uhr wieder 30 s weiter ist; nur Anzeige.
- `docs/rollen.md` Z. 394 nannte die Seite „Neues Mitglied“; außerhalb der in der Spec genannten Dateien, aber derselbe Knopf, daher mit angepasst. `docs/import.md`/`konzept-vereinsstruktur.md` meinen ein neues Mitglied, nicht den Knopf, und bleiben.
