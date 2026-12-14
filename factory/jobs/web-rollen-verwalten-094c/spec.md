# Oberfläche: Rollen je Konto vergeben und entziehen, Rollenübersicht (#43)

## Ziel
Wer ein neues Konto eingeladen hat (#41), muss ihm heute per `curl` eine Rolle geben – ohne Rolle kann die Person nichts. Danach sieht die Administration auf `/konten` die Rollen jedes Kontos, kann sie mit wenigen Klicks vergeben und entziehen und bekommt verständliche Meldungen statt Fehlercodes. Eine Seite `/rollen` zeigt nur lesend, welche Rolle welche Rechte bündelt.

## Umfang
Nur Oberfläche; **keine Änderung** an Go-Code, Paket `auth`, Konten-API, Migrationen oder `main.go`. Die vorhandene Rollen-API reicht.
- `web/app/src/lib/api.ts`: `Method` um `'PUT'` erweitern (sonst unverändert).
- `web/app/src/lib/roles.ts` (neu): `ROLES_PATH = '/rollen'`, Typ `Role {id, name, builtin, rights}`, `listRoles`, `rolesOf(principal)` (`GET /api/v1/roles?principal=`), `principalsOf(roleId)`, `listRights`, `assignRole(roleId, principal)` (PUT), `unassignRole(roleId, principal)` (DELETE); Pfadteile mit `encodeURIComponent`; Antworten prüfen wie in `lib/accounts.ts` (sonst `invalid_response`). Dazu reine Funktionen: `effectiveGrants(ownRoles)` (admin ⇒ alles, sonst Vereinigung der Rechte) und `mayManage(grants, role)` (Spiegel der Regeln aus `docs/rollen.md`: nicht-Admin nie `admin`, sonst nur Rollen, deren Rechte man alle selbst hat).
- **Laden der Zuweisungen:** `GET /api/v1/roles` einmal, danach `GET …/{id}/principals` je Rolle parallel, im Browser zu „Konto → Rollen“ umgedreht; dazu `rolesOf(eigenes Konto)` für die eigenen Rechte. Das sind Rollen+2 Aufrufe, unabhängig von der Zahl der Konten (Vereine haben wenige Rollen, aber evtl. viele Konten). Kein neuer Endpunkt.
- `web/app/src/components/account-roles.tsx` (neu): Hook `useRoleAssignments()` (lädt einmal je Seite, liefert Zustand, eigene Rechte, `reload`) und Komponente `<AccountRoles account … />` je Konto: Rollen als Chips (Name, Material-3-Tokens), je Chip „Entziehen“, darunter „Rolle vergeben“ (Dialog mit Auswahl der noch nicht vergebenen Rollen). Nach `204` lokaler Stand aktualisieren und Meldung über `aria-live`.
- **Bestätigung im Dialog** (bestehende `components/dialog.tsx`): Entziehen immer; Vergeben von `admin` mit Hinweis „erhält alle Rechte, auch künftiger Module“; Entziehen beim eigenen Konto mit Warnung, dass man dabei selbst Rechte verliert (danach Seite neu laden).
- Alle schreibenden Aufrufe laufen schon jetzt durch `useReauth(...).withReauth` (`totp` aus `account.factors`), damit eine spätere Pflicht zur frischen Bestätigung ohne Oberflächenänderung greift.
- `web/app/src/pages/accounts.tsx`: nur einhängen – ein Aufruf `useRoleAssignments()`, ein `<AccountRoles>` im Listeneintrag, Dialog-Ausgabe; nichts sonst ändern (paralleler Job #42 hängt dort `account-actions.tsx` ein).
- `web/app/src/pages/roles.tsx` (neu), Route `/rollen` in `app.tsx`, Eintrag in `components/destinations.ts` (`nav.roles`, Icon `ShieldCheck`): Liste aller Rollen mit Name, Kennung, Kennzeichen „eingebaut“ und Rechten; `admin` zeigt „Alle Rechte, auch die künftig installierter Module“.
- **Bezeichnungen der Rechte:** i18n-Texte für die sechs Kern-Rechte unter `roles.right.*` (Punkte der Kennung durch `_` ersetzt, z. B. `roles.right.core_members_read`). Unbekannte (Modul-)Rechte erscheinen als Kennung in Monospace – schließt die in `docs/rollen.md` genannte Lücke für den Kern.
- i18n: alle Texte unter `roles.*` plus `nav.roles`, in `locales/de.json` und `locales/en.json`.
- `docs/rollen.md`: kurzer Abschnitt „In der Oberfläche“ (wo, wer was sieht, Bestätigungen).

## Nicht im Umfang
- Rollen anlegen, umbenennen, löschen, Rechte einer Rolle ändern (braucht Ankreuz-Assistent und Bezeichnungen für Modul-Rechte).
- Neuer Endpunkt im Paket `roles`, Pflicht zur frischen Bestätigung im Kern (siehe Offene Fragen).
- Altbestand-Zuweisungen an Kennungen ohne Konto anzeigen/entfernen.
- Rollen auf der Mitgliederseite; Konten sperren/löschen (#42).

## Akzeptanzkriterien
1. `/konten` zeigt bei Recht `core.roles.read` je Konto dessen Rollennamen; ohne Rolle „Keine Rolle – kann nichts sehen oder ändern“ (vitest mit gemocktem `fetch`).
2. Ohne `core.roles.read` (403 auf `GET /api/v1/roles`) zeigt `/konten` Konten und Einladungen wie bisher, ohne Rollenbereich und ohne Fehlermeldung (vitest).
3. Mit Lese-, aber ohne Schreibrecht (`effectiveGrants` ohne `core.roles.write`) gibt es keine Schaltflächen „Vergeben“/„Entziehen“ (vitest).
4. Ein Nicht-Admin sieht `admin` und Rollen mit Rechten, die er nicht hat, im Vergeben-Dialog deaktiviert mit Begründung; Entziehen solcher Rollen ist ebenso deaktiviert (vitest auf `mayManage`, tabellengetrieben, plus Komponente).
5. Vergeben sendet `PUT /api/v1/roles/{id}/principals/{principal}` mit kodierten Pfadteilen; nach `204` erscheint der Chip ohne Neuladen der Seite (vitest).
6. Entziehen fragt nach, sendet `DELETE …` und entfernt den Chip; beim eigenen Konto enthält die Rückfrage die Warnung und die Seite lädt danach neu (vitest).
7. Verständliche Meldungen (vitest je Fall): `409 last_admin` → „Letztes Konto mit Administration – erst einem zweiten Konto vergeben“; `400` mit `fields.principal = unknown_account` → „Konto gibt es nicht mehr“, Liste neu laden; `403 forbidden` → Erklärung der Regel „niemand vergibt mehr, als er selbst hat“; `404` → „Rolle gibt es nicht mehr“, neu laden; `401` → `useApiError`; sonst allgemeiner Fehler mit „Erneut versuchen“.
8. `403 reauth_required` öffnet den Bestätigungsdialog und wiederholt die Aktion einmal; Abbrechen ändert nichts (vitest mit gemocktem Ablauf).
9. `/rollen` listet alle Rollen; Kern-Rechte mit übersetzter Bezeichnung, unbekannte Rechte als Kennung; `admin` mit Text „Alle Rechte …“; ohne `core.roles.read` Hinweistext wie auf `/konten` (vitest).
10. Navigation enthält „Rollen“; alle neuen Texte existieren in de und en (bestehender i18n-Test), keine festen Farben.
11. `./scripts/check` ist grün; kein Go-Code geändert (`git diff --stat main -- core` leer).

## Sicherheit & Datenschutz
- Die Oberfläche blendet nur aus; entscheidend bleibt die Prüfung im Kern (Rechteausweitung, `last_admin`). Client-Regeln (`mayManage`) dienen nur der Erklärung, nie als Schutz.
- Angezeigt werden nur pseudonyme Kennungen, Anzeigenamen der Konten (schon auf der Seite) und Rollennamen; Mitgliedsnamen weiter nur mit `core.members.read`. Keine neue Datenart, keine Speicherung im Browser (kein `localStorage`), keine Kennungen in Konsolen-Logs.
- Fehlertexte wiederholen keine Eingaben/Kennungen. Jede Änderung protokolliert der Kern bereits (`role.assign`/`role.unassign`).

## Bedienung
Kein Assistent (Einzelaktionen). Rückfragen über `Dialog` mit „Abbrechen“ als Standardfokus bei Entziehen. Deaktivierte Bedienelemente mit `aria-disabled` und sichtbarer Begründung, Chips mit `aria-label` „Rolle {Rolle} von {Name} entziehen“. Alle Texte über i18n, Material-3-Tokens aus `web/ui`, WCAG 2.2 AA (Tastatur, Fokus nach Dialog zurück).

## Vorbild
hitobito: Rollen erscheinen bei der Person und werden dort vergeben, eine eigene Seite erklärt, was eine Rolle darf. Kubernetes-RBAC-Regeln („nicht mehr vergeben als man hat“) sind im Kern schon umgesetzt; die Oberfläche erklärt sie nur.

## Später
- Rollen anlegen/umbenennen/löschen und Rechte ankreuzen (Assistent „Rollen einrichten“), sobald Modul-Rechte Bezeichnungen haben (Manifest-Feld).
- Ein Aufruf für alle Zuweisungen (z. B. `GET /api/v1/roles?include=principals`), falls Vereine viele Rollen haben.
- Altbestand-Zuweisungen ohne Konto anzeigen und entfernen.
- Rollen auch auf der Mitgliederseite anzeigen.

## Offene Fragen
1. **Frische Bestätigung beim Vergeben/Entziehen?** Einladen verlangt sie schon; `admin` zu vergeben ist mindestens so heikel. Umsetzen braucht Paket `auth` und `main.go` (gehören in diesem Lauf #42), daher nicht hier. **Vorschlag:** eigener kleiner Kern-Job nach #42: `PUT`/`DELETE …/principals/…` verlangen `reauth_required` wie Einladungen; die Oberfläche dieses Jobs ist dafür schon vorbereitet (Kriterium 8). Blockiert diesen Job nicht.
