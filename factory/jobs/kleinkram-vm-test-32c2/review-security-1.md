# Security-Review Runde 1
## Befunde
Keine.

## Ohne Befund geprüft
- Zugriff `POST /api/v1/members/self`: `rightFor` verlangt `members.write` für alle Nicht-GET-Anfragen, `ServeHTTP` prüft das auf dem Server vor dem Mux. Gebunden wird nur `principal(r).ID`, also `sess.AccountID` der Sitzung. Der Body wird mit `DisallowUnknownFields` dekodiert, ein `account_id` im Body ergibt 400 (Test vorhanden). Kein IDOR.
- `session_required`: Jede Anfrage mit `Authorization`-Header wird abgelehnt. Das betrifft CLI-Bearer und auch Terminal-Sitzungen über core.sock (`terminalSession` setzt den Header voraus). Module erreichen `/api/v1/members` nicht. Eingeschränkte Sitzungen (fehlender zweiter Faktor) liefert `Identify` als nicht angemeldet.
- CSRF: `findSession` prüft bei unsicheren Methoden den Origin, `decode` verlangt `application/json`. Größenlimit über `MaxBytesReader(maxBody)`.
- Transaktion und Missbrauch: Mitglied, `member.create` und `account.member_link` liegen in einer Transaktion. `UPDATE … WHERE member_id IS NULL AND disabled_at IS NULL AND member_erased_at IS NULL` mit Prüfung der betroffenen Zeilen. Bei 0 Zeilen gibt es ein Rollback ohne verwaistes Mitglied und ohne Audit-Eintrag (Test zählt beides). Parallele Aufrufe laufen bei SQLite nacheinander, der zweite bekommt 0 Zeilen. Gesperrte Konten und Konten mit gelöschtem Mitglied lassen sich nicht neu binden. Damit ist die Kennzeichnung `member_erased_at` nicht umgehbar.
- Rechteausweitung: Das neue Mitglied hat keine Abteilungs- oder Rollenzuordnung. Das Binden gibt nur die eigenen Mitgliedsfunktionen (Postfach). Danach greifen die Schutz-Trigger für den letzten Admin (0026/0036) und machen das System strenger, nicht lockerer. Wer `members.write` hat, konnte schon vorher Mitglieder anlegen.
- Modulgrenze: `members` kennt `accounts` nicht. Der Hook wird in `vos-core/leave.go` verdrahtet, `ErrMemberLinked` wird auf `ErrAccountHasMember` (409) abgebildet. Fehlt der Hook, schlägt der Aufruf fehl (fail-closed, Test vorhanden).
- DSGVO: Nur Vorname, Nachname und Eintrittsdatum. Die Datenart „Mitglied“ hat Zweck und Löschfrist schon, `/vos/export` und Löschung sind über den bestehenden Mitgliederpfad abgedeckt. Audit-Details enthalten nur IDs (`member` = Mitglieds-ID), keine Namen. Keine neuen Log-Ausgaben mit Personendaten. Der Assistentenschritt ist opt-in: „Später“ und „Jetzt nicht“ legen nichts an. `auth/status` und die Sign-in-Antworten geben nur das Flag `member` (bool) aus, keine Mitglieds-ID.
- Club-Schrittumrechnung (`storedStep`/`apiStep`): Die Validierung erlaubt 0–4. Gespeichert wird höchstens 3, innerhalb von `CHECK (0..3)`. Keine Injection, parametrisierte Abfrage.
- Push/Brave (nur Oberfläche): kein `innerHTML`, `isBrave` mit Fehlerfang. Die Hilfe nennt Google als Zustelldienst bei Brave.
- packaging: `postinst` unterdrückt „Next steps“ nur bei gesetztem `VOS_INSTALL_SH`. `install.sh` nimmt nur die bestehenden Variablen `$domain` und `$name`, quotiert in `printf`/`echo`. Keine neue Shell-Interpolation von Eingaben, keine Geheimnisse in der Ausgabe.
- Lieferkette: keine neuen Abhängigkeiten.
- Tests: `go test` für members, auth, club, vos-core und packaging grün.

Urteil: OK
