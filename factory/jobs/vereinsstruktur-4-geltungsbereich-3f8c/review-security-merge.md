# Security-Review Runde merge (322a387, Merge mit K4 Stammdaten)
## Befunde
Keine.
## Ohne Befund geprüft
- `members/scope.go` `authorize`: Der Rückfall auf ClubWrite greift nur bei `ErrForbidden` und nur für den exakten Pfad `GET|HEAD /vos/members/fields`. Er liefert `access.Scope{}`, nicht `All`. Würde eine Anfrage trotzdem auf list/get geroutet (Pfadkodierung), ergeben `limitList` (Scoped ohne Abteilungen, also `inScope` leer) und `visible` (404) kein Mitglied. Andere Fehler wie unauthenticated oder interne Fehler werden ohne Rückfall weitergereicht. Fehlt beides, ist die Antwort `ForbiddenAny(MembersRead, ClubWrite)`.
- `members/http.go` `ServeHTTP`: Principal und Bereich kommen in den Kontext. Alle Schreibmethoden, `next-number` (MembersWrite) und `fields`-PUT/wizard (ClubWrite) laufen über `h.auth.Authorize`, also nur vereinsweit, und werden in `require` noch einmal geprüft. Ein Bereich öffnet keinen Schreibweg.
- K4-Felder mit Bereich: `toJSON` läuft in list/get erst nach `limitList`/`visible`. E-Mail, Telefon und Adresse sehen deshalb nur Mitglieder im Bereich. Ein fremdes Mitglied gibt 404 wie ein unbekanntes. Abteilungsfremde Filter (`department` außerhalb → 400 unknown), `group` und `status=left|all` geben mit Bereich 403.
- Geburtsdatum: `mayBirthDate` nutzt `Authorize` (`HasRight`, ohne Bereichs-Zuweisungen). `roles.Scope` gibt für nicht scopable Rechte einen leeren Bereich zurück. `scopable` enthält nur `members.read` und `members.write`. Zuweisung und Rechteänderung einer Rolle mit `core.members.birthdate` werden mit `not_scopable` abgelehnt (Test `TestScopedOpensNoBirthDateThroughHandler`). Kein Weg öffnet `birth_date` über einen Bereich.
- `joined_on`-Orakel: `Service.Update` lehnt jedes frühere `joined_on` ohne Geburtsdatum-Recht mit `403 core.members.birthdate` ab, unabhängig vom gespeicherten Datum. Eine reine Bereichsrolle scheitert schon früher an `403 core.members.write`. `TestScopedJoinedOnNoBirthDateOracleThroughHandler` prüft beide Fälle, außerdem den Gegenfall beim Admin (`after_joined`) und dass `joined_on` unverändert bleibt.
- `GET /vos/members/fields` mit Bereich gibt nur die eingeschalteten Felder und `birth_date_allowed` des Aufrufers zurück, keine Mitgliederdaten. `next-number` braucht vereinsweit `members.write`, daher erfährt ein reiner Bereichsinhaber nichts über die Nummernvergabe fremder Mitglieder.
- `departments`-Ausgaben enthalten keine K4-Felder. `Cache-Control: no-store` bleibt gesetzt.
- Migrationen: Der Platzhalter `0045_reserved.sql` ist entfernt, `0045_member_details` von main und `0046_scoped_roles` (Trigger, nur scopable Rechte) sind konsistent.
- Keine neuen Abhängigkeiten, keine Geheimnisse, keine personenbezogenen Daten in den Logs (`fail` loggt nur die ID).
- Tests: `go test ./core/internal/members ./core/internal/roles ./core/cmd/vos-core -run 'Scope|Field|Birth|Joined|Next'` grün.
Urteil: OK
