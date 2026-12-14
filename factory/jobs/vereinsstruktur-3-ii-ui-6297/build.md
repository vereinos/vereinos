## Runde 1
Status: FERTIG
Commits: 91984f2 web: bind roles to groups in the UI, show where roles come from
Geändert:
- `core/internal/auth/desktop_view.go`, `desktop_view_test.go`: Bereich `groups` in `DesktopViewAreas` (einzige Kernänderung, keine Migration); Testfall `POST /desktop-view {"area":"groups"}` → 204 mit Eintrag im Prüfprotokoll.
- `web/app/src/lib/desktop-only.ts`: `groups` in `DESKTOP_ONLY_AREAS`, gleiche Reihenfolge (`TestDesktopViewAreasMatchUI` grün).
- `lib/roles.ts`: `roleGroups`, `bindGroup` (ohne Body bzw. `{"confirm_reach":N}`), `unbindGroup`, `rolesWithOrigins` (`HeldRole` mit `direct`/`groupIds`), `setRoleRights(id, rights, confirmReach?)`, `reachToConfirm` (liest `reach` nur aus der 409-Antwort), `isSensitiveRight` (wie `roles.Sensitive`).
- `lib/groups.ts`: `getGroup` mit `roleIds` (`GroupDetail`).
- `components/reach-confirm-dialog.tsx` (neu): `useReachConfirm` – Dialog in `error-container`, „Diese Rolle wirkt dann für N Personen“, sensible Rechte, „Für N Personen freigeben“/„Abbrechen“ (Fokus), neuer 409 zeigt neues N, Abbrechen → `ReachCancelled`, nichts wird gesendet.
- `components/role-groups.tsx` (neu): eingeklappter Bereich „Gruppen“ im Schritt „Rechte“ des Rollen-Editors (Bindungen mit `KindChip`, „wirkt für N Personen“, Link; „Gruppe hinzufügen“ und „Lösen“ mit Rückfrage, beide über `withReauth`, danach neu laden); ohne `core.groups.read` nur Zahl und Hinweis; eigene Texte für `admin_not_allowed`, `forbidden`, `not_found`, `too_many`.
- `pages/role-edit.tsx`: Bereich nur bei bestehender Rolle ≠ admin, zählt bei „Alle aufklappen“ mit; Speichern der Rechte über `withReach`. `components/role-editor.tsx`: `ReachCancelled` ist kein Fehler.
- `pages/admin-group.tsx`: lädt die Gruppe über `getGroup`; Abschnitt „Rollen dieser Gruppe“ (Namen mit Link bzw. nur Anzahl ohne `core.roles.read`); auf dem Handy bei Gruppe mit Rolle Regel-Editor, Mitglied hinzufügen/entfernen und Löschen hinter dem Hinweis, Umbenennen bleibt.
- `pages/admin-groups.tsx`: auf dem Handy lädt „Löschen“ zuerst `getGroup`; mit Rollen erscheint der Sperrhinweis statt der Rückfrage.
- `components/role-origins.tsx` (neu): Herkunft „direkt“ / „über Gruppe X“ (Link nur mit `core.groups.read`, sonst „über eine Gruppe“); Aufklapper, der erst beim Öffnen lädt, oder offen. `components/account-roles.tsx`: Aufklapper je Konto, Herkunft bleibt im Seitenzustand; Entziehen-Dialog sagt, dass die Rolle über die Gruppe bleibt. `pages/member-edit.tsx`: offen unter „Zugang zur Verwaltung“, nur mit `core.roles.read`.
- `lib/transport.ts`, `pages/admin-transport.tsx`: `confirmation_required` in `REFUSALS` und `ERRORS`, eigene Texte, Hilfe-Link `rollen#gruppen`.
- `locales/de.json`, `en.json`: alle neuen Texte, Plural `_one`/`_other`.
- Tests: `role-edit-groups.test.tsx` (AK 1–3), `admin-group-roles.test.tsx` (AK 4, 6), `role-origins.test.tsx` (AK 7, 8, Mitgliedsseite), `admin-transport.test.tsx` (AK 9), `lib/roles.test.ts`, `lib/groups.test.ts`; Test-Stubs `test/roles.ts` (Bindungen, `viaGroups`/`origins`) und `test/groups.ts` (`GET /groups/{id}` mit `role_ids`). Bestehende Tests zählen den Herkunfts-Aufklapper nicht als Bedienknopf.
- Browser: `web/e2e/flows/core/rollen-gruppen.spec.ts` (neu, spielt Bindungen mit `page.route`, ändert keine geteilten Daten).
- Doku: `docs/hilfe/{de,en}/rollen.md#gruppen`, `gruppen.md#rollen`, `am-computer.md` (Bereich Gruppen); `docs/rollen.md` (Oberfläche unter „Rollen über Gruppen“), `docs/nur-am-computer.md` (Tabelle), `docs/browserpruefung.md` (neuer Ablauf).

Prüfungen: `./scripts/check` – grün (`# skipped 0`). `./scripts/browsercheck --core` – Exit 0, 112/112 grün in allen vier Projekten (u. a. core/rollen, core/rollen-gruppen, core/gruppen, core/mitglieder, core/transport, core/am-computer); Bericht `.cache/browsercheck/20261119T090801Z` im Worktree. Die „axe ungeprüft 41“ sind Hinweise, keine Befunde.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- Die Spec nennt `setRights(id, rights, confirmReach?)`; umgesetzt als zusätzlicher Parameter der bestehenden `setRoleRights`, um keinen zweiten Namen für dieselbe Funktion einzuführen.
- Dialoge des Gruppen-Bereichs und der Reichweite liegen per Portal in `body`, weil der Bereich im `<form>` des Editors steht; React reicht `submit` trotzdem durch den Portal-Baum weiter, deshalb `stopPropagation` (sonst sprang der Editor einen Schritt weiter – im Test gefunden).
- `withReauth(() => withReach(...))`: Verlangt der Kern nach der Bestätigung der Reichweite eine frische Anmeldung, beginnt der Ablauf nach der Re-Auth neu ohne `confirm_reach`; der Kern fragt dann erneut nach der Reichweite. Die Zahl kommt nie aus dem Client.
- Auf der Gruppenseite verlinken Rollennamen mit `core.roles.write` auf den Editor, mit nur `core.roles.read` auf die Rollenliste (der Editor verlangt Schreibrecht).
- Der Entziehen-Hinweis „bleibt über die Gruppe“ erscheint nur, wenn die Herkunft des Kontos im Aufklapper schon geladen war (wie in der Spec); nach jedem Vergeben/Entziehen lädt geöffnete Herkunft neu.
- Gruppenliste auf dem Handy: eine zusätzliche Anfrage `GET /groups/{id}` nur beim Tippen auf „Löschen“ und nur ohne Ausnahme.
- „Meine Rechte“ ist bewusst nicht enthalten (Backlog).
