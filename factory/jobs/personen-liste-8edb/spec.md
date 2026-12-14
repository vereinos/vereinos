# Personen W1d: Personen-Liste

## Ziel
Wer den Verein verwaltet, sucht heute Mitglieder unter „Mitglieder“ und Zugänge samt Funktionen unter „Zugänge“, zwei Listen ohne Verbindung und ohne Suche. Danach gibt es eine Liste „Personen“: je Person Abteilung, Funktionen und Zugangszustand auf einen Blick, filterbar und durchsuchbar, Klick führt zur Personenseite (W1c). Die Konten-Seite schrumpft auf „Weitere Zugänge“ (Gäste, Zugänge ohne Person). Umsetzung von Entscheidung 3 in `factory/entwurf-personen/entwurf.md`.

## Umfang
- **Navigation (Entscheidung):** Ein Ziel „Personen“ (`nav.people`, Symbol `Users`) ersetzt „Mitglieder“ und „Zugänge“, gebaut wie „Struktur“ mit `sections` in `components/destinations.ts`: Abschnitt „Personen“ (`core.members.read`, `somewhere`) und Abschnitt „Weitere Zugänge“ (`core.accounts.read`); beide Seiten oben mit Reitern (`components/people-tabs.tsx` nach dem Muster `structure-tabs.tsx`). Begründung: ein Ort für Menschen, Navigationsleiste sinkt von 7 auf 6 Ziele, wer nur `core.accounts.read` hat, landet weiter auf einer erlaubten Seite. Kacheln der Startseite: `admin.home.people`, `admin.home.otherAccess` (Texte neu).
- **Adressen:** `MEMBERS_PATH` wird `/verwaltung/personen` (Liste, `/:id` Personenseite, `/neu`). `Moved`-Eintrag `/verwaltung/mitglieder/*` → `/verwaltung/personen` mit Rest, Query und Fragment; der alte Eintrag `/mitglieder/*` zeigt automatisch mit. `/verwaltung/konten` bleibt die Adresse von „Weitere Zugänge“ (Lesezeichen gültig), ebenso `/verwaltung/konten/:id/auskunft`. Tests mit fest verdrahteten Pfaden ziehen nach.
- **Kern, zwei kleine lesende Erweiterungen (keine neue Route, kein Schreibzugriff, kein Audit):**
  1. `GET /api/v1/roles?holders=1` (Recht `core.roles.read`, wie jedes GET im Rollen-Handler): zusätzlich `holders: [{principal, role, origins: ["direct" | "group:<id>"]}]` aus `role_assignments` plus `Service.GroupHolders` (nur heute berechtigte Zugänge) und `scoped: [{principal, role, department}]` aus allen `scoped_role_assignments`. Zusammen mit `principal=` → 400 `invalid`. Höchstens drei Abfragen, unabhängig von der Personenzahl. Test in `core/internal/roles/http_test.go`.
  2. `GET /api/v1/members?…&include=departments`: jedes Mitglied bekommt `departments: [<id>…]` seiner heute laufenden Zugehörigkeiten; eine Abfrage je Seite (`member_id IN (…)`). Bei Lesen nur im Geltungsbereich nur IDs innerhalb des Bereichs. Ohne `include` unverändert. Tabellentest in `core/internal/members`.
- **Oberfläche `pages/people.tsx`** (ersetzt `pages/members.tsx`; `MemberDates`, `useMembersScope` usw. ziehen mit um oder bleiben exportiert). Laden parallel, je eine Sammelanfrage: `listAllMembers` (mit `include=departments`), `listDepartments`; mit `core.groups.read` `listGroups`; mit `core.accounts.read` `listAccounts` + `listInvites`; mit `core.roles.read` **und** `core.accounts.read` `listRoles` + Halter (neu `listHolders` in `lib/roles.ts`). Zusammensetzen rein im Client (`lib/people.ts`, reine Funktionen, vitest), Zuordnung Zugang→Person über `account.memberId`.
- **Zeile (Liste `ul`, keine Tabelle):** Name (Link zur Personenseite, ganze Zeile klickbar), Datumszeile wie bisher, Abteilung(en) mit Namen, Chips der Funktionen (direkt, über Gruppe, „Funktion · Abteilung“ für Bereichsfunktionen; `admin` heißt „Administration“, je Funktion ein Chip), Zugangs-Chip „Zugang: Ja / Eingeladen / Kein Zugang / Gesperrt“ (Gesperrt = `status disabled`, Eingeladen = offene Einladung ohne Zugang). Ab 600 px nebeneinander, bei 360 px untereinander (Karte), Chips umbrechen.
- **Kopf:** „Person einrichten“ (`core.members.write` irgendwo) → heutiger Weg `/verwaltung/personen/neu` (bis W2). Suche nach Vor-/Nachname (ohne Groß/Klein und Akzente, nur im Speicher, **nie in der URL**). Filter: Status (wie bisher), Abteilung (mit Unterabteilungen, clientseitig über `departments`), Gruppe (vorhandenes `memberIdsInGroup`), Funktion, Zugang; alle kombinierbar (UND). Filter außer Suche in der URL (`abteilung`, `unter`, `gruppe`, `status`, `funktion`, `zugang`), damit Links von Abteilungen/Gruppen weiter gehen. Zähler „N Personen“, „Mehr anzeigen“ in Schritten von 50 wie bisher, leerer Treffer mit „Filter zurücksetzen“.
- **Fehlende Rechte:** ohne `core.accounts.read` keine Zugangs-Chips und kein Filter Zugang; ohne `core.roles.read` oder `core.accounts.read` keine Funktions-Chips und kein Filter Funktion; ohne `core.groups.read` kein Gruppenfilter. Nie ein Fehler oder leere Platzhalter. Abteilungsleitung (Bereich) sieht wie bisher nur aktive Personen ihrer Abteilungen.
- **„Weitere Zugänge“ (`pages/accounts.tsx`):** nur Zugänge mit `memberId === null` und Gäste; Sperren, Entsperren, Löschen, Auskunft bleiben. Funktionsvergabe (Dialog, Entziehen-X) entfällt; Funktionen dort nur als Chips; Hinweis mit Link „Funktionen vergibst du auf der Personenseite.“ → Personen-Liste. Liste „Offene Einladungen“ entfällt (jede Einladung gehört zu einer Person; Widerrufen auf der Personenseite, Überblick über Filter „Zugang: Eingeladen“). `components/account-roles.tsx` verliert die Vergabe-Teile, soweit nur hier genutzt.
- **Links:** Absprünge „Zu den Zugängen“ in `roles.tsx`, `role-scoped.tsx`, `module-install-finish.tsx`, `club-wizard.tsx` führen zur Personen-Liste (Texte „Zu den Personen“); Startseiten-Hinweis „letzte Administration ausgetreten“ (`home.tsx`) → Personen-Liste mit `?zugang=gesperrt`.
- **Hilfe:** neue Seite `docs/hilfe/de/personen.md` + `en/personen.md` (Liste, Filter, Zugangszustände, wo Gäste stehen; ≤ 60 Zeilen); `personenseite.md` und `gaeste.md` verweisen darauf; `HelpLink` auf der Liste. Pfadangaben in `transport.md` angepasst.
- **E2E:** `web/e2e/flows/core/mitglieder.spec.ts` wird `personen.spec.ts` (Liste, Suche, Filter Zugang, Klick → Personenseite, Weiterleitung alte Adresse); `personenseite.spec.ts`, `gaeste.spec.ts`, `rollen.spec.ts` auf neue Wege.
- i18n: neue Schlüssel unter `people.*` in de und en; andere Sprachen fallen auf en zurück.

## Nicht im Umfang
Assistent „Person einrichten“ (W2), Funktion vergeben aus der Liste, Massenaktionen, Export aus der Liste, serverseitige Suche/Paginierung, Übersicht „Wer darf was?“ (W3), Funktionsvergabe für Zugänge ohne Person in der Oberfläche (bleibt per CLI `vos roles assign`), Änderung der Handy-Sperre.

## Akzeptanzkriterien
1. Navigation zeigt „Personen“, nicht mehr „Mitglieder“ und „Zugänge“; mit nur `core.accounts.read` führt „Personen“ zu „Weitere Zugänge“ (vitest `navigation.test.tsx`).
2. `/verwaltung/mitglieder`, `/verwaltung/mitglieder/<id>?x=1#a`, `/verwaltung/mitglieder/neu`, `/mitglieder/<id>` landen per `replace` auf der entsprechenden `/verwaltung/personen…`-Adresse; `/verwaltung/konten` zeigt „Weitere Zugänge“ (`admin-area.test.tsx`).
3. Liste mit 3 Personen (Zugang aktiv mit Funktion über Gruppe und direkt; eingeladen; gesperrt) und einer ohne Zugang zeigt je Zeile Name, Abteilung, die richtigen Funktions-Chips (inkl. „Abteilungsleitung · Jugend“) und „Zugang: Ja / Eingeladen / Gesperrt / Kein Zugang“.
4. Beim Laden mit allen Rechten gehen höchstens 7 Anfragen raus (members-Seiten, departments, groups, accounts, invites, roles, holders), unabhängig von der Personenzahl (vitest zählt Aufrufe bei 120 Personen).
5. Ohne `core.accounts.read`: keine Zugangs-Chips, kein Zugangsfilter, keine Anfrage an `/api/v1/accounts`; ohne `core.roles.read`: keine Funktions-Chips, keine Anfrage `?holders=1`; die Seite zeigt keinen Fehler.
6. Abteilungsleitung mit Bereich sieht nur Personen ihrer Abteilung; Status-Filter fehlt wie bisher (`members-scoped.test.tsx` angepasst grün).
7. Suche „muller“ und „MÜLLER“ finden „Anna Müller“, „anna m“ findet sie über Vor- und Nachnamen; der Suchtext erscheint nicht in der URL.
8. Filter Abteilung (mit Unterabteilungen), Gruppe, Funktion, Zugang kombinieren sich; Filter stehen in der URL und überleben Neuladen; Link „N Mitglieder“ der Abteilungs- und Gruppenseite öffnet die gefilterte Liste.
9. Klick auf eine Zeile öffnet `/verwaltung/personen/<id>`; „Person einrichten“ öffnet `/verwaltung/personen/neu` und fehlt ohne `core.members.write`.
10. „Weitere Zugänge“ listet nur Gäste und Zugänge ohne Person, ohne „Funktion vergeben“ und ohne „Offene Einladungen“, mit Link zur Personen-Liste.
11. Kern: `GET /api/v1/roles?holders=1` liefert direkte, Gruppen- und Bereichs-Halter, gesperrte Zugänge ohne Gruppenfunktionen; ohne `core.roles.read` 403; mit `principal` 400. `include=departments` liefert bei Bereichsleser nur Bereichs-IDs (Go-Tests).
12. `./scripts/browsercheck --core` für die Personen-Liste: 360 px ohne waagrechtes Scrollen, hell/dunkel, axe ohne Verstöße.
13. `vocabulary.test.ts`, `docs/hilfe`-Tests (Zeilenlimit, Übersetzung, Wortschatz) und `./scripts/check` grün; E2E `personen.spec.ts` grün.

## Sicherheit & Datenschutz
Nur Lesen; jede Prüfung bleibt im Kern, die Oberfläche blendet nur aus. Die Halter-Antwort enthält nur Zugangs-, Funktions-, Gruppen- und Abteilungs-IDs, keine Namen; sie ist an `core.roles.read` gebunden wie die vorhandenen Einzelabfragen. `include=departments` folgt der vorhandenen Bereichsfilterung der Mitgliederliste. Namen und Suchtext bleiben im Speicher (nicht in URL, `localStorage`, Logs). Keine neue Datenart, keine neue Löschfrist. Weitere-Zugänge-Auskunft und -Löschung unverändert.

## Bedienung
Kein Assistent. Alle Texte über i18n (de + en), Wortschatz Funktion/Zugang/Administration. Chips mit Material-3-Tokens (Gesperrt im Fehler-Ton, Ja im Erfolg-Ton wie `StateChip` der Personenseite). Filter auf dem Handy hinter „Filter“ (aufklappbar), Suche immer sichtbar.

## Vorbild
hitobito: Personenliste einer Gruppe mit Rollen-Spalte und Filter nach Rolle; wir übernehmen „eine Liste, Funktion als Spalte, Klick zur Person“.

## Später
Nach „Anlegen“ direkt zur neuen Personenseite (W2-Assistent); Sortierung nach Abteilung/Funktion; serverseitige Suche bei sehr großen Vereinen; Zugänge ohne Person einer Person zuordnen.
