# Vereinsstruktur Teil 3-ii: Oberfläche für Rollen über Gruppen

## Ziel
Seit Teil 3-i kann der Kern eine Rolle an eine Gruppe binden, aber niemand kann das in der Oberfläche tun oder sehen. Wer Rollen pflegt, soll Rollen an Gruppen binden und lösen können. Vor einer folgenreichen Bindung soll er sehen, für wie viele Personen sie wirkt. Auf Konto und Mitglied soll er nachvollziehen können, warum jemand eine Rolle hat („direkt“ oder „über Gruppe X“). Kritische Schritte sind auf dem Handy gesperrt.

## Umfang
- **`web/app/src/lib/roles.ts`:** `roleGroups(id)` (GET `/roles/{id}/groups` → `{groupId, kind, reach}[]`), `bindGroup(id, group, confirmReach?)`, `unbindGroup(id, group)`, `rolesWithOrigins(principal)` (GET `/roles?principal=` mit `origins`), `setRights(id, rights, confirmReach?)`. Ein Helfer erkennt `409 confirmation_required` und liefert `reach`. `lib/groups.ts`: `getGroup(id)` mit `roleIds`.
- **Rollenseite (`pages/role-edit.tsx`):** ein neuer eingeklappter Bereich „Gruppen“, nur beim Bearbeiten einer bestehenden Rolle und nie bei `admin`. Er listet die gebundenen Gruppen mit Art (Hand/Regel, `KindChip`), „wirkt für N Personen“ (`reach`) und einem Link zur Gruppe. Dazu kommen „Gruppe hinzufügen“ (Auswahl aus `listGroups`, ohne schon gebundene) und „Lösen“, beide über `withReauth`. Fehlt `core.groups.read`, zeigt der Bereich nur die Zahl der Bindungen und einen Hinweis; Binden ist dann nicht möglich. Fehler `admin_not_allowed`, `forbidden` und `not_found` bekommen eigene Texte.
- **Hervorgehobene Bestätigung (`components/reach-confirm-dialog.tsx`):** Antwortet der Kern auf Binden oder Rechte speichern mit `409 confirmation_required`, öffnet sich ein Dialog mit Warnfarbe (`error-container`-Token). Er zeigt „Diese Rolle wirkt dann für {{count}} Personen“ (Plural über i18n) und nennt die sensiblen Rechte der Rolle. Die Knöpfe heißen „Für {{count}} Personen freigeben“ und „Abbrechen“. Bestätigen sendet dieselbe Anfrage noch einmal mit `confirm_reach = N` vom Server, nie mit einem Wert aus dem Client. Kommt erneut 409 (N hat sich geändert), zeigt der Dialog das neue N. Eine Vorab-Rückfrage im Client gibt es nicht, der Server entscheidet.
- **Gruppenseite (`pages/admin-group.tsx`):** ein Abschnitt „Rollen dieser Gruppe“ (aus `role_ids`) mit Rollennamen und Link zur Rollenseite, wenn `core.roles.read` vorliegt, sonst nur die Anzahl. Nur lesend: Binden geschieht auf der Rollenseite.
- **Nur am Computer, neuer Bereich `groups`:** in `auth.DesktopViewAreas` (`core/internal/auth/desktop_view.go`) und in `DESKTOP_ONLY_AREAS` (`lib/desktop-only.ts`), in derselben Reihenfolge, damit `TestDesktopViewAreasMatchUI` grün bleibt. Gesperrt wird **nur bei Gruppen mit gebundener Rolle**: auf `admin-group.tsx` Regel ändern, Mitglied aufnehmen oder entfernen und Löschen. Auf `admin-groups.tsx` lädt ein Telefon vor dem Lösch-Dialog `getGroup` und zeigt bei `roleIds` den Sperrhinweis statt des Dialogs. Umbenennen und Schlüssel ändern bleiben frei, weil sie keine Rechte bewegen. Binden und Lösen auf der Rollenseite sind schon durch den Bereich `roles` gesperrt (`EditorPage blocked`).
- **Herkunft „Warum hat X diese Rolle?“ (`components/role-origins.tsx`):** Der Baustein zeigt alle wirksamen Rollen eines Kontos mit „direkt“, „über Gruppe {{name}}“ (Link, wenn `core.groups.read` vorliegt, sonst „über eine Gruppe“) oder beidem. Auf der Kontenseite (`AccountRoles`) ist er je Konto ein Aufklapper, der `rolesWithOrigins` erst beim Öffnen lädt (keine N Anfragen beim Laden der Seite). Auf der Mitgliedsseite (`AccessSection` in `member-edit.tsx`) steht er offen, wenn ein Konto besteht. Beides nur mit `core.roles.read`. Die bestehenden Rollen-Chips bleiben die direkten Rollen und lassen sich weiter vergeben und entziehen. Hat ein Konto eine direkte Rolle zusätzlich über eine Gruppe, sagt der Entziehen-Dialog, dass sie über die Gruppe bleibt (Daten aus dem Aufklapper, falls geladen).
- **Transport (`lib/transport.ts`, `pages/admin-transport.tsx`):** `confirmation_required` kommt in `REFUSALS` und in `ERRORS`, mit eigenem Text: Die Rolle ist an eine Regelgruppe gebunden, ein sensibles Recht wird auf der Rollenseite mit Bestätigung ergänzt. Dazu ein Hilfe-Link `rollen#gruppen`.
- **i18n** de + en für alle neuen Texte (Plural `_one`/`_other`). **Hilfe:** `docs/hilfe/{de,en}/rollen.md` bekommt den Abschnitt `{#gruppen}` (Binden, Reichweite, Bestätigung, Herkunft, Ende am Austrittstag). `gruppen.md` bekommt `{#rollen}` (Rollen der Gruppe, auf dem Handy gesperrt). `am-computer.md` nennt den Bereich `groups`. **Doku:** Tabelle in `docs/nur-am-computer.md` und Abschnitt „Rollen über Gruppen“ in `docs/rollen.md` um die Oberfläche ergänzen.
- **Annahmen:** Die API aus 3-i reicht, eine API-Änderung ist nicht nötig. Die einzige Kernänderung ist ein Eintrag in `DesktopViewAreas`, ohne Migration. Neue Rollen bekommen Gruppen erst nach dem ersten Speichern.

## Nicht im Umfang
„Meine Rechte“ mit Herkunft (siehe Später), Herkunft je einzelnem Recht statt je Rolle, Binden von der Gruppenseite aus, eine Reichweiten-Vorschau beim Ändern einer Regel, Bestätigung im Transport und in Rollenvorschlägen, Transport von Bindungen (E7) und Kernlogik.

## Akzeptanzkriterien
1. Vitest `role-edit`: Der Bereich „Gruppen“ listet Bindungen mit Art und „wirkt für N Personen“. Binden einer manuellen Gruppe ruft PUT ohne Body auf, Lösen ruft DELETE auf, beide über Re-Auth, danach wird neu geladen. Bei `admin` und bei einer neuen Rolle gibt es den Bereich nicht.
2. Vitest Bestätigung: PUT bindet und antwortet `409 {reach: 7}`. Der Dialog zeigt „7 Personen“ in Warnfarbe. „Freigeben“ sendet `{"confirm_reach":7}`, „Abbrechen“ sendet nichts. Ein zweites 409 mit `reach: 8` zeigt 8. Dasselbe gilt für Rechte speichern (`PUT …/rights` mit `confirm_reach`).
3. Vitest Fehler: `admin_not_allowed`, `forbidden` und `not_found` beim Binden zeigen ihre eigenen Texte, nie den allgemeinen Fehler. Ohne `core.groups.read` gibt es keine Auswahl, sondern einen Hinweis.
4. Vitest `admin-group`: `role_ids` werden als Rollennamen mit Link angezeigt, ohne `core.roles.read` nur als Anzahl. Ohne Bindung fehlt der Abschnitt.
5. Go-Test `TestDesktopViewAreasMatchUI` ist grün mit `groups` in beiden Listen. `POST /auth/desktop-view {"area":"groups"}` liefert 204, der Eintrag steht im Prüfprotokoll.
6. Vitest „auf dem Handy“ (`setDevice`): Bei einer Gruppe mit Rolle sind Regel ändern, Mitglied aufnehmen oder entfernen und Löschen durch den Hinweis ersetzt, Umbenennen bleibt. Bei einer Gruppe ohne Rolle ist nichts gesperrt. Auf der Gruppenliste zeigt Löschen einer gebundenen Gruppe den Hinweis. Mit Ausnahme ist alles wieder bedienbar.
7. Vitest Herkunft: Antwortet `rolesWithOrigins` mit `origins: ["direct","group:g1"]`, zeigt der Baustein „direkt“ und „über Gruppe Übungsleiter“ (verlinkt). Ohne `core.groups.read` steht dort „über eine Gruppe“. Auf der Kontenseite wird erst beim Aufklappen geladen (Anfragezähler im Test).
8. Vitest Entziehen: Hat ein Konto eine Rolle direkt und über eine Gruppe, nennt der Entziehen-Dialog, dass die Rolle über die Gruppe bleibt.
9. Vitest Transport: Die Verweigerung `confirmation_required` im Plan und der Fehler beim Anwenden zeigen den eigenen Text mit Hilfe-Link, nicht `transport.refusal.unknown`.
10. `scripts/i18ncheck` ist grün (de und en vollständig). `docs/hilfe/hilfe_test.go` und `translations_test.go` sind grün, die Anker `rollen#gruppen` und `gruppen#rollen` gibt es in de und en.
11. `./scripts/browsercheck --core` für Rollenseite mit Bereich „Gruppen“, Bestätigungsdialog, Gruppenseite und Kontenseite mit aufgeklappter Herkunft: 360 px und Desktop, hell und dunkel, CSP und Konsole sauber, axe ohne Verstöße. Ziele sind mindestens 48 px groß, keine festen Farben.
12. `./scripts/check` ist grün.

## Sicherheit & Datenschutz
- Die Oberfläche gewährt nichts. Rechte, Eskalationsschutz, Re-Auth und Reichweite prüft der Kern, „nur am Computer“ ist eine Bedien-Leitplanke. `confirm_reach` stammt immer aus der 409-Antwort des Servers.
- Die Herkunft zeigt nur Rollen und Gruppennamen, keine Mitgliederlisten. Gruppennamen erscheinen nur bei `core.groups.read`, Rollennamen nur bei `core.roles.read`, weil Gruppennamen Art.-9-Daten andeuten können. Es kommt nichts in `console`, Logs oder `localStorage`. Geladene Herkunft lebt nur im Zustand der Seite.
- Es gibt keine neue Datenart und keine neue Löschfrist. Der Eintrag `auth.desktop_view` mit `area=groups` folgt der Frist des Prüfprotokolls. Modulgrenzen bleiben unberührt.

## Bedienung
Material-3-Tokens aus `web/ui`, 360 px zuerst, alle Texte über i18n. Der Bereich „Gruppen“ folgt dem Muster der übrigen eingeklappten Bereiche des Rolleneditors, inklusive „Alle aufklappen“. Die Bestätigung ist ein modaler Dialog (Fokus auf „Abbrechen“). Kein neuer Assistent, deshalb kein „Später“ oder „Jetzt nicht“. Für Leere und Ladezustand gibt es eigene Texte, jeder Bereich einen Hilfe-Link.

## Vorbild
hitobito: Rollen hängen an Gruppen, und die Personenansicht zeigt, aus welcher Gruppe eine Rolle kommt. Wir übernehmen die Anzeige der Herkunft an der Person und das Binden an der Rolle.

## Später
- „Meine Rechte“ mit Herkunft für jedes Konto: Dafür fehlt eine Seite, und `/me/rights` liefert nur Rollen- und Gruppen-IDs. Wer ohne `core.roles.read`/`core.groups.read` Namen sehen soll, braucht eine kleine API-Erweiterung (`name` je Rolle, Namen der eigenen Gruppen).
- Herkunft je Recht („warum darf X Mitglieder schreiben“) mit Suche nach einem Recht.
- Reichweiten-Hinweis beim Ändern der Regel einer Gruppe mit sensibler Rolle (`previewRule`).
- Bestätigung im Transport und in Rollenvorschlägen statt Ablehnung, Transport der Bindungen (E7).
