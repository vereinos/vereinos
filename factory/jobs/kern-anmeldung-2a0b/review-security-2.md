# Security-Review Runde 2

Geprüft: Schritt 2 der Spec, also der Merge `0737311` (main mit #4, Umbenennung `0004_accounts.sql` → `0005_accounts.sql`) sowie `5d930bc` (Verdrahtung in `core/cmd/vos-core/main.go`) und `e7c0e70` (nur aria-Text). Gegenüber `main` sind `access` und `roles` unverändert, `go.mod`/`go.sum` und die npm-Abhängigkeiten seit Runde 1 ebenfalls.

Die eigenen Angriffstests liefen über den echten `newCore`/`newHandler` in einer Kopie im Scratchpad (`attack_test.go`, `attack2_test.go`, nicht im Worktree). Außerdem liefen `go vet ./...` und `go test ./...`, beide grün.

## Befunde
1. [niedrig] core/internal/auth/passkey.go:143 (Hook aus core/cmd/vos-core/main.go:149) – Das Konto wird committet, bevor `Assign` in einer eigenen Transaktion läuft. Stirbt der Prozess genau dazwischen (Absturz, SIGKILL, Stromausfall) oder scheitern `Assign` und `revertSetup` beide, bleibt ein Konto ohne Rolle zurück. Im Test nachgestellt: Nach dem Neustart wird kein Einmal-Code erzeugt, `/setup/begin` antwortet 409, die Anmeldung mit dem Passkey liefert 200, aber Mitglieder- und Rollen-API antworten dauerhaft 403. Die Instanz ist damit ohne manuellen DB-Eingriff gesperrt. Das ist fail-closed und gibt keine Daten preis. Bei einer frischen Instanz hilft auch das Löschen von `core.db`. → Im Backlog-Eintrag #36 (`vos-core recover`) ausdrücklich aufnehmen, dass `recover` auch einem Konto ohne Rolle wieder `admin` zuweist. Optional in `newCore`: Gibt es Konten, aber niemanden mit `admin`, beim Start eine WARN-Zeile mit Hinweis ausgeben.
2. [niedrig] core/internal/roles/roles.go:651 (`keepAnAdmin`) mit roles.go:407 (`assign` prüft nur das Muster) – Nach der Verdrahtung sind Principals Konten. Die Rollen-API nimmt aber jede Kennung an, die zum Muster passt, auch eine ohne Konto. Weitere Konten anzulegen ist nicht im Umfang, also kann jede `admin`-Zuweisung an einen anderen Principal nur eine Kennung ohne Konto treffen. Fehlerfall, so auch in `TestSignedInAdminUsesMemberAndRoleAPI` ausgeführt: Der Admin gibt `admin` an eine Kennung ohne Konto (z. B. durch einen Tippfehler) und entzieht sich dann selbst `admin`. Die Prüfung `last_admin` zählt dabei 2 und lässt das durch. Ergebnis: Kein Konto hat mehr `admin`, die Instanz ist dauerhaft gesperrt, denn Setup antwortet 409 und es gibt keine Wiederherstellung. Die Spec verbietet Änderungen an `roles`. → Folgejob: `roles` bekommt einen Principal-Resolver, den `main` mit `auth` verdrahtet. `AssignAs` lehnt unbekannte Principals mit 400/404 ab, `keepAnAdmin` zählt nur existierende Principals. Bis dahin in `docs/rollen.md` darauf hinweisen.
3. [niedrig] core/internal/members/http.go:54 – Die Mitglieder-API verwirft den Principal aus `Authorize`, und `members` schreibt nichts ins Prüfprotokoll. Bisher war die API gesperrt. Ab jetzt ändern angemeldete Konten personenbezogene Daten (anlegen, ändern, austreten), ohne dass festgehalten wird, wer das getan hat. `docs/datenschutz/pruefprotokoll.md` nennt `member.create` aber als Beispielaktion. Fehlerfall: Bei einer Auskunft nach Art. 15 oder einer Prüfung nach Art. 5 Abs. 2 liefert `ListBySubject(<mitglied-id>)` keinen Eintrag zu einer Änderung. Solange es nur ein Konto gibt, lässt sich die Änderung trotzdem eindeutig zuordnen, deshalb ist das niedrig. → Folgejob vor „weitere Konten“: `members` bekommt `audit.Log`, die Aktionen `member.create`/`member.update`/`member.leave`/`member.erase` werden mit `AppendTx` geschrieben, Akteur `user/<konto-id>`, Ziel `member/<id>`, Details nur Feldnamen.

## Ohne Befund geprüft
- **Ohne gültige Sitzung:** 15 Cookie-Varianten × 10 Methoden (inkl. HEAD, OPTIONS, TRACE, PROPFIND, kleingeschriebenes `get`) × 25 Pfadvarianten unter `/api/v1/members` und `/api/v1/roles`, jeweils mit und ohne JSON-Body. Kein einziger 2xx, keine Daten im Body, nichts angelegt. Geprüfte Cookie-Varianten:
  - fehlend, gefälscht, leer, SQL-Text, 4000 Zeichen;
  - `__Host-`-Name unter http, fremder Name, der DB-Hash als Token, Padding, Standard-Base64 statt URL-Base64;
  - widerrufen (nach `logout`), absolut abgelaufen, im Leerlauf abgelaufen;
  - Cookie eines gelöschten Kontos (die Sitzungen fallen per CASCADE weg);
  - doppeltes Cookie, gefälschtes zuerst.
- **Pfadvarianten mit Sitzung:**
  - `..`, `//` und `./` führen zu einem 307 auf den kanonischen Pfad und bleiben dort unter derselben Prüfung.
  - `%2F`, `%2e%2e`, `;x`, `%00` und Großschreibung landen nie an einer Route ohne `Authorize`. `/API/…` geht an die Oberfläche (nur GET, keine Daten).
  - Es gibt keine CORS-Header. OPTIONS/TRACE ohne Sitzung ergeben 401, mit Sitzung 405.
- **Sitzung ohne Rolle:**
  - Ein angemeldetes Konto ohne Rolle bekommt auf allen Methoden und Pfaden 403/4xx, ohne Daten.
  - Mit nur `core.roles.write`/`read` scheitern alle Eskalationen mit 403 oder 409: `admin` oder `kasse` an sich selbst geben, eigene Rechte erweitern, Rolle mit `members.write` anlegen, `admin` umbenennen oder leeren, `admin` des anderen entziehen.
  - `HasRight(members.*)` bleibt danach false.
- **Reihenfolge und Fehler:**
  - `roles.NewAuthorizer` ruft erst `Identify` auf, dann `HasRight`.
  - Ein DB-Fehler in `Identify` (Tabelle `sessions` fehlt) und einer in `HasRight` (Tabelle `role_assignments` fehlt) ergeben jeweils 500 `{"error":"internal"}`. Es gibt keinen Durchlass, und weder Tabellennamen noch SQL dringen nach außen.
  - Beide Handler prüfen vor dem Parsen von Pfad und Body. GET/HEAD verlangen `*.read`, alle anderen Methoden `*.write`.
- **CSRF auf Mitglieder- und Rollen-API:**
  - POST, PUT und DELETE werden mit 401 abgelehnt bei: fremdem Origin, `null`, Suffix-Domain, Schrägstrich am Ende, anderem Port oder Schema, Großschreibung, `Sec-Fetch-Site` `same-site`/`none`/`cross-site` ohne Origin.
  - `text/plain`, Formular-Typ und ein fehlender Content-Type ergeben bei gleichem Origin 415.
  - `application/json; charset=utf-8` wird angenommen, ebenso ohne Origin und ohne `Sec-Fetch-Site` (laut Spec für Nicht-Browser).
  - Auch die Routen ohne Body (`PUT/DELETE …/principals/{p}`, `DELETE /roles/{id}`) werden bei fremdem Ursprung abgelehnt.
- **Ersteinrichtung nach der Verdrahtung:**
  - Der Hook läuft nur in `SetupFinish` nach `COUNT(*) = 0` unter `BEGIN IMMEDIATE`. Ein zweites Konto kann so nicht `admin` werden, und `/setup/begin` antwortet nach der Einrichtung 409.
  - 5 Läufe mit je 4 gleichzeitigen `setup/finish` ergeben jeweils genau 1 Konto, 1 `admin`-Zuweisung und 1 Sitzung, ohne verwaiste Zuweisungen.
  - Scheitert `Assign` (Trigger), entsteht kein Konto ohne Rolle (`TestSetupWithoutAdminRoleLeavesNoAccount`). Das gilt auch im Wettlauf mit parallelen Einrichtungen (10 Läufe): Danach ist entweder genau ein Konto mit `admin` da, oder keines und der Code bleibt gültig.
  - Der Hook protokolliert als `system/roles` mit dem Ziel `principal/<konto-id>`.
- **Migrationen:**
  - Der Merge-Commit enthält `0004_accounts.sql` → `0005_accounts.sql` als Umbenennung mit 100 % Übereinstimmung, der Inhalt ist identisch mit `a32b951`.
  - `0001`–`0005` sind lückenlos. Der Loader verlangt 1..n ohne Lücken und Duplikate.
  - Eine Entwickler-DB mit dem alten Stand 4 = accounts würde durch die Checksummenprüfung (`ErrMigrationChanged`) beim Start abgelehnt, also fail-closed.
- **Interna und Logs:**
  - 401/403/500 antworten nur mit Fehlercodes.
  - Hook-Fehler stehen nur im Server-Log, ohne Token oder Code.
  - Der Rollen-Handler loggt das Routenmuster statt des Pfads mit der Principal-ID.
- **Modulgrenzen:** Der Katalog enthält nur Kern-Rechte, `auth` und `roles` liegen in `internal`. Module erreichen weder das Cookie noch die Rollen-API ohne Sitzung.
- **Lieferkette:** Seit Runde 1 sind keine Abhängigkeiten hinzugekommen. Die Web-Änderung betrifft nur aria-Texte und i18n.

Urteil: OK
