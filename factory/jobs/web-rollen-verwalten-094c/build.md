## Runde 1
Status: FERTIG
Commits: caed8d9 web: give and take roles per account, read-only roles page (#43)
Geändert:
- `web/app/src/lib/api.ts` – `Method` um `'PUT'` erweitert (sonst unverändert).
- `web/app/src/lib/roles.ts` (neu) – `ROLES_PATH`, Typ `Role`, `listRoles`, `rolesOf`, `principalsOf`, `listRights`, `assignRole` (PUT), `unassignRole` (DELETE) mit `encodeURIComponent` und Antwortprüfung (`invalid_response`); reine Funktionen `effectiveGrants`, `mayManage` (Spiegel von `grants.mayManage` im Kern: admin alles; sonst `core.roles.write`, nie builtin/`admin`, alle Rechte der Rolle), `hasRight`, `rightLabelKey`.
- `web/app/src/components/account-roles.tsx` (neu) – Hook `useRoleAssignments(onAccountsStale?)` (lädt `GET /roles` + `?principal=<ich>` parallel, dann `…/{id}/principals` je Rolle parallel, dreht im Browser um; liefert `view`, `grants`, `canWrite`, `reload`, `output` mit aria-live-Meldungen, Ladefehler, Vergeben-/Entziehen-Dialog und Reauth-Dialog) und `<AccountRoles account roles />` (Chips, je Chip Entziehen-Knopf, „Rolle vergeben“).
- `web/app/src/pages/accounts.tsx` – nur eingehängt: Import, ein Aufruf `useRoleAssignments(() => setAttempt(n => n + 1))`, `{roles.output}` unter den vorhandenen aria-live-Bereichen, `<AccountRoles>` im Listeneintrag.
- `web/app/src/pages/roles.tsx` (neu), Route in `app.tsx`, Eintrag `nav.roles`/`ShieldCheck` in `components/destinations.ts` – Lese-Seite `/rollen`.
- `web/app/src/locales/de.json`, `en.json` – `nav.roles` und alle Texte unter `roles.*`, darunter `roles.right.core_*` für die sechs Kern-Rechte.
- `docs/rollen.md` – Abschnitt „In der Oberfläche“; Hinweis „Bekannte Lücke“ auf Modul-Rechte eingeengt (Kern-Rechte haben jetzt Bezeichnungen).
- Tests: `lib/roles.test.ts` (tabellengetrieben `effectiveGrants`, `mayManage`, `rightLabelKey`; Pfadkodierung, Antwortprüfung), `components/account-roles.test.tsx` (AK 1–8 und gesperrtes Konto), `pages/roles.test.tsx` (AK 9, Navigation, de/en ohne fehlende Schlüssel inkl. Dialoge), Fixture `test/roles.ts` (Rollen-API im Speicher).
Prüfungen: ./scripts/check – grün (Go: gofmt, vet, Tests, Manifeste; web: typecheck, vitest 17 + 267 Tests). `git diff --stat main -- core` leer.

Browser-Prüfung (eigener Kern `CGO_ENABLED=0` auf `127.0.0.1:8394`, `VOS_DATA_DIR` im Scratchpad, UI per `pnpm build` eingebettet; Playwright-core + Chromium 1243 mit virtuellem WebAuthn-Authenticator; zweites Konto „Klaus“ über den Einladungsablauf aus #41):
- Admin auf `/konten`: Erika „Administration ×“, Klaus „Keine Rolle – kann nichts sehen oder ändern“. „Rolle vergeben“ per Tastatur → Dialog mit allen noch nicht vergebenen Rollen; Auswahl „Administration“ zeigt den Hinweis, Wechsel auf „Rollenwart“ blendet ihn aus; „Vergeben“ → Chip sofort da, Meldung „Klaus hat jetzt die Rolle „Rollenwart“.“, Fokus zurück auf „Rolle vergeben“.
- Erika entzieht sich `admin`: Rückfrage mit Warnung „eigenes Konto“, Fokus auf „Abbrechen“; „Entziehen“ → Kern `409 last_admin` → „Letztes Konto mit Administration – erst einem zweiten Konto …“. Escape schließt Dialog, Fokus zurück auf den Chip-Knopf.
- Klaus (Rollenwart, 360 px): `admin`-Chip bei Erika `aria-disabled` mit sichtbarer Begründung; im Vergeben-Dialog „Kassenwart“ deaktiviert mit Begründung, „Leser“ vergeben ok; direkter API-Aufruf für Kassenwart → `403` (Kern prüft weiter). Klaus entzieht sich „Rollenwart“ → Warnung, Seite lädt neu, danach „Keine Berechtigung, Konten zu sehen“.
- `/rollen`: Administration „Eingebaut“, „Alle Rechte, auch die künftig installierter Module“; Kern-Rechte mit Bezeichnung. Hell/dunkel, 360 px ohne waagerechten Überlauf.
- Danach Kern beendet, Scratchpad-Daten, `node_modules`, `core/internal/webui/static` (außer `.gitkeep`) und `.cache` entfernt.

Review-Punkte: – (Runde 1)

Hinweise für Reviewer:
- **Abstimmung mit #42** (Nachricht des Koordinators während des Baus): Konten bekommen dort `status` (`active`/`disabled`). `AccountRoles` nimmt `RoleAccount = Pick<AdminAccount,'id'|'displayName'> & { status?: string }`; bei `status === 'disabled'` nur lesend (keine Knöpfe, Hinweis „Das Konto ist gesperrt …“), fehlend = aktiv. Heute verwirft `toAccount` das Feld noch, deshalb ist das nur über einen Harness-Test geprüft; sobald #42 `AdminAccount.status` liefert, greift es ohne Änderung. `lib/accounts.ts` habe ich nicht angefasst.
- **Konflikt in `accounts.tsx` mit #42** erwartet, aber klein: drei eingefügte Stellen (Hook-Aufruf nach `useState('')`, `{roles.output}` nach dem assertive-Bereich, `<AccountRoles>` als letzte Zeile im `<li>`).
- `useRoleAssignments` nimmt optional `onAccountsStale`: Bei `400 unknown_account` soll laut Spec „Liste neu laden“ – die Kontenliste gehört der Seite, daher übergibt `accounts.tsx` `() => setAttempt(n => n + 1)`. Das ist die einzige Abweichung von „ein Aufruf `useRoleAssignments()`“ ohne Argument.
- `rolesOf(eigenes Konto)` ist inhaltlich redundant zur umgedrehten Liste, aber wie in der Spec geladen (Rollen + 2 Aufrufe); `rolesOf` und `listRoles` laufen parallel, danach die `principals` je Rolle parallel. Neuladen nach `404`/`unknown_account` ersetzt die Anzeige erst, wenn die neuen Daten da sind (kein Flackern, Fokus bleibt).
- Meldungen erscheinen oben bei den vorhandenen aria-live-Bereichen der Seite (wie „Einladung widerrufen.“), nicht am Konto; „Erneut versuchen“ wiederholt nur bei allgemeinen Fehlern die letzte Aktion ohne erneute Rückfrage.
- Nach Entziehen (Chip weg) bzw. Vergeben der letzten fehlenden Rolle (Knopf weg) bekommt die Rollen-Gruppe des Kontos (`role="group"`, `tabIndex=-1`) den Fokus, damit er nicht auf `body` fällt.
- Standardfokus „Abbrechen“ im Entziehen-Dialog über einen Effekt nach dem Fokus der Überschrift in `Dialog` (Kind-Effekte laufen zuerst); `dialog.tsx` blieb unverändert.
- Deaktivierte Radios im Vergeben-Dialog sind `aria-disabled` (fokussierbar, Begründung per `aria-describedby`), `onChange` ignoriert sie; „Vergeben“ ohne gültige Auswahl zeigt „Bitte wähle eine Rolle.“.
- Unbekannte Rechte (Module, künftige Kern-Rechte wie aus #42) erscheinen auf `/rollen` als Kennung in `<code>`; Bezeichnungen gibt es nur für die sechs Kern-Rechte der Spec.
- Offene Frage 1 (frische Bestätigung im Kern) wie beauftragt nicht umgesetzt; die Oberfläche ist über `withReauth` vorbereitet (AK 8 getestet mit gemocktem `reauth_required`).
