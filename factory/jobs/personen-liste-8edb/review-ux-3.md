# UX-Review Runde 3
Geprüft: Diff 38319c2fb..HEAD (ein Commit d566290af) gegen review-ux-2.md; Code in web/app/src/pages/accounts.tsx.

## Behoben
- Runde 2, Befund 2: abteilungen.md (de/en) und mitglieder-angaben.md nennen jetzt „Person einrichten“ / „Set up a person“, der Pfad lautet „Verwaltung → Personen → Person einrichten“.
- Befund 3: rolesOnPersonPage lautet „Funktionen vergibst du auf der Seite der Person.“ (de/en).
- Befund 4: personen.md „legt eine neue Person an, als Mitglied des Vereins“.
- Befund 5: accounts.access.intro ergänzt um „hier auf dieser Seite“.
- „Zugänge ohne Mitglied“ ist zu „ohne Person“ vereinheitlicht (de/en).
- Runde 2, Befund 1 (Satz zur Funktionsvergabe): bewusste Entscheidung. Der Satz passt zum Verhalten. accounts.tsx zeigt für Zugänge ohne Person die Funktionsbearbeitung (AccountRoles, nur mit Schreibrecht), und der Satz sagt „nur für diese Zugänge“.

## Befunde
1. [niedrig] accounts.list.rolesOnPersonPage (de/en) – Der Hinweis „Funktionen vergibst du auf der Seite der Person.“ steht auf einem Reiter, auf dem man Funktionen für Zugänge ohne Person doch vergeben kann. Das kann kurz verwirren. → Optional „Funktionen von Personen vergibst du auf der Seite der Person.“ Der Test in accounts.test.tsx müsste dann angepasst werden.
2. [niedrig] abteilungen.md Z. 15 (de) – „Auf der Seite eines Mitglieds“ neben „Person einrichten“. Das ist verständlich und gehört zur Mitgliedschaft, daher kein Handlungsbedarf.

## Zustände
Unverändert bedacht (Laden, Fehler, leer, kein Treffer, fehlende Rechte). Ohne KI nicht betroffen.

Urteil: OK
